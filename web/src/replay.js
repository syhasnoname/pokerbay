// Shared verbatim by the sandboxed online viewer and the portable file.
const data = JSON.parse(document.getElementById("record").textContent)
const $ = (id) => document.getElementById(id)
const t = (zh, en) => (document.documentElement.lang === "en" ? en : zh)
const names = {
  deal: t("发牌", "Deal"),
  board: t("发公共牌", "Board"),
  check: t("过牌", "Check"),
  call: t("跟注", "Call"),
  raise: t("加注到", "Raise to"),
  fold: t("弃牌", "Fold"),
  settle: t("结算", "Settlement"),
  show: t("亮牌", "Show"),
}
function verify(h) {
  if (h.Format !== 1) return t("无法验证 · 未知格式", "Cannot verify · unsupported format")
  const conflicts = new Set()
  let missing = !Array.isArray(h.Commitment) || h.Commitment.length !== 52
  function check(label, position, card) {
    const e = h.Evidence?.[label],
      hash = h.Commitment?.[position]
    if (e && Number.isInteger(e.Position) && e.Position !== position)
      conflicts.add(card + " @" + (position + 1))
    if (!card || !e?.Salt || !Number.isInteger(e.Position) || !hash) {
      missing = true
      return
    }
    if (window.sha256(["PokerBay-v1", h.Hand, position, card, e.Salt].join(":")) !== hash)
      conflicts.add(card + " @" + (position + 1))
  }
  const seats = h.Steps[0].Seats
  for (const step of h.Steps) {
    let pos = 0
    for (let round = 0; round < 2; round++)
      for (let j = 1; j <= seats.length; j++) {
        const seat = (h.Dealer + j) % seats.length
        if (!seats[seat].In) continue
        const c = step.Seats[seat]?.Cards?.[round]
        if (c || seat === h.Mine || step.Seats[seat]?.Shown & (1 << round)) check(seat + "-" + round, pos, c)
        pos++
      }
    step.Board?.forEach((c, i) => check("board-" + i, pos + [1, 2, 3, 5, 7][i], c))
  }
  if (h.Changed) conflicts.add(t("原承诺已变化", "Original commitment changed"))
  if (conflicts.size) return t("验证失败", "Verification failed") + " · " + [...conflicts].join(", ")
  if (missing) return t("无法验证 · 缺少承诺或可见牌证据", "Cannot verify · missing commitment or opening")
  return t("可见牌与承诺一致", "Visible cards match commitment")
}
const games = data.Games || []
$("title").textContent = "♠ PokerBay · " + data.Name
const net = data.Stack - data.Paid
$("summary").textContent = [
  t("带入", "Buy-in") + " " + (data.Buys || [data.Paid]).join(" + "),
  t("筹码", "Chips") + " " + data.Stack,
  t("净输赢", "Net") + " " + (net > 0 ? "+" : "") + net,
  t("时长", "Duration") + " " + Math.floor(data.Duration / 1000) + "s",
  t("手数", "Hands") + " " + data.Hands,
  data.Refund ? t("退回 ", "Refund ") + data.Refund : "",
  data.Reason === "恢复中断" ? t("恢复中断", "Interrupted") : "",
]
  .filter(Boolean)
  .join(" · ")
$("note").textContent = t(
  "核对仅限可见牌与所附承诺，无法单独证明原承诺或洗牌公平。",
  "Only visible cards are checked. This file alone cannot prove the original commitment or a fair shuffle.",
)
const menu = $("hands")
games.forEach((h, i) => menu.add(new Option("#" + h.Hand, i)))
let n = 0,
  hand
function draw() {
  const step = hand.Steps[n]
  $("prev").disabled = n === 0
  $("next").disabled = n === hand.Steps.length - 1
  $("step").textContent = n + 1 + " / " + hand.Steps.length
  $("move").textContent = step.Moves.map(
    (m) =>
      (m.Seat < 0 ? "" : m.Seat + 1 + " · ") +
      names[m.Action] +
      (m.Amount && m.Action !== "show" ? " " + m.Amount : ""),
  ).join(" › ")
  $("board").textContent = (step.Board || []).join(" ") + "\n" + t("底池 ", "Pot ") + step.Pot
  const table = $("table")
  table.replaceChildren()
  step.Seats.forEach((s, i) => {
    const a = ((i - hand.Mine) * 2 * Math.PI) / step.Seats.length
    const node = document.createElement("div")
    node.style.left = 50 - 37 * Math.sin(a) + "%"
    node.style.top = 50 + 39 * Math.cos(a) + "%"
    if (i === hand.Mine) node.className = "hero"
    const role = (i === hand.Dealer ? " D" : "") + (i === hand.Small ? " SB" : i === hand.Big ? " BB" : "")
    const text = document.createElement("div")
    text.textContent = i + 1 + role + " " + (s.Name || "—")
    node.append(text)
    if (s.Name)
      node.append(
        String(s.Stack) +
          (s.Bet ? " −" + s.Bet : "") +
          (s.Won ? " +" + s.Won : "") +
          (s.Returned ? " ↩" + s.Returned : ""),
      )
    if (s.In) {
      const cards = document.createElement("b")
      cards.textContent = [0, 1].map((k) => s.Cards?.[k] || "▧").join(" ") + (s.Folded ? " ×" : "")
      node.append(cards)
    }
    table.append(node)
  })
  $("pots").textContent = (step.Layers || [])
    .map(
      (l, i) =>
        (i ? t("边池 ", "Side ") + i : t("主池", "Main")) +
        " " +
        l.Amount +
        " → " +
        l.Shares.map((x, j) => (x ? "#" + (j + 1) + " +" + x : ""))
          .filter(Boolean)
          .join(" "),
    )
    .join(" · ")
  $("proof").textContent = n === hand.Steps.length - 1 ? verify(hand) : ""
}
$("prev").onclick = () => {
  n--
  draw()
}
$("next").onclick = () => {
  n++
  draw()
}
menu.onchange = () => {
  hand = games[menu.selectedIndex]
  n = hand.Steps.length - 1
  draw()
}
if (games.length) {
  menu.selectedIndex = games.length - 1
  menu.onchange()
} else {
  $("viewer").hidden = true
  $("note").textContent = t("暂无已结束手牌", "No completed hands")
}
