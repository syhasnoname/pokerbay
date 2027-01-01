import { sha256 } from "js-sha256"
import { download } from "./backups"
import { L } from "./locale"
import theme from "./vendor/teal98.css?raw"
import style from "./replay.css?raw"
import viewer from "./replay.js?raw"
import sha from "js-sha256/build/sha256.min.js?raw"
import license from "js-sha256/LICENSE.txt?raw"
import bevel from "../../web/public/BevelBay-LICENSE.txt?raw"

type Hand = { Hand: number; Commitment: string[]; Changed?: boolean }
type RecordData = { Begin: number; Games: Hand[] | null; Complete: boolean }
const storage = (token: string, start: number, n: number) =>
  "pb-commit-" + sha256(token).slice(0, 16) + "-" + start + "-" + n
export function remember(
  token: string,
  v: {
    Begin: number
    Hand: number
    NextCommitment?: string[]
    Commitment?: string[]
  },
) {
  for (const [k, hashes] of [v.Commitment, v.NextCommitment].entries()) {
    if (!hashes) continue
    const id = storage(token, v.Begin, v.Hand + k)
    try {
      if (!localStorage.getItem(id)) localStorage.setItem(id, sha256(JSON.stringify(hashes)))
    } catch {
      /* Preserve game access if storage is full. */
    }
  }
}
function html(data: RecordData) {
  const json = JSON.stringify(data).replaceAll("<", "\\u003c")
  return `<!DOCTYPE html><html lang="${L("zh-CN", "en")}" class="rui98"><meta charset="utf-8">
 <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'">
 <meta name="viewport" content="width=device-width,initial-scale=1">
 <title>PokerBay</title><style>${theme}\n${style}</style>
 <main class="rui-panel"><header id="title"></header><div id="summary"></div>
 <section id="viewer"><nav><select id="hands"></select><button class="rui-btn" id="prev">◀</button><span id="step"></span><button class="rui-btn" id="next">▶</button></nav>
 <div id="move"></div><div id="surface"><div id="board"></div><div id="table"></div></div><div id="pots"></div><div class="rui-well" id="proof"></div></section><div id="note"></div></main>
 <script id="record" type="application/json">${json}</script>
 <script>/*${license}\n${bevel}*/\n${sha}\n</script><script>${viewer}</script></html>`
}

export async function showRecords(node: HTMLElement, token: string, tab = 1) {
  node.textContent = L("正在读取…", "Loading…")
  try {
    const reply = await fetch("/api/history", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ Token: token }),
    })
    if (!reply.ok) throw Error()
    const data: RecordData = await reply.json()
    for (const h of data.Games ?? []) {
      const stored = localStorage.getItem(storage(token, data.Begin, h.Hand))
      if (stored && h.Commitment && stored !== sha256(JSON.stringify(h.Commitment))) h.Changed = true
    }
    const file = html(data)
    const frame = document.createElement("iframe")
    frame.setAttribute("sandbox", "allow-scripts")
    frame.title = L("个人战绩与回放", "Results and replay")
    frame.srcdoc = tab ? file : file.replace('id="viewer"', 'id="viewer" hidden')
    frame.style.minHeight = tab ? "480px" : "140px"
    frame.style.width = "100%"
    node.replaceChildren(frame)
    if (data.Complete) {
      const save = document.createElement("button")
      save.className = "rui-btn"
      save.textContent = L("下载个人 HTML 记录", "Download HTML")
      save.onclick = () =>
        download(new Blob([file], { type: "text/html" }), "pokerbay-" + data.Begin + ".html")
      node.prepend(
        L("请及时保存，含本人底牌，谨慎分享。", "Save now. Contains private cards. Share with care."),
        save,
      )
    } else {
      const refresh = document.createElement("button")
      refresh.className = "rui-btn"
      refresh.textContent = L("刷新", "Refresh")
      refresh.onclick = () => void showRecords(node, token, tab)
      node.prepend(refresh)
    }
  } catch {
    node.textContent = L("没有可用记录", "No records available")
  }
}
