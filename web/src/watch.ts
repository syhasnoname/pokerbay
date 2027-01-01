import { table, type View } from "./table"
import { L } from "./locale"

export function watch(Action: string, extra: Record<string, string> = {}) {
  const main = document.querySelector("main")!
  const screen = Action !== "watch" && Action !== "viewer"
  const storage = screen ? "pb-screen" : "pb-viewer"
  let token =
    Action === "viewer" || Action === "screen" || Action === "pair" ? localStorage.getItem(storage) : null
  let ui: ReturnType<typeof table> | undefined,
    last = -1
  function clear(message: string) {
    ui?.dispose()
    ui = undefined
    last = -1
    main.id = "entry"
    const back = document.createElement("button")
    back.className = "rui-btn"
    back.textContent = L("返回", "Back")
    back.onclick = () =>
      (location.hash = screen ? "pair" : "join=" + (localStorage.getItem("pb-watch-room") || "public"))
    if (screen) back.onclick = () => location.assign("/#join=public")
    main.replaceChildren(message, " ", back)
  }
  clear(L("正在连接…", "Connecting…"))
  async function next() {
    try {
      const r = await fetch("/api/watch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(token ? { Action: "poll", Token: token } : { Action, ...extra }),
        signal: AbortSignal.timeout(4000),
      })
      const a = await r.json()
      if (a.Error) {
        localStorage.removeItem(storage)
        clear(L("观战已结束或授权无效", "Viewing ended or invalid authorization"))
        return
      }
      if (a.Token) {
        token = a.Token
        localStorage.setItem(storage, a.Token)
        if (!screen) localStorage.setItem("pb-watch-room", extra.Invite!)
        history.replaceState(null, "", screen ? "/#screen" : "/#viewer")
      }
      const v: View = a.Table
      if (!v) {
        clear(
          a.Code
            ? L("配对码 · 5 分钟内有效 ", "Pair within 5 minutes · ") + a.Code
            : L("等待授权或延迟播放…", "Waiting for authorization or delayed feed…"),
        )
      } else if (v.Version !== last) {
        ui ??= table(() => {})
        last = v.Version
        ui.render(v, "", "")
        const controls = document.getElementById("controls")!
        const full = document.createElement("button")
        full.className = "rui-btn"
        full.textContent = L("全屏", "Fullscreen")
        full.onclick = () =>
          void (document.fullscreenElement
            ? document.exitFullscreen()
            : document.documentElement.requestFullscreen())
        controls.append(full)
        if (!screen) {
          const join = document.createElement("button")
          join.className = "rui-btn"
          join.textContent = L("申请入座", "Join")
          join.onclick = () => (location.hash = "join=" + localStorage.getItem("pb-watch-room"))
          controls.append(join)
        }
      }
    } catch {
      clear(L("正在重连…", "Reconnecting…"))
    }
    setTimeout(next, 450)
  }
  void next()
}
