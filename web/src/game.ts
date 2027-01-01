import { portrait } from "./art"
import { table, type View } from "./table"

function randomID() {
  return Array.from(crypto.getRandomValues(new Uint8Array(32)), (n) => n.toString(16).padStart(2, "0")).join(
    "",
  )
}

interface JoinReply {
  Error?: string
  Occupied?: boolean[]
 Name:string; Small:number;Big:number;Initial:number;Min:number;Max:number;Access:string
}

export function enter(invite: string) {
  const key = "pokerbay:" + invite
  const pendingKey = key + ":pending"
  const token = localStorage.getItem(key) ?? randomID()
  const main = document.querySelector("main")!
  const banner = document.querySelector(".rui-well")!
  const heading = document.querySelector("h1")!
  heading.lastChild!.textContent = "PokerBay · 加入牌桌"
  main.id = "entry"
  const form = document.createElement("form")
  form.innerHTML = `
    <div id="info">正在检查邀请…</div>
    <label>昵称 <input required name="name" autocomplete="nickname" maxlength="12" placeholder="牌桌上的名字"></label>
    <fieldset><legend>选择头像</legend><div id="avatars"></div></fieldset>
    <label id="secret" hidden>密码 <input name="password" type="password" autocomplete="off"></label><label>座位 <select name="seat"><option value="0">快速入座</option></select></label>
    <div id="notice" role="alert"></div>
    <button type="submit" class="rui-btn" disabled>带入 1,000 · 加入房间</button>`
  main.replaceChildren(heading, banner, form)
  const info = form.querySelector("#info")!
  const notice = form.querySelector("#notice")!
  const select = form.querySelector("select")!
  const submit = form.querySelector<HTMLButtonElement>("button")!
  const avatars = form.querySelector("#avatars")!
  for (let i = 0; i < 10; i++) {
    const label = document.createElement("label")
    const radio = Object.assign(document.createElement("input"), {
      type: "radio",
      name: "avatar",
      value: String(i),
      checked: i === 0,
    })
    radio.ariaLabel = "头像 " + (i + 1)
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
      const { Occupied, Error,Name,Small,Big,Initial,Access } = await request({})
      if (!Occupied) {
        info.textContent = Error ?? "邀请不可用"
        return
      }
      info.textContent = `${Name}　盲注 ${Small} / ${Big}　${Occupied.filter(Boolean).length} / ${Occupied.length} 人`
      document.getElementById("secret")!.hidden=Access!=="password"
      submit.textContent=Access==="approval"?"申请加入房间":Occupied.every(Boolean)?"加入候补":"带入 "+Initial.toLocaleString("en-US")+" · 加入房间"
      select.length = 1
      Occupied.forEach((taken, i) => {
        const option = new Option(`${i + 1} 号座${taken ? " · 已入座" : ""}`, String(i + 1))
        option.disabled = taken
        select.add(option)
      })
      submit.disabled = false
    } catch {
      info.textContent = "无法连接房间，请刷新重试"
    }
  }
  form.onsubmit = async (event) => {
    event.preventDefault()
    if (submit.disabled) return
    submit.disabled = true
    notice.textContent = "正在入座…"
    const data = new FormData(form)
    try {
      // Keep the same proof even if the successful join response is lost.
      localStorage.setItem(key, token)
      const result = await request({
        Token: token,
 Password:String(data.get("password")),
        Name: String(data.get("name")).trim(),
        Avatar: Number(data.get("avatar")),
        Seat: Number(data.get("seat")),
      })
      if (result.Error) {
        notice.textContent = result.Error
        localStorage.removeItem(key)
        await refresh()
        return
      }
      connect()
    } catch {
      notice.textContent = "连接中断，请允许本地存储并重试"
      submit.disabled = false
    }
  }

  let socket: WebSocket
  let view: View | undefined
  let ui: ReturnType<typeof table> | undefined
  let pending = localStorage.getItem(pendingKey)
  let online = false
  let delay = 400
  let error = ""
  function render() {
    if (view && ui) ui.render(view, !online ? "连接中断，正在重连…" : pending ? "等待服务器确认…" : "", error)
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
        pending = null
        localStorage.removeItem(pendingKey)
        error = message.Error
        confirmed = message.Version
        // Wait for the committed view before unlocking a second action.
        if (view && view.Version >= confirmed) render()
      } else if (message.Error) {
        socket.onclose = null
        socket.close()
        localStorage.removeItem(key)
        localStorage.removeItem(pendingKey)
        if (ui) location.reload()
        else void refresh()
      } else {
        if(message.Phase==="ended"){socket.onclose=null;socket.close();localStorage.removeItem(key);localStorage.removeItem(pendingKey);main.id="entry";main.textContent="场次已结束，请使用新的邀请链接。";return}
 view = message as View
        ui ??= table(send)
        if (!online && pending) socket.send(pending)
        online = true
        delay = 400
        if (view.Version >= confirmed) render()
      }
    }
    socket.onclose = () => {
      online = false
      notice.textContent = "连接中断，正在重连…"
      render()
      setTimeout(connect, delay)
      delay = Math.min(delay * 2, 5000)
    }
  }
  if (localStorage.getItem(key)) connect()
  else void refresh()
}
