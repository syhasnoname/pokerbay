import { brand, card, chips, felt, portrait } from "./art"

interface Player {
  Name: string
  Avatar: number
  Stack: number
  Ready: boolean
  In: boolean
  Folded: boolean
  Cards: string[] | null
  Bet: number
  Won: number
  Returned: number
  Rank: number
}

export interface View {
  Version: number
  Hand: number
  Mine: number
  Actor: number
  Dealer: number
  Small: number
  Big: number
  Street: number
  Seats: Player[]
  Board: string[] | null
  Phase: "lobby" | "countdown" | "playing" | "result"
  Pot: number
  Legal: { Call: number; Min: number; Max: number } | null
  Due: number
  Now: number
}

type Send = (action: string, amount?: number) => void
const streets = ["翻牌前", "翻牌", "转牌", "河牌"]
const ranks = ["", "高牌", "一对", "两对", "三条", "顺子", "同花", "葫芦", "四条", "同花顺"]
const div = (cls: string, text = "") =>
  Object.assign(document.createElement("div"), { className: cls, textContent: text })
const button = (label: string, action: () => void) =>
  Object.assign(document.createElement("button"), {
    className: "rui-btn",
    type: "button",
    textContent: label,
    onclick: action,
  })
const at = (node: HTMLElement, x: number, y: number) => {
  node.style.left = x + "%"
  node.style.top = y + "%"
}

function actions(v: View, area: HTMLElement, send: Send) {
  const mine = v.Seats[v.Mine]!
  const options = v.Legal
  if (v.Phase === "lobby" || v.Phase === "countdown") {
    if (!mine.Stack) area.append("筹码已用完")
    else if (!v.Hand)
      area.append(button(mine.Ready ? "取消准备" : "准备", () => send(mine.Ready ? "cancel" : "ready")))
    else area.append("等待其他玩家加入")
    return
  }
  if (v.Phase === "result") {
    const winners = v.Seats.filter((p) => p.Won)
    area.append(div("winners", winners.map((p) => p.Name + " +" + p.Won + " " + ranks[p.Rank]).join("　")))
    return
  }
  if (!options) {
    area.append(
      mine.Folded ? "本手已弃牌" : !mine.In ? "下一手入局" : !mine.Stack ? "已全下" : "等待其他玩家行动",
    )
    return
  }
  const row = div("actions")
  const { Call, Min, Max } = options
  const call = button(Call ? "跟注 " + Call : "过牌", () => send(Call ? "call" : "check", Call))
  call.id = "call"
  row.append(
    button("弃牌", () => send("fold")),
    call,
  )
  if (Min) {
    const sets = div("sets")
    const presets = div("choices")
    const edit = div("bets")
    const slider = Object.assign(document.createElement("input"), { type: "range", ariaLabel: "调整总额" })
    const amount = Object.assign(document.createElement("input"), {
      type: "number",
      inputMode: "numeric",
      ariaLabel: "本轮总额",
    })
    const raise = button("", () => send("raise", amount.valueAsNumber))
    raise.id = "raise"
    function update(n: number) {
      raise.disabled = !Number.isInteger(n) || n < Min || n > Max
      raise.textContent = raise.disabled
        ? `限 ${Min}–${Max}`
        : (n === Max ? "全下 " : mine.Bet + Call ? "加注到 " : "下注 ") + n
      if (!raise.disabled) slider.value = String(n)
    }
    function choose(n: number) {
      amount.value = String(Math.max(Min, Math.min(Max, Math.floor(n))))
      update(amount.valueAsNumber)
    }
    const choices = v.Street ? ["1/3", "1/2", "2/3", "3/4", "满池"] : ["2.5BB", "3BB", "4BB", "5BB"]
    choices.forEach((label, i) => {
      const value = v.Street
        ? mine.Bet + Call + (v.Pot + Call) * [1 / 3, 0.5, 2 / 3, 0.75, 1][i]!
        : parseFloat(label) * 10
      presets.append(button(label, () => choose(value)))
    })
    presets.append(button("全下", () => choose(Max)))
    for (const input of [slider, amount]) {
      input.min = String(Min)
      input.max = String(Max)
    }
    slider.oninput = () => choose(slider.valueAsNumber)
    amount.oninput = () => update(amount.valueAsNumber)
    choose(Min)
    edit.append(slider, amount)
    sets.append(presets, edit)
    area.append(sets)
    row.append(raise)
  }
  area.append(row)
}

export function table(send: Send) {
  const main = document.querySelector("main")!
  main.id = "game"
  main.innerHTML = `
    <h1>♠ PokerBay · 无限注德州扑克 <span>5 / 10</span></h1>
    <div class="toolbar"><span id="hand"></span><span id="turn" role="status"></span><b id="clock"></b></div>
    <div id="arena"><div id="stage">
      <canvas id="felt"></canvas><div id="brand"></div><div id="board"></div><div id="pot"></div>
      <div id="players"></div>
    </div></div>
    <div id="controls"></div>
    <div class="bar rui-well"><span id="message" role="alert"></span><span id="balance"></span></div>`
  const get = (id: string) => document.getElementById(id)!
  get("brand").append(brand())
  const stage = get("stage")
  const arena = get("arena")
  const controls = get("controls")
  const players = get("players")
  let lastVersion = -1
  let deadline = 0
  const clock = () => {
    get("clock").textContent = deadline ? Math.max(0, Math.ceil((deadline - Date.now()) / 1000)) + " 秒" : ""
  }
  setInterval(clock, 250)
  main.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && (event.repeat || event.isComposing)) event.preventDefault()
  })
  function layout() {
    const w = arena.clientWidth,
      h = arena.clientHeight
    if (!w || !h) return
    const tall = h > w * 0.95
    const W = Math.min(w, tall ? h * 1.12 : h * 3.02, 1480),
      H = Math.min(h, tall ? w * 1.8 : w * 0.8, 850)
    const u = tall ? Math.min(W / 558, H / 516, 1.15) : Math.min(W / 1090, H / 515)
    const v = tall ? Math.min(W / 469, H / 584) : Math.min(W / 1040, H / 566)
    const scale = Math.max(tall ? 0.51 : 0.42, u)
    stage.style.width = W + "px"
    stage.style.height = H + "px"
    stage.style.setProperty("--u", scale + "px")
    stage.style.setProperty("--v", v + "px")
    stage.classList.toggle("tall", tall)
    felt(get("felt") as HTMLCanvasElement, W, H, tall)
    for (let i = 0; i < 6; i++) {
      const node = get("seat" + i)
      if (!node) continue
      const dx = -Math.sin((i * Math.PI) / 3),
        dy = Math.cos((i * Math.PI) / 3)
      const side = tall && i !== 0 && i !== 3
      const x = side ? (dx < 0 ? 17 : 83) : 50 + dx * 40
      const y = side ? (dy < 0 ? 22 : 76) : 50 + dy * 41
      at(node, x, y)
      const pair = get("pair" + i)
      if (!pair) continue
      if (!i) at(pair, 50, 75)
      else if (tall)
        at(pair, x, i === 3 ? 9 + (scale * 5900) / H : y + ((y < 50 ? -1 : 1) * scale * 4800) / H)
      else at(pair, 50 + dx * 27, 50 + dy * 30)
    }
  }
  new ResizeObserver(layout).observe(arena)
  function render(v: View, lock: string, error: string) {
    const me = v.Seats[v.Mine]!
    const result = v.Phase === "result"
    const waiting = v.Phase === "lobby" || v.Phase === "countdown"
    if (v.Version !== lastVersion) {
      deadline = v.Due ? Date.now() + v.Due - v.Now : 0
      lastVersion = v.Version
    }
    clock()
    get("hand").textContent = waiting
      ? "入座 " + v.Seats.filter((s) => s.Name).length + " / 6"
      : `第 ${v.Hand} 手 · ${result ? "结算" : streets[v.Street]}`
    get("turn").textContent =
      lock ||
      (v.Phase === "countdown"
        ? "即将发牌"
        : waiting
          ? "等待全员准备"
          : result
            ? "本手结束"
            : v.Actor < 0
              ? "发公共牌"
              : v.Actor === v.Mine
                ? "轮到你行动"
                : v.Seats[v.Actor]!.Name + " 行动中")
    get("balance").textContent = "筹码 " + me.Stack
    get("message").textContent =
      error ||
      lock ||
      (waiting
        ? "至少 2 人准备后开局"
        : me.Returned
          ? "未跟注退回 " + me.Returned
          : "● 已连接　" + (v.Mine + 1) + " 号座 · " + me.Name)
    get("message").classList.toggle("warn", !!error || !!lock)
    get("board").replaceChildren(
      ...Array.from({ length: 5 }, (_, i) => (v.Board?.[i] ? card(v.Board[i]) : div("card slot"))),
    )
    const pot = get("pot")
    pot.replaceChildren(
      chips(),
      waiting ? "盲注 5 / 10" : result ? "已分配 " + v.Seats.reduce((n, s) => n + s.Won, 0) : "底池 " + v.Pot,
    )
    players.replaceChildren()
    for (let i = 0; i < 6; i++) {
      const seat = (v.Mine + i) % 6
      const p = v.Seats[seat]!
      const box = div("seat")
      box.id = "seat" + i
      box.dataset.seat = String(seat + 1)
      if (!p.Name) {
        box.classList.add("empty")
        box.append(seat + 1 + " 号空座")
      } else {
        box.classList.toggle("out", p.Folded)
        box.classList.toggle("active", seat === v.Actor || p.Won > 0)
        const label = div("label")
        const chip = div("stack", String(p.Stack))
        chip.prepend(Object.assign(document.createElement("span"), { className: "coin" }))
        label.append(div("", p.Name), chip)
        box.append(portrait(p.Avatar), label)
        const role = [seat === v.Dealer ? "D" : "", seat === v.Small ? "小盲" : seat === v.Big ? "大盲" : ""]
          .filter(Boolean)
          .join(" ")
        const tag = waiting
          ? p.Ready
            ? "已准备"
            : "未准备"
          : !p.In
            ? "下一手"
            : p.Folded
              ? "弃牌"
              : result
                ? p.Won
                  ? "+" + p.Won
                  : ""
                : !p.Stack
                  ? "全下"
                  : p.Bet
                    ? String(p.Bet)
                    : ""
        if (role || tag) box.append(div("tag", [role, tag].filter(Boolean).join(" · ")))
        if (p.In && !p.Folded) {
          const pair = div("floating pair" + (i ? "" : " hero"))
          pair.id = "pair" + i
          pair.append(card(p.Cards?.[0]), card(p.Cards?.[1]))
          players.append(pair)
        }
      }
      players.append(box)
    }
    controls.replaceChildren()
    if (lock) controls.append(lock)
    else actions(v, controls, send)
    layout()
  }
  return { render }
}
