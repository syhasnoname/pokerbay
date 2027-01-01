import { backups } from "./backups"
interface Person {
  Name: string
  Seat: number
  Paid: number
  Stack: number
  Request: number
  Status: string
  Online: boolean
  Away: boolean
}
interface Room {
  Devices: { ID: string; Name: string; Kind: string; Long: boolean }[] | null
  Name: string
  Invite: string
  Access: string
  Phase: string
  Version: number
  Number: number
  Small: number
  Big: number
  Locked: boolean
  Paused: boolean
  Last: boolean
  Spectate: boolean
  Players: Person[] | null
  Fault: string
  FaultAt: number
  RecoverUntil: number
  Hosted: boolean
}
interface Reply {
  Screen?: string
  KeyID?: string
  Warning?: string
  Token?: string
  Error?: string
  Admin: boolean
  HasPassword: boolean
  Local: boolean
  Owner?: string
  QR?: string
  Room: Room
  Settings: Record<string, string | number | boolean>
  Sources: Record<string, string>
  Saved: Record<string, unknown>
}
const names: Record<string, string> = {
  lobby: "等待准备",
  countdown: "准备发牌",
  playing: "牌局进行中",
  result: "结算",
  ended: "已散场",
  queue: "候补",
  pending: "等待审批",
  idle: "未入座",
  denied: "已拒绝",
}
export function admin(entry: string) {
  const main = document.querySelector("main")!
  main.id = "manage"
  main.innerHTML = `<h1>♠ PokerBay · 房间管理</h1>
 <form id="login"><label>管理员密码 <input autocomplete="current-password" type="password" required></label> <button class="rui-btn">登录</button></form>
 <div id="desk" hidden><nav id="tabs"></nav>
 <section id="overview">
 <div id="summary" class="rui-well"></div><div id="commands"></div>
 <fieldset><legend>玩家与审批</legend><div id="people"></div></fieldset>
 <fieldset><legend>访问策略</legend><select id="access"><option value="invite">仅邀请</option><option value="public">公开</option><option value="password">入房密码</option><option value="approval">房主审批</option></select> <input id="door" type="password" autocomplete="off" placeholder="新入房密码"> <button class="rui-btn" id="change">应用</button></fieldset>
 <fieldset><legend>观战与公共大屏</legend>
 <label><input type="checkbox" id="long">长期有效（默认仅本场）</label>
 <button class="rui-btn" id="screen-link">生成大屏链接</button>
 <button class="rui-btn" id="screen-open">打开公共大屏</button><p><a id="screen"></a></p>
 <a href="/#pair" target="_blank" rel="noopener">电视配对页</a>
 <input id="code" placeholder="配对码"><button id="pair" class="rui-btn">确认配对</button>
 <div id="devices"></div></fieldset>
 <fieldset><legend>本场邀请</legend><label>玩家可达地址 <input id="base"></label> <button id="generate" class="rui-btn">生成二维码</button><p><a id="invite"></a></p><img id="qr" hidden alt="玩家入房二维码"></fieldset>
 </section>
 <section id="settings" hidden><p>牌局规则从下一场生效。监听地址、端口和模式在重启后生效。</p><div id="fields"></div></section>
 <section id="security" hidden><fieldset><legend>服务器管理员</legend><input id="pass" type="password" autocomplete="new-password" placeholder="新密码，至少 10 字节"> <button id="setpass" class="rui-btn">设置登录密码</button></fieldset>
 <fieldset><legend>委任房主</legend><button id="delegate" class="rui-btn">生成一次性房主入口</button> <a id="owner"></a></fieldset></section>
 <section id="backup" hidden></section>
 </div><div id="notice" role="alert"></div>`
  const $ = (id: string) => document.getElementById(id)!
  const input = (id: string) => $(id) as HTMLInputElement
  const text = (id: string, s: string) => {
    $(id).textContent = s
  }
  let token = sessionStorage.getItem("pb-admin") ?? ""
  let state: Reply
  let tab = "overview"
  let busy = false
  const loadBackups = backups(
    $("backup"),
    () => token,
    () => state,
  )
  history.replaceState(null, "", "/#admin")
  input("base").value = location.origin
  const link = (id: string, url: string) => {
    const a = $(id) as HTMLAnchorElement
    a.href = url
    a.textContent = url
    a.target = "_blank"
    a.rel = "noopener noreferrer"
  }
  const btn = (label: string, run: () => void) =>
    Object.assign(document.createElement("button"), {
      textContent: label,
      type: "button",
      className: "rui-btn",
      onclick: run,
    })
  async function request(Action: string, extra: object = {}): Promise<Reply> {
    const response = await fetch("/api/manage", {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer " + token },
      body: JSON.stringify({ Action, ...extra }),
      signal: AbortSignal.timeout(12000),
    })
    const result = await response.json()
    if (result.Error) throw new Error(result.Error)
    return result
  }
  async function run(action: string, extra: object = {}) {
    if (busy) {
      if (action !== "status") text("notice", "正在更新，请稍后重试")
      return
    }
    busy = true
    try {
      let result = await request(action, extra)
      if (action === "login") {
        token = result.Token!
        sessionStorage.setItem("pb-admin", token)
        result = await request("status")
      }
      if (action === "logout") {
        sessionStorage.removeItem("pb-admin")
        location.reload()
        return
      }
      if (result.Screen) link("screen", input("base").value.replace(/\/$/, "") + "/#screen=" + result.Screen)
      if (result.Owner) link("owner", location.origin + "/#admin=" + result.Owner)
      if (result.QR) {
        const img = $("qr") as HTMLImageElement
        img.src = "data:image/png;base64," + result.QR
        img.hidden = false
      }
      if (action !== "status") text("notice", action === "login" ? "" : "操作已确认")
      const first = !state
      if (first || state.Room.Invite !== result.Room.Invite || state.Room.Access !== result.Room.Access) {
        $("qr").hidden = true
        input("access").value = result.Room.Access
      }
      state = result
      $("desk").hidden = false
      $("login").hidden = true
      if (first || action === "settings") settings()
      render()
    } catch (err) {
      text("notice", String(err))
      if (String(err).includes("重新登录")) {
        $("desk").hidden = true
        $("login").hidden = false
        token = ""
        sessionStorage.removeItem("pb-admin")
      }
    } finally {
      busy = false
    }
  }
  $("screen-link").onclick = () => void run("screen-link", { Confirm: input("long").checked })
  $("screen-open").onclick = async () => {
    const popup = window.open("about:blank", "_blank")
    if (!popup) return
    popup.opener = null
    try {
      const res = await request("screen-link", { Confirm: input("long").checked })
      popup.location.replace(location.origin + "/#screen=" + res.Screen)
    } catch (e) {
      popup.close()
      text("notice", String(e))
    }
  }
  $("pair").onclick = () =>
    void run("screen-approve", { Confirm: input("long").checked, Value: input("code").value })
  function settings() {
    const fields = $("fields")
    fields.replaceChildren()
    for (const [k, v] of Object.entries(state.Settings ?? {})) {
      const label = document.createElement("label")
      const editor = Object.assign(document.createElement("input"), {
        value: String(v),
        disabled: k === "server.data_dir",
      })
      const caption = document.createElement("span")
      caption.textContent =
        k + " · " + state.Sources[k] + (k in state.Saved ? " · 已存 " + state.Saved[k] : "")
      label.append(caption, editor)
      if (!editor.disabled)
        label.append(
          btn("保存", () => {
            const value =
              typeof v === "number"
                ? Number(editor.value)
                : typeof v === "boolean"
                  ? editor.value === "true"
                  : editor.value
            void run("settings", { Changes: { [k]: value } })
          }),
          btn("还原", () => void run("settings", { Changes: { [k]: null } })),
        )
      fields.append(label)
    }
  }
  function render() {
    const r = state.Room
    $("devices").replaceChildren()
    for (const d of r.Devices ?? []) {
      const row = document.createElement("div")
      row.textContent =
        (d.Kind === "screen" ? "大屏" : "观众 " + d.Name) +
        " · " +
        d.ID.slice(0, 6) +
        (d.Long ? " · 长期" : " · 本场")
      if (d.Kind === "pending") row.append(btn("允许观战", () => void run("watch-approve", { Value: d.ID })))
      row.append(btn("撤销", () => void run("screen-revoke", { Value: d.ID })))
      $("devices").append(row)
    }
    const tabs = $("tabs")
    tabs.replaceChildren()
    for (const [id, name] of Object.entries({
      overview: "牌桌",
      settings: "配置",
      security: "权限",
      backup: "备份与恢复",
    })) {
      if (!state.Admin && id !== "overview" && id !== "settings") {
        $(id).hidden = true
        continue
      }
      $(id).hidden = tab !== id
      const b = btn(name, () => {
        tab = id
        render()
        if (id === "backup") void loadBackups()
      })
      b.disabled = tab === id
      tabs.append(b)
    }
    tabs.append(btn("退出", () => void run("logout")))
    text(
      "summary",
      [
        r.Name,
        state.Admin ? "服务器管理员" : "房主",
        names[r.Phase],
        "第 " + r.Number + " 手",
        r.Small + " / " + r.Big,
        r.Paused ? "已暂停" : "",
        r.Last ? "最后一手" : "",
        r.Hosted ? "托管中" : "",
        state.Warning ?? "",
        r.RecoverUntil ? "重连缓冲中" : "",
        r.Fault ? new Date(r.FaultAt).toLocaleString() + " " + r.Fault : "",
      ]
        .filter(Boolean)
        .join("　"),
    )
    const commands = $("commands")
    commands.replaceChildren()
    if (state.Admin && r.Fault) commands.append(btn("复核存储", () => void run("recheck")))
    if (r.Phase === "ended") commands.append(btn("创建新场次", () => void run("new")))
    else
      commands.append(
        btn(r.Locked ? "解锁" : "锁房", () => void run("lock")),
        btn(r.Paused ? "继续" : "暂停", () => void run(r.Paused ? "resume" : "pause")),
        btn(r.Spectate ? "关闭观战" : "允许观战", () => void run("spectate")),
        btn("结束场次", () => {
          if (
            confirm(
              "确认结束本场？进行中的手牌会先结算。临时房间关闭后无法补下载，请在关闭服务前确认玩家已保存个人记录。",
            )
          )
            void run("end")
        }),
      )
    const people = $("people")
    people.replaceChildren()
    for (const p of r.Players ?? []) {
      const row = document.createElement("div")
      row.textContent = [
        p.Seat ? p.Seat + " 号座" : names[p.Status],
        p.Name,
        p.Online ? "在线" : "离线",
        p.Away ? "暂离" : "",
        p.Stack + " 筹码",
        p.Request ? "申请补充 " + p.Request : "",
      ]
        .filter(Boolean)
        .join("　")
      const actions = p.Status === "pending" ? ["approve", "deny"] : p.Request ? ["grant", "reject"] : []
      actions.forEach((act, i) =>
        row.append(btn(i ? "拒绝" : "批准", () => void run(act, { Value: p.Name }))),
      )
      people.append(row)
    }
    if (!people.childElementCount) people.textContent = "暂无玩家"
    const base = input("base").value
    const url = /^https?:\/\/[^/ ]+$/i.test(base) && r.Invite ? base + "/#join=" + r.Invite : ""
    link("invite", url)
    $("generate").hidden = !url
  }
  $("login").onsubmit = (e) => {
    e.preventDefault()
    const p = $("login").querySelector("input")!
    void run("login", { Password: p.value })
    p.value = ""
  }
  $("change").onclick = () => {
    void run("access", { Value: input("access").value, Password: input("door").value })
    input("door").value = ""
  }
  $("base").oninput = () => {
    $("qr").hidden = true
    render()
  }
  $("generate").onclick = () => void run("qr", { Value: $("invite").textContent })
  $("setpass").onclick = () => {
    void run("password", { Password: input("pass").value })
    input("pass").value = ""
  }
  $("delegate").onclick = () => void run("owner")
  if (entry) void run("login", { Token: entry })
  else if (token) void run("status")
  setInterval(() => {
    if (token && !document.hidden) void run("status")
  }, 3000)
}
