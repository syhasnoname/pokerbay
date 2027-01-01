import { L, english, explain } from "./locale"
import { watch } from "./watch"
import { showRecords, remember } from "./records"
import { portrait } from "./art"
import { table, type View } from "./table"

function randomID() {
  return Array.from(crypto.getRandomValues(new Uint8Array(32)), (n) => n.toString(16).padStart(2, "0")).join(
    "",
  )
}

interface JoinReply {
  Error?: string
  Spectate: boolean
  Occupied?: boolean[]
  Name: string
  Small: number
  Big: number
  Initial: number
  Min: number
  Max: number
  Access: string
}

export function enter(invite: string) {
  const key = "pokerbay:" + invite
  const pendingKey = key + ":pending"
  let token = localStorage.getItem(key) ?? randomID()
  const main = document.querySelector("main")!
  const banner = document.querySelector(".rui-well")!
  const heading = document.querySelector("h1")!
  heading.lastChild!.textContent = L("PokerBay · 加入牌桌", "PokerBay · Join")
  main.id = "entry"
  function archive() {
    const proof = token
    const records = document.createElement("section")
    const open = document.createElement("button")
    open.type = "button"
    open.className = "rui-btn"
    open.textContent = L("查看个人记录", "My records")
    open.onclick = () => void showRecords(records, proof)
    records.append(open)
    return records
  }
  function finish() {
    ui?.dispose()
    main.id = "entry"
    const panel = archive()
    main.replaceChildren(L("场次已结束，请使用新的邀请链接。", "Session ended. Use a new invite."), panel)
    void showRecords(panel, token)
    if (invite === "public") {
      const again = document.createElement("button")
      again.className = "rui-btn"
      again.textContent = L("申请新场次", "Join new session")
      again.onclick = () => {
        localStorage.setItem("pb-record-" + token.slice(0, 12), token)
        localStorage.removeItem(key)
        location.reload()
      }
      main.append(again)
    }
  }
  const form = document.createElement("form")
  form.innerHTML = `
    <div id="info">正在检查邀请…</div>
    <label>昵称 <input required name="name" autocomplete="nickname" maxlength="12" placeholder="牌桌上的名字"></label>
    <fieldset><legend>选择头像</legend><div id="avatars"></div></fieldset>
    <label id="secret" hidden>密码 <input name="password" type="password" autocomplete="off"></label><label id="money">带入 <input name="buyin" type="number" required></label>
    <label>座位 <select name="seat"><option value="0">快速入座</option></select></label>
    <div id="notice" role="alert"></div>
    <button type="submit" class="rui-btn" disabled>带入 1,000 · 加入房间</button>`
  if (english) {
    form.querySelector("legend")!.textContent = "Avatar"
    form.querySelector("option")!.textContent = "First available"
    form
      .querySelectorAll("label")
      .forEach(
        (label, i) => (label.firstChild!.textContent = ["Nickname ", "Password ", "Buy-in ", "Seat "][i]!),
      )
    form.querySelector("input")!.placeholder = "Table name"
    form.querySelector("#info")!.textContent = "Checking invitation…"
  }
  main.replaceChildren(heading, banner, form)
  const info = form.querySelector("#info")!
  const notice = form.querySelector("#notice")!
  const select = form.querySelector("select")!
  const submit = form.querySelector<HTMLButtonElement>("button")!
  const spectate = document.createElement("button")
  spectate.type = "button"
  spectate.className = "rui-btn"
  spectate.hidden = true
  spectate.textContent = L("观战", "Watch")
  spectate.onclick = () => {
    const data = new FormData(form)
    watch("watch", { Invite: invite, Password: String(data.get("password")), Name: String(data.get("name")) })
  }
  form.append(spectate)
  const avatars = form.querySelector("#avatars")!
  for (let i = 0; i < 10; i++) {
    const label = document.createElement("label")
    const radio = Object.assign(document.createElement("input"), {
      type: "radio",
      name: "avatar",
      value: String(i),
      checked: i === 0,
    })
    radio.ariaLabel = L("头像 ", "Avatar ") + (i + 1)
    label.append(radio, portrait(i))
    avatars.append(label)
  }
  async function request(fields: object): Promise<JoinReply> {
    const response = await fetch("/api/join", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ Invite: invite, ...fields }),
      signal: AbortSignal.timeout(6000),
    })
    return response.json()
  }

  async function refresh() {
    try {
      const { Spectate, Occupied, Error, Name, Small, Big, Initial, Access, Min, Max } = await request({})
      spectate.hidden = !Spectate
      if (!Occupied) {
        info.textContent = Error ? explain(Error) : L("邀请不可用", "Invalid invite")
        return
      }
      info.textContent = `${Name}　${L("盲注", "Blinds")} ${Small} / ${Big}　${Occupied.filter(Boolean).length} / ${Occupied.length} ${L("人", "players")}`
      document.getElementById("secret")!.hidden = Access !== "password"
      const buyin = form.querySelector<HTMLInputElement>("[name=buyin]")!
      buyin.min = String(Min)
      buyin.max = String(Max)
      if (!buyin.value) buyin.value = String(Initial)
      const willWait = Access === "approval" || Occupied.every(Boolean)
      document.getElementById("money")!.hidden = willWait
      buyin.disabled = willWait
      buyin.oninput = () => {
        submit.textContent = L("带入 ", "Buy in ") + buyin.value + L(" · 加入房间", " · Join room")
      }
      submit.textContent =
        Access === "approval"
          ? L("申请加入房间", "Apply to join")
          : Occupied.every(Boolean)
            ? L("加入候补", "Join queue")
            : L("带入 ", "Buy in ") + Initial.toLocaleString("en-US") + L(" · 加入房间", " · Join room")
      select.length = 1
      Occupied.forEach((taken, i) => {
        const option = new Option(
          `${i + 1} ${L("号座", "seat")}${taken ? L(" · 已入座", " · Taken") : ""}`,
          String(i + 1),
        )
        option.disabled = taken
        select.add(option)
      })
      submit.disabled = false
    } catch {
      info.textContent = L("无法连接房间，请刷新重试", "Connection failed. Reload to retry")
    }
  }
  form.onsubmit = async (event) => {
    event.preventDefault()
    if (submit.disabled) return
    submit.disabled = true
    notice.textContent = L("正在入座…", "Joining…")
    const data = new FormData(form)
    try {
      // Keep the same proof even if the successful join response is lost.
      localStorage.setItem(key, token)
      const result = await request({
        Token: token,
        Password: String(data.get("password")),
        Name: String(data.get("name")).trim(),
        Avatar: Number(data.get("avatar")),
        Seat: Number(data.get("seat")),
        Amount: Number(data.get("buyin")),
      })
      if (result.Error) {
        notice.textContent = explain(result.Error)
        localStorage.removeItem(key)
        await refresh()
        return
      }
      connect()
    } catch {
      notice.textContent = L("连接中断，请允许本地存储并重试", "Disconnected. Allow local storage and retry")
      submit.disabled = false
    }
  }

  let socket: WebSocket
  let view: View | undefined
  let ui: ReturnType<typeof table> | undefined
  let pending = localStorage.getItem(pendingKey)
  let online = false
  let retry = false
  let delay = 400
  let error = ""
  function render() {
    if (view && ui)
      ui.render(
        view,
        !online
          ? L("连接中断，正在重连…", "Reconnecting…")
          : pending
            ? L("等待服务器确认…", "Waiting for confirmation…")
            : "",
        error,
      )
  }
  function send(action: string, amount = 0) {
    if (!view || !online || pending || socket.readyState !== WebSocket.OPEN) return
    error = ""
    pending = JSON.stringify({
      ID: randomID(),
      Version: view.Version,
      Hand: view.Hand,
      Action: action,
      Amount: amount,
    })
    localStorage.setItem(pendingKey, pending)
    socket.send(pending)
    render()
  }
  function connect() {
    const url = new URL("/ws", location.href)
    url.protocol = location.protocol === "https:" ? "wss:" : "ws:"
    socket = new WebSocket(url)
    let confirmed = 0
    socket.onopen = () => socket.send(JSON.stringify({ Token: token, Invite: invite }))
    socket.onmessage = (event) => {
      const message = JSON.parse(event.data)
      if ("ID" in message) {
        if (!pending || message.ID !== JSON.parse(pending).ID) return
        if (message.Pending) {
          retry = true
          render()
          return
        }
        retry = false
        pending = null
        localStorage.removeItem(pendingKey)
        error = message.Error
        confirmed = message.Version
        // Wait for the committed view before unlocking a second action.
        if (view && view.Version >= confirmed) render()
      } else if (message.Error) {
        socket.onclose = null
        socket.close()
        main.append(archive())
        localStorage.removeItem(pendingKey)
        if (ui) {
          finish()
        } else {
          if (invite === "public") {
            localStorage.setItem("pb-record-" + token.slice(0, 12), token)
            localStorage.removeItem(key)
            token = randomID()
          }
          void refresh()
        }
      } else {
        if (message.Phase === "ended") {
          socket.onclose = null
          socket.close()
          localStorage.removeItem(pendingKey)
          finish()
          return
        }
        remember(token, message)
        view = message as View
        ui ??= table(send, (node, tab) => void showRecords(node, token, tab))
        if (pending && !view.Fault && (!online || retry)) {
          retry = false
          socket.send(pending)
        }
        if (view.Fault && pending) retry = true
        online = true
        delay = 400
        if (view.Version >= confirmed) render()
      }
    }
    socket.onclose = () => {
      online = false
      notice.textContent = L("连接中断，正在重连…", "Reconnecting…")
      render()
      setTimeout(connect, delay)
      delay = Math.min(delay * 2, 5000)
    }
  }
  for (const k of Object.keys(localStorage).filter((k) => k.startsWith("pb-record-"))) {
    const previous = localStorage.getItem(k)!
    const panel = document.createElement("section")
    const open = document.createElement("button")
    open.className = "rui-btn"
    open.textContent = L("查看往期记录", "Previous session")
    open.onclick = () => void showRecords(panel, previous)
    panel.append(open)
    main.append(panel)
  }
  if (localStorage.getItem(key)) connect()
  else void refresh()
}
