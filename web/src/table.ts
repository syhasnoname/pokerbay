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
  Status: string
  Fault: string
  Next: string
  Pre: string
  Last: boolean
  Paused: boolean
  Away: boolean
  Rebuy: boolean
  Auto: boolean
  Hosted: boolean
  SeatOffer: number
  Until: number
  Position: number
  Paid: number
  Stack: number
  Bank: number
  Recover: number
  Initial: number
  Min: number
  Max: number
  Request: number
  SB: number
  BB: number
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
        : parseFloat(label) * v.BB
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
    <div class="toolbar"><button class="rui-btn" id="options">牌桌操作</button><span id="hand"></span><span id="turn" role="status"></span><b id="clock"></b></div>
    <div id="arena"><div id="stage">
      <canvas id="felt"></canvas><div id="brand"></div><div id="board"></div><div id="pot"></div>
      <div id="players"></div>
    </div></div>
    <div id="controls"></div>
    <div class="bar rui-well"><span id="message" role="alert"></span><span id="balance"></span></div>`
  const get = (id: string) => document.getElementById(id)!
  get("brand").append(brand())
  let size = 6
  const menu = document.createElement("dialog")
  menu.className = "rui-panel"
  menu.id = "player-options"
  main.append(menu)
  const submit: Send = (action, amount) => {
    menu.close()
    send(action, amount)
  }
  const setup = (v: View, lock: string) => {
    get("options").hidden = v.Mine < 0
    const mine = v.Seats[v.Mine]
    menu.replaceChildren()
    get("options").onclick = () => menu.showModal()
    if (!mine) return
    menu.append(div("", "时间银行 " + Math.ceil(v.Bank / 1000) + " 秒 · 累计带入 " + v.Paid))
    const choice = (name: string, action: string, amount = 0) =>
      menu.append(button(name, () => submit(action, amount)))
    if (!lock) {
      if (mine.Stack) {
        if (v.Away) choice("返回牌桌", "back")
        else choice(v.Phase === "playing" ? "下手暂离" : "暂离", "away")
      }
      choice(v.Phase === "playing" ? "下手离桌" : "离桌", "leave")
      if (v.Next) choice("取消下手安排", "stay")
      if (v.Phase !== "playing")
        v.Seats.forEach((p, i) => {
          if (!p.Name) choice("换到 " + (i + 1) + " 号座", "move", i + 1)
        })
      if (v.Rebuy) {
        const input = Object.assign(document.createElement("input"), {
          type: "number",
          value: String(v.Initial),
          min: String(v.Min),
          max: String(v.Max),
          ariaLabel: "补充金额",
        })
        menu.append(div("", `补充范围 ${v.Min}–${v.Max}`), input)
        menu.append(
          button(v.Auto ? "关闭自动补充" : "启用自动补充", () =>
            submit("auto", v.Auto ? 0 : input.valueAsNumber),
          ),
        )
        if (!mine.Stack && !v.Request && v.Phase !== "playing")
          menu.append(button("确认补充", () => submit("rebuy", input.valueAsNumber)))
      }
      if (v.Phase === "playing" && mine.In && !mine.Folded && mine.Stack && !v.Legal && v.Actor >= 0) {
        const due = Math.min(mine.Stack, Math.max(...v.Seats.map((x) => x.Bet)) - mine.Bet)
        menu.append(div("", "预操作 · 轮到你时再次检查"))
        for (const [op, label] of Object.entries({
          fold: "自动弃牌",
          check: "自动过牌",
          "check-fold": "过牌或弃牌",
          call: "跟注当前 " + due,
          any: "跟注任意金额",
          cancel: "取消预操作",
        }))
          choice((v.Pre === op ? "✓ " : "") + label, "pre:" + op)
      }
    }
    menu.append(button("关闭", () => menu.close()))
  }
  const stage = get("stage")
  const arena = get("arena")
  const controls = get("controls")
  const players = get("players")
  let lastVersion = -1
  let deadline = 0
  let reserve = 0
  const clock = () => {
    const remaining = deadline - Date.now()
    const inBank = remaining > 0 && remaining <= reserve
    get("clock").textContent = deadline
      ? (inBank ? "银行 " : "") + Math.max(0, Math.ceil((remaining - (inBank ? 0 : reserve)) / 1000)) + " 秒"
      : ""
  }
  const interval = setInterval(clock, 250)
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
    const scale = Math.max(tall ? 0.51 : 0.42, u * (size > 6 ? 0.78 : 1))
    stage.style.width = W + "px"
    stage.style.height = H + "px"
    stage.style.setProperty("--u", scale + "px")
    stage.style.setProperty("--v", v + "px")
    stage.classList.toggle("tall", tall)
    felt(get("felt") as HTMLCanvasElement, W, H, tall)
    for (let i = 0; i < size; i++) {
      const node = get("seat" + i)
      if (!node) continue
      const dx = -Math.sin((i * 2 * Math.PI) / size),
        dy = Math.cos((i * 2 * Math.PI) / size)
      const side = tall && i !== 0 && i !== size / 2
      const x = side ? (dx < 0 ? 17 : 83) : 50 + dx * 40
      const rows = [[0], [22], [22, 76], [15, 32, 76], [14, 31, 68, 84]]
      const count = Math.floor((size - 1) / 2)
      const y = side ? rows[count]![count - Math.min(i, size - i)]! : 50 + dy * 41
      at(node, x, y)
      const pair = get("pair" + i)
      if (!pair) continue
      if (!i) at(pair, 50, 75)
      else if (tall)
        at(pair, x, i === size / 2 ? 9 + (scale * 5900) / H : y + ((y < 50 ? -1 : 1) * scale * 4800) / H)
      else at(pair, 50 + dx * 27, 50 + dy * 30)
    }
  }
  const observer = new ResizeObserver(layout)
  observer.observe(arena)
  function textGuest(label: string, v: View, lock: string, error: string) {
    deadline = v.Until ? Date.now() + v.Until - v.Now : 0
    clock()
    get("hand").textContent = "等待区"
    get("turn").textContent = label
    get("message").textContent = error || lock || label
    get("balance").textContent = "保留 " + v.Stack
    if (lock) {
      controls.append(lock)
      return
    }
    if (v.SeatOffer) {
      const amount = Object.assign(document.createElement("input"), {
        type: "number",
        min: String(v.Min),
        max: String(v.Max),
        value: String(v.Initial),
        ariaLabel: "带入金额",
      })
      if (!v.Paid) controls.append(amount)
      controls.append(button("确认入座", () => send("accept", v.Paid ? 0 : amount.valueAsNumber)))
    }
    if (v.Status === "queue") controls.append(button("退出候补", () => send("withdraw")))
    if (v.Status === "idle") controls.append(button("重新排队", () => send("queue")))
    if (!controls.childElementCount) controls.append(label)
  }
  function render(v: View, lock: string, error: string) {
    size = v.Seats.length
    main.querySelector("h1 span")!.textContent = v.SB + " / " + v.BB
    if (v.Fault) lock = "存储异常，牌局已暂停，计时已冻结 · " + v.Fault
    else if (v.Recover) lock = "重连缓冲中"
    else if (v.Paused) lock = "房主已暂停牌局"
    setup(v, lock)
    if (v.Mine < 0) {
      arena.hidden = true
      stage.hidden = true
      players.replaceChildren()
      controls.replaceChildren()
      const label =
        v.Status === "pending"
          ? "等待房主审批"
          : v.Status === "denied"
            ? "申请已拒绝"
            : v.SeatOffer
              ? v.SeatOffer + " 号座已为你预留"
              : v.Status === "queue"
                ? "候补第 " + v.Position + " 位"
                : "已离桌"
      textGuest(label, v, lock, error)
      return
    }
    arena.hidden = false
    stage.hidden = false
    const me = v.Seats[v.Mine]!
    const result = v.Phase === "result"
    const waiting = v.Phase === "lobby" || v.Phase === "countdown"
    reserve = !lock && v.Actor === v.Mine && v.Mine >= 0 ? v.Bank : 0
    if (v.Version !== lastVersion || v.Recover || v.Fault) {
      deadline = v.Paused || v.Fault ? 0 : v.Recover || v.Due ? Date.now() + (v.Recover || v.Due) - v.Now : 0
      lastVersion = v.Version
    }
    clock()
    get("hand").textContent = waiting
      ? "入座 " + v.Seats.filter((s) => s.Name).length + " / " + size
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
    if (!error && !lock) {
      if (v.Last) get("message").textContent = "这是本场最后一手"
      else if (v.Request) get("message").textContent = "补充 " + v.Request + " 待审批"
      else if (v.Away) get("message").textContent = "暂离中 · 保座 10 分钟"
      else if (v.Hosted) get("message").textContent = "房间自动托管中"
      else if (v.Next) get("message").textContent = v.Next === "leave" ? "下手离桌" : "下手暂离"
      else if (v.Pre) get("message").textContent = "已设置预操作"
    }
    get("message").classList.toggle("warn", !!error || !!lock)
    get("board").replaceChildren(
      ...Array.from({ length: 5 }, (_, i) => (v.Board?.[i] ? card(v.Board[i]) : div("card slot"))),
    )
    const pot = get("pot")
    pot.replaceChildren(
      chips(),
      waiting
        ? "盲注 " + v.SB + " / " + v.BB
        : result
          ? "已分配 " + v.Seats.reduce((n, s) => n + s.Won, 0)
          : "底池 " + v.Pot,
    )
    players.replaceChildren()
    for (let i = 0; i < size; i++) {
      const seat = (v.Mine + i) % size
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
    else if (v.Away && v.Phase !== "playing") {
      if (me.Stack) controls.append(button("返回牌桌", () => send("back")))
      else if (v.Request) controls.append("等待房主审批")
      else if (v.Rebuy) {
        controls.append(button("补充筹码", () => menu.showModal()))
        if (!menu.open) menu.showModal()
      } else controls.append("筹码已用完")
    } else actions(v, controls, send)
    layout()
  }
  return {
    render,
    dispose() {
      clearInterval(interval)
      observer.disconnect()
      menu.close()
    },
  }
}
