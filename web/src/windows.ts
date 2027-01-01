import { L, english, selectLanguage } from "./locale"
import type { View } from "./table"
import "./windows.css"

let audio: AudioContext | undefined
let sound = localStorage.getItem("pb-sound") !== "off"
document.addEventListener("pointerdown", () => {
  if (!sound || !window.AudioContext) return
  audio ??= new AudioContext()
  if (audio.state === "suspended") void audio.resume()
})
function notes(...hz: number[]) {
  if (!sound || !audio || audio.state !== "running") return
  const ctx = audio
  hz.forEach((pitch, i) => {
    const t = ctx.currentTime + i * 0.065,
      o = ctx.createOscillator(),
      g = ctx.createGain()
    o.type = "square"
    o.frequency.value = pitch
    o.connect(g).connect(ctx.destination)
    g.gain.setValueAtTime(0.024, t)
    g.gain.exponentialRampToValueAtTime(0.0001, t + 0.09)
    o.start(t)
    o.stop(t + 0.1)
  })
}
function button(text: string, onclick: () => void) {
  return Object.assign(document.createElement("button"), {
    textContent: text,
    type: "button",
    className: "rui-btn",
    onclick,
  })
}
const titles = () => [L("战绩", "Stats"), L("牌谱", "Hands"), L("聊天", "Chat"), L("设置", "Settings")]
export function desktop(
  main: HTMLElement,
  send: (a: string) => void,
  redraw: () => void,
  records: (node: HTMLElement, tab: number) => void,
) {
  const nav = document.createElement("nav"),
    bar = document.createElement("nav")
  nav.id = "tools"
  bar.id = "tasks"
  main.querySelector(".toolbar")!.prepend(nav)
  main.append(bar)
  const items = new Map<number, { box: HTMLElement; task: HTMLElement; pane: HTMLElement }>()
  const compact = matchMedia("(max-width:740px), (max-height:500px)")
  let z = 5,
    last: View | undefined,
    offline = false
  function focus(id: number) {
    for (const [key, w] of items) {
      if (compact.matches) w.box.hidden = id !== key
      w.task.setAttribute("aria-pressed", String(id === key))
      if (id === key) {
        w.box.hidden = false
        w.box.style.zIndex = String(++z)
      }
    }
  }
  function refreshChat() {
    const panel = items.get(2)?.pane
    if (!panel) return
    const log = panel.querySelector("ol")!
    log.replaceChildren()
    for (const msg of last?.Messages ?? []) {
      const li = document.createElement("li")
      li.textContent =
        msg.Name +
        (msg.Kind === "say"
          ? " › " + msg.Text
          : msg.Kind === "join"
            ? L(" 已入座", " joined")
            : L(" 已离桌", " left"))
      log.append(li)
    }
    log.scrollTop = log.scrollHeight
    panel.querySelector("fieldset")!.disabled = !last?.Chat || last.Mine < 0
  }
  function fill(id: number, pane: HTMLElement) {
    pane.replaceChildren()
    if (id < 2) {
      records(pane, id)
      return
    }
    if (id === 2) {
      const form = document.createElement("form")
      form.innerHTML =
        '<ol aria-live="polite"></ol><fieldset><input maxlength="100" required autocomplete="off"><button class="rui-btn"></button></fieldset>'
      const input = form.querySelector("input")!
      input.placeholder = L("房间消息", "Room message")
      form.querySelector("button")!.textContent = L("发送", "Send")
      form.onsubmit = (e) => {
        e.preventDefault()
        if (input.value.trim()) {
          send("chat:" + input.value.trim())
          input.value = ""
        }
      }
      for (const phrase of ["♥", "★", "☺", "All In", L("好牌！", "Nice hand!")])
        form.querySelector("fieldset")!.append(button(phrase, () => send("chat:" + phrase)))
      pane.append(form)
      refreshChat()
      return
    }
    const toggle = button("", () => {
      sound = !sound
      localStorage.setItem("pb-sound", sound ? "on" : "off")
      label()
      notes(620)
    })
    function label() {
      toggle.textContent = L("音效", "Sound") + " · " + (sound ? L("开", "On") : L("关", "Off"))
    }
    label()
    pane.append(
      button(english ? "简体中文" : "English", () => {
        selectLanguage(!english)
        menu()
        for (const [i, w] of items) {
          w.task.textContent = w.box.querySelector("strong")!.textContent = titles()[i]!
          fill(i, w.pane)
        }
        redraw()
      }),
      toggle,
    )
  }
  function open(id: number) {
    if (items.has(id)) {
      focus(id)
      return
    }
    notes(550, 730)
    const box = document.createElement("section"),
      pane = document.createElement("div"),
      title = document.createElement("header"),
      name = document.createElement("strong")
    box.className = "rui-panel aux"
    box.dataset.tool = String(id)
    box.style.left = Math.max(0, Math.min(innerWidth - 434, 42 + items.size * 65)) + "px"
    box.style.top = 72 + items.size * 26 + "px"
    const task = button(titles()[id]!, () => focus(id))
    name.textContent = titles()[id]!
    title.append(
      name,
      button("−", () => {
        box.hidden = true
        task.setAttribute("aria-pressed", "false")
      }),
      button("×", () => {
        items.delete(id)
        box.remove()
        task.remove()
      }),
    )
    box.onpointerdown = () => focus(id)
    title.onpointerdown = (e) => {
      if (compact.matches || (e.target as HTMLElement).closest("button")) return
      title.setPointerCapture(e.pointerId)
      const dx = e.clientX - box.offsetLeft,
        dy = e.clientY - box.offsetTop
      title.onpointermove = (ev) => {
        box.style.left = Math.max(0, Math.min(innerWidth - box.offsetWidth, ev.clientX - dx)) + "px"
        box.style.top = Math.max(0, Math.min(innerHeight - 70, ev.clientY - dy)) + "px"
      }
      title.onlostpointercapture = () => (title.onpointermove = null)
    }
    box.append(title, pane)
    main.append(box)
    bar.append(task)
    items.set(id, { box, task, pane })
    focus(id)
    fill(id, pane)
  }
  function menu() {
    nav.replaceChildren(...titles().map((s, i) => button(s, () => open(i))))
  }
  menu()
  function resize() {
    if (compact.matches) {
      focus([...items].sort((a, b) => +b[1].box.style.zIndex - +a[1].box.style.zIndex)[0]?.[0] ?? -1)
    } else
      for (const { box } of items.values()) {
        box.style.left = Math.max(0, Math.min(innerWidth - box.offsetWidth, parseInt(box.style.left))) + "px"
        box.style.top = Math.min(innerHeight - 70, parseInt(box.style.top)) + "px"
      }
  }
  window.addEventListener("resize", resize)
  return {
    update(v: View, lost: boolean) {
      if (last) {
        if (offline !== lost) notes(330, lost ? 180 : 660)
        else if (last.Phase !== v.Phase && v.Phase === "countdown") notes(110, 150, 115)
        else if (v.Hand !== last.Hand) notes(880, 770)
        else if (last.Phase !== v.Phase && v.Phase === "result")
          notes(...(v.Seats[v.Mine]?.Won ? [523, 659, 784, 1047] : [349, 523]))
        else if (v.Street !== last.Street) notes(620, 720)
        else if (v.Actor !== last.Actor && v.Mine === v.Actor) notes(780, 950)
        else if (v.Pot !== last.Pot) notes(1200, 950)
        else if (v.Actor !== last.Actor) notes(440)
        else if (v.Seats.some((s, i) => s.Name !== last?.Seats[i]?.Name)) notes(520)
      }
      offline = lost
      last = v
      refreshChat()
    },
    dispose() {
      window.removeEventListener("resize", resize)
      items.clear()
    },
  }
}
