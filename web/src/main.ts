import { english, L } from "./locale"
if ("serviceWorker" in navigator && isSecureContext)
  void navigator.serviceWorker.register("/sw.js").catch(() => {})
if (english) {
  document.title = "PokerBay · Room"
  document.querySelector("h1")!.lastChild!.textContent = "Room"
  document.querySelectorAll("dt").forEach((label, i) => (label.textContent = i ? "Server" : "Room name"))
  document.getElementById("check")!.lastChild!.textContent = "Check connection"
  document.querySelectorAll("footer a").forEach((a, i) => (a.textContent = i ? "Admin" : "Join"))
  document.querySelector("footer span:last-child")!.lastChild!.textContent =
    " · Use your invite link for private rooms"
}
import { watch } from "./watch"
import { admin } from "./admin"
import { enter } from "./game"
const room = document.querySelector<HTMLElement>("#room")!
const address = document.querySelector<HTMLElement>("#address")!
const indicator = document.querySelector<HTMLElement>("#status")!
const check = document.querySelector<HTMLButtonElement>("#check")!

address.textContent = location.origin

async function checkConnection(): Promise<void> {
  check.disabled = true
  indicator.dataset.state = "pending"
  indicator.textContent = L("正在检查连接…", "Checking…")
  room.textContent = "—"
  try {
    const response = await fetch("/api/room", {
      cache: "no-store",
      signal: AbortSignal.timeout(5000),
    })
    if (!response.ok) throw new Error("Room unavailable")
    const data: unknown = await response.json()
    if (
      typeof data !== "object" ||
      data === null ||
      !("name" in data) ||
      typeof data.name !== "string" ||
      !data.name.trim()
    ) {
      throw new Error("Invalid room name")
    }
    room.textContent = data.name
    indicator.dataset.state = "success"
    indicator.textContent = L("连接正常", "Connected")
  } catch {
    indicator.dataset.state = "error"
    indicator.textContent = L("连接失败，请重试", "Connection failed. Retry")
  } finally {
    check.disabled = false
  }
}

check.addEventListener("keydown", (event) => {
  if (event.key === "Enter" && (event.repeat || event.isComposing)) {
    event.preventDefault()
  }
})
check.addEventListener("click", checkConnection)
const invite = new URLSearchParams(location.hash.slice(1)).get("join")
if (location.hash === "#admin" || location.hash.startsWith("#admin=")) admin(location.hash.slice(7))
else if (location.hash.startsWith("#screen=")) watch("link", { Value: location.hash.slice(8) })
else if (["#screen", "#pair", "#viewer"].includes(location.hash)) watch(location.hash.slice(1))
else if (invite) enter(invite)
else void checkConnection()
window.addEventListener("hashchange", () => location.reload())
