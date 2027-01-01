import { L, explain } from "./locale"
import { desktop } from "./windows"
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
  Shown: number
  Rank: number
}

export interface View {
  Chat: boolean
  Messages: { Name: string; Text: string; Kind: string; At: number }[] | null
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
const streets = () => [L("翻牌前", "Preflop"), L("翻牌", "Flop"), L("转牌", "Turn"), L("河牌", "River")]
const ranks = () => [
  "",
  L("高牌", "High card"),
  L("一对", "Pair"),
  L("两对", "Two pair"),
  L("三条", "Trips"),
  L("顺子", "Straight"),
  L("同花", "Flush"),
  L("葫芦", "Full house"),
  L("四条", "Quads"),
  L("同花顺", "Straight flush"),
]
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
    if (!mine.Stack) area.append(L("筹码已用完", "Out of chips"))
    else if (!v.Hand)
      area.append(
        button(mine.Ready ? L("取消准备", "Unready") : L("准备", "Ready"), () =>
          send(mine.Ready ? "cancel" : "ready"),
        ),
      )
    else area.append(L("等待其他玩家加入", "Waiting for players"))
    return
  }
  if (v.Phase === "result") {
    if (mine.In && mine.Shown !== 3) {
      const reveal = div("actions")
      for (const [mask, label] of [
        [1, L("亮左", "Left")],
        [2, L("亮右", "Right")],
        [3, L("全亮", "Both")],
      ] as const) {
        if ((mine.Shown & mask) !== mask) reveal.append(button(label, () => send("show", mask)))
      }
      area.append(reveal)
    }
    const winners = v.Seats.filter((p) => p.Won)
    area.append(div("winners", winners.map((p) => p.Name + " +" + p.Won + " " + ranks()[p.Rank]).join("　")))
    return
  }
  if (!options) {
    area.append(
      mine.Folded
        ? L("本手已弃牌", "Folded")
        : !mine.In
          ? L("下一手入局", "In next hand")
          : !mine.Stack
            ? L("已全下", "All in")
            : L("等待其他玩家行动", "Waiting for action"),
    )
    return
  }
  const row = div("actions")
  const { Call, Min, Max } = options
  const call = button(Call ? L("跟注 ", "Call ") + Call : L("过牌", "Check"), () =>
    send(Call ? "call" : "check", Call),
  )
  call.id = "call"
  row.append(
    button(L("弃牌", "Fold"), () => send("fold")),
    call,
  )
  if (Min) {
    const sets = div("sets")
    const presets = div("choices")
    const edit = div("bets")
    const slider = Object.assign(document.createElement("input"), {
      type: "range",
      ariaLabel: L("调整总额", "Adjust total"),
    })
    const amount = Object.assign(document.createElement("input"), {
      type: "number",
      inputMode: "numeric",
      ariaLabel: L("本轮总额", "Street total"),
    })
    const raise = button("", () => send("raise", amount.valueAsNumber))
    raise.id = "raise"
    function update(n: number) {
      raise.disabled = !Number.isInteger(n) || n < Min || n > Max
      raise.textContent = raise.disabled
        ? `${L("限", "Range")} ${Min}–${Max}`
        : (n === Max
            ? L("全下 ", "All in ")
            : mine.Bet + Call
              ? L("加注到 ", "Raise to ")
              : L("下注 ", "Bet ")) + n
      if (!raise.disabled) slider.value = String(n)
    }
    function choose(n: number) {
      amount.value = String(Math.max(Min, Math.min(Max, Math.floor(n))))
      update(amount.valueAsNumber)
    }
    const choices = v.Street ? ["1/3", "1/2", "2/3", "3/4", L("满池", "Pot")] : ["2.5BB", "3BB", "4BB", "5BB"]
    choices.forEach((label, i) => {
      const value = v.Street
        ? mine.Bet + Call + (v.Pot + Call) * [1 / 3, 0.5, 2 / 3, 0.75, 1][i]!
        : parseFloat(label) * v.BB
      presets.append(button(label, () => choose(value)))
    })
    presets.append(button(L("全下", "All in"), () => choose(Max)))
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

export function table(send: Send, records?: (node: HTMLElement, tab: number) => void) {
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
  let current: [View, string, string] | undefined
  const tools = records
    ? desktop(
        main,
        send,
        () => {
          if (current) render(...current)
        },
        records,
      )
    : undefined
  let previous: View | undefined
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
    menu.append(
      div(
        "",
        L("时间银行 ", "Time bank ") +
          Math.ceil(v.Bank / 1000) +
          L(" 秒 · 累计带入 ", "s · Bought in ") +
          v.Paid,
      ),
    )
    const choice = (name: string, action: string, amount = 0) =>
      menu.append(button(name, () => submit(action, amount)))
    if (!lock) {
      if (mine.Stack) {
        if (v.Away) choice(L("返回牌桌", "Return"), "back")
        else choice(v.Phase === "playing" ? L("下手暂离", "Sit out next hand") : L("暂离", "Sit out"), "away")
      }
      choice(v.Phase === "playing" ? L("下手离桌", "Leave next hand") : L("离桌", "Leave"), "leave")
      if (v.Next) choice(L("取消下手安排", "Cancel next hand plan"), "stay")
      if (v.Phase !== "playing")
        v.Seats.forEach((p, i) => {
          if (!p.Name) choice(L("换到 ", "Move to ") + (i + 1) + L(" 号座", " seat"), "move", i + 1)
        })
      if (v.Rebuy) {
        const input = Object.assign(document.createElement("input"), {
          type: "number",
          value: String(v.Initial),
          min: String(v.Min),
          max: String(v.Max),
          ariaLabel: L("补充金额", "Rebuy amount"),
        })
        menu.append(div("", `${L("补充范围", "Rebuy range")} ${v.Min}–${v.Max}`), input)
        menu.append(
          button(
            v.Auto ? L("关闭自动补充", "Disable auto rebuy") : L("启用自动补充", "Enable auto rebuy"),
            () => submit("auto", v.Auto ? 0 : input.valueAsNumber),
          ),
        )
        if (!mine.Stack && !v.Request && v.Phase !== "playing")
          menu.append(button(L("确认补充", "Confirm rebuy"), () => submit("rebuy", input.valueAsNumber)))
      }
      if (v.Phase === "playing" && mine.In && !mine.Folded && mine.Stack && !v.Legal && v.Actor >= 0) {
        const due = Math.min(mine.Stack, Math.max(...v.Seats.map((x) => x.Bet)) - mine.Bet)
        menu.append(div("", L("预操作 · 轮到你时再次检查", "Preset · rechecked on your turn")))
        for (const [op, label] of Object.entries({
          fold: L("自动弃牌", "Auto fold"),
          check: L("自动过牌", "Auto check"),
          "check-fold": L("过牌或弃牌", "Check or fold"),
          call: L("跟注当前 ", "Call current ") + due,
          any: L("跟注任意金额", "Call any"),
          cancel: L("取消预操作", "Cancel preset"),
        }))
          choice((v.Pre === op ? "✓ " : "") + label, "pre:" + op)
      }
    }
    menu.append(button(L("关闭", "Close"), () => menu.close()))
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
      ? (inBank ? L("银行 ", "Bank ") : "") +
        Math.max(0, Math.ceil((remaining - (inBank ? 0 : reserve)) / 1000)) +
        L(" 秒", "s")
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
    get("hand").textContent = L("等待区", "Waiting room")
    get("turn").textContent = label
    get("message").textContent = error || lock || label
    get("balance").textContent = L("保留 ", "Reserved ") + v.Stack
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
        ariaLabel: L("带入金额", "Buy-in"),
      })
      if (!v.Paid) controls.append(amount)
      controls.append(
        button(L("确认入座", "Take seat"), () => send("accept", v.Paid ? 0 : amount.valueAsNumber)),
      )
    }
    if (v.Status === "queue") controls.append(button(L("退出候补", "Leave queue"), () => send("withdraw")))
    if (v.Status === "idle") controls.append(button(L("重新排队", "Rejoin queue"), () => send("queue")))
    if (!controls.childElementCount) controls.append(label)
  }
  function render(v: View, lock: string, error: string) {
    current = [v, lock, error]
    tools?.update(v, lock.includes("连接") || lock.includes("Reconnect"))
    main.querySelector("h1")!.firstChild!.textContent = L(
      "♠ PokerBay · 无限注德州扑克",
      "♠ PokerBay · No-limit Hold’em",
    )
    get("options").textContent = L("牌桌操作", "Table")
    error = explain(error)
    const old = get("controls").querySelector<HTMLInputElement>("input[type=number]")
    const keep =
      old &&
      previous?.Hand === v.Hand &&
      previous.Actor === v.Actor &&
      previous.Street === v.Street &&
      previous.Pot === v.Pot
        ? old.value
        : undefined
    stage.classList.toggle(
      "deal",
      !!previous &&
        (previous.Hand !== v.Hand ||
          previous.Street !== v.Street ||
          previous.Pot !== v.Pot ||
          previous.Phase !== v.Phase),
    )
    previous = v
    size = v.Seats.length
    main.querySelector("h1 span")!.textContent = v.SB + " / " + v.BB
    if (v.Fault) lock = L("存储异常，牌局已暂停，计时已冻结 · ", "Storage issue · game paused · ") + v.Fault
    else if (v.Recover) lock = L("重连缓冲中", "Resuming")
    else if (v.Paused) lock = L("房主已暂停牌局", "Paused by host")
    setup(v, lock)
    if (records && v.Mine < 0) {
      arena.hidden = true
      stage.hidden = true
      players.replaceChildren()
      controls.replaceChildren()
      const label =
        v.Status === "pending"
          ? L("等待房主审批", "Awaiting approval")
          : v.Status === "denied"
            ? L("申请已拒绝", "Request denied")
            : v.SeatOffer
              ? v.SeatOffer + L(" 号座已为你预留", " · seat reserved")
              : v.Status === "queue"
                ? L("候补第 ", "Queue position ") + v.Position + L(" 位", " ")
                : L("已离桌", "Off table")
      textGuest(label, v, lock, error)
      return
    }
    arena.hidden = false
    stage.hidden = false
    const me = v.Seats[Math.max(v.Mine, 0)]!
    const result = v.Phase === "result"
    const waiting = v.Phase === "lobby" || v.Phase === "countdown"
    reserve = !lock && v.Actor === v.Mine && v.Mine >= 0 ? v.Bank : 0
    if (v.Version !== lastVersion || v.Recover || v.Fault) {
      deadline = v.Paused || v.Fault ? 0 : v.Recover || v.Due ? Date.now() + (v.Recover || v.Due) - v.Now : 0
      lastVersion = v.Version
    }
    clock()
    get("hand").textContent = waiting
      ? L("入座 ", "Players ") + v.Seats.filter((s) => s.Name).length + " / " + size
      : `${L("第 ", "#")}${v.Hand}${L(" 手", "")} · ${result ? L("结算", "Result") : streets()[v.Street]}`
    get("turn").textContent =
      lock ||
      (v.Phase === "countdown"
        ? L("即将发牌", "Dealing soon")
        : waiting
          ? L("等待全员准备", "Waiting for ready")
          : result
            ? L("本手结束", "Hand over")
            : v.Actor < 0
              ? L("发公共牌", "Dealing board")
              : v.Actor === v.Mine
                ? L("轮到你行动", "Your turn")
                : v.Seats[v.Actor]!.Name + L(" 行动中", " to act"))
    get("balance").textContent = L("筹码 ", "Chips ") + me.Stack
    get("message").textContent =
      error ||
      lock ||
      (waiting
        ? L("至少 2 人准备后开局", "At least two ready players required")
        : me.Returned
          ? L("未跟注退回 ", "Uncalled returned ") + me.Returned
          : L("● 已连接　", "● Connected ") + (v.Mine + 1) + L(" 号座 · ", " · ") + me.Name)
    if (!error && !lock) {
      if (v.Last) get("message").textContent = L("这是本场最后一手", "Last hand of the session")
      else if (v.Request)
        get("message").textContent = L("补充 ", "Rebuy ") + v.Request + L(" 待审批", " pending")
      else if (v.Away) get("message").textContent = L("暂离中 · 保座 10 分钟", "Away · seat held for 10 min")
      else if (v.Hosted) get("message").textContent = L("房间自动托管中", "Automatic management")
      else if (v.Next)
        get("message").textContent =
          v.Next === "leave" ? L("下手离桌", "Leave next hand") : L("下手暂离", "Sit out next hand")
      else if (v.Pre) get("message").textContent = L("已设置预操作", "Preset saved")
    }
    get("message").classList.toggle("warn", !!error || !!lock)
    get("board").replaceChildren(
      ...Array.from({ length: 5 }, (_, i) => (v.Board?.[i] ? card(v.Board[i]) : div("card slot"))),
    )
    const pot = get("pot")
    pot.replaceChildren(
      chips(),
      waiting
        ? L("盲注 ", "Blinds ") + v.SB + " / " + v.BB
        : result
          ? L("已分配 ", "Paid ") + v.Seats.reduce((n, s) => n + s.Won, 0)
          : L("底池 ", "Pot ") + v.Pot,
    )
    players.replaceChildren()
    for (let i = 0; i < size; i++) {
      const seat = (Math.max(v.Mine, 0) + i) % size
      const p = v.Seats[seat]!
      const box = div("seat")
      box.id = "seat" + i
      box.dataset.seat = String(seat + 1)
      if (!p.Name) {
        box.classList.add("empty")
        box.append(seat + 1 + L(" 号空座", " · Open"))
      } else {
        box.classList.toggle("out", p.Folded)
        box.classList.toggle("active", seat === v.Actor || p.Won > 0)
        const label = div("label")
        const chip = div("stack", String(p.Stack))
        if (p.Stack >= 10000) chip.classList.add("large")
        chip.prepend(Object.assign(document.createElement("span"), { className: "coin" }))
        label.append(div("", p.Name), chip)
        box.append(portrait(p.Avatar), label)
        const msg = v.Messages?.slice()
          .reverse()
          .find((m) => m.Name === p.Name)
        if (msg?.Kind === "say" && v.Now - msg.At < 4000) {
          const bubble = div("bubble", msg.Text)
          bubble.style.animationDelay = Math.min(0, msg.At - v.Now) + "ms"
          box.append(bubble)
        }
        const role = [
          seat === v.Dealer ? "D" : "",
          seat === v.Small ? L("小盲", "SB") : seat === v.Big ? L("大盲", "BB") : "",
        ]
          .filter(Boolean)
          .join(" ")
        const tag = waiting
          ? p.Ready
            ? L("已准备", "Ready")
            : L("未准备", "Not ready")
          : !p.In
            ? L("下一手", "Next")
            : p.Folded
              ? L("弃牌", "Fold")
              : result
                ? p.Won
                  ? "+" + p.Won
                  : ""
                : !p.Stack
                  ? L("全下", "All in")
                  : p.Bet
                    ? String(p.Bet)
                    : ""
        if (role || tag) box.append(div("tag", [role, tag].filter(Boolean).join(" · ")))
        if (p.In && (!p.Folded || p.Cards)) {
          const pair = div("floating pair" + (i ? "" : " hero"))
          pair.id = "pair" + i
          pair.append(card(p.Cards?.[0] || undefined), card(p.Cards?.[1] || undefined))
          players.append(pair)
        }
      }
      players.append(box)
    }
    controls.replaceChildren()
    if (!records) {
      get("balance").textContent = L("只读观战", "Spectating")
      const msg = v.Messages?.at(-1)
      get("message").textContent =
        msg?.Kind === "say" ? msg.Name + " › " + msg.Text : L("公共牌桌", "Public table")
    } else if (lock) controls.append(lock)
    else if (v.Away && v.Phase !== "playing") {
      if (me.Stack) controls.append(button(L("返回牌桌", "Return"), () => send("back")))
      else if (v.Request) controls.append(L("等待房主审批", "Awaiting approval"))
      else if (v.Rebuy) {
        controls.append(button(L("补充筹码", "Rebuy"), () => menu.showModal()))
        if (!menu.open) menu.showModal()
      } else controls.append(L("筹码已用完", "Out of chips"))
    } else actions(v, controls, send)
    const amount = controls.querySelector<HTMLInputElement>("input[type=number]")
    if (keep !== undefined && amount) {
      amount.value = keep
      amount.dispatchEvent(new Event("input"))
    }
    layout()
  }
  return {
    render,
    dispose() {
      tools?.dispose()
      clearInterval(interval)
      observer.disconnect()
      menu.close()
    },
  }
}
