// Run with a single released executable on the target OS. No project dependencies.
import { spawn } from "node:child_process"
import { randomBytes } from "node:crypto"
import { once } from "node:events"
import { copyFileSync, mkdtempSync, rmSync } from "node:fs"
import { join } from "node:path"
import { tmpdir, arch, platform } from "node:os"
import { createInterface } from "node:readline"
import { setTimeout as sleep } from "node:timers/promises"
import assert from "node:assert/strict"
const dir = mkdtempSync(join(tmpdir(), "pokerbay-native-"))
const exe = join(dir, process.platform === "win32" ? "pokerbay.exe" : "pokerbay")
const id = () => randomBytes(32).toString("hex")
let child, url, invite, secret
async function wait(fn) {
  for (let i = 0; i < 240; i++) {
    if (fn()) return
    await sleep(50)
  }
  throw Error("Timeout " + fn)
}
async function start(mode) {
  secret = null
  child = spawn(exe, ["--host", "127.0.0.1", "--port", "0", "--mode", mode], {
    cwd: dir,
    windowsHide: true,
    stdio: ["ignore", "pipe", "inherit"],
  })
  createInterface({ input: child.stdout }).on("line", (line) => {
    const addr = line.split(" ").at(-1)
    if (addr.includes("#join=")) {
      url = new URL(addr).origin
      invite = addr.split("=")[1]
    }
    if (addr.includes("#admin=")) secret = addr.split("=")[1]
  })
  await wait(() => secret)
  const html = await fetch(url)
  assert.match(await html.text(), /PokerBay/)
  const admin = await api("manage", { Action: "login", Token: secret })
  assert.ok(admin.Admin)
}
async function api(path, body) {
  const r = await fetch(url + "/api/" + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(5000),
  })
  const result = await r.json()
  assert.ok(!result.Error, result.Error)
  return result
}
async function stop() {
  if (child?.exitCode === null && child.signalCode === null) {
    child.kill("SIGKILL")
    await once(child, "exit")
  }
}
async function connect(Token) {
  const ws = new WebSocket(url.replace("http", "ws") + "/ws")
  const p = { ws }
  ws.onopen = () => ws.send(JSON.stringify({ Token, Invite: invite }))
  ws.onmessage = ({ data }) => {
    const msg = JSON.parse(data)
    if (msg.Seats) p.v = msg
    if (msg.ID) p.ack = msg
  }
  await wait(() => p.v)
  return p
}
function send(p, Action, Amount = 0) {
  const cmd = JSON.stringify({ ID: id(), Action, Amount, Version: p.v.Version, Hand: p.v.Hand })
  p.ws.send(cmd)
  return cmd
}
try {
  copyFileSync(process.argv[2], exe)
  for (const mode of ["temporary", "persistent"]) {
    await start(mode)
    const tokens = [id(), id()]
    for (const [i, Token] of tokens.entries()) await api("join", { Invite: invite, Token, Name: "Test" + i })
    const [a, b] = await Promise.all(tokens.map(connect))
    send(a, "ready")
    send(b, "ready")
    await wait(() => a.v.Phase === "playing")
    const cmd = send(a, "call", 5)
    await wait(() => a.v.Pot === 20 && b.v.Actor === 1)
    const old = invite
    await stop()
    await start(mode)
    assert.equal(invite, old)
    const [c, d] = await Promise.all(tokens.map(connect))
    for (const k of ["Commitment", "Seats", "Pot", "Actor", "Dealer", "Hand"])
      assert.deepEqual(c.v[k], a.v[k], k)
    c.ws.send(cmd)
    await wait(() => c.ack && c.ack.Version === a.v.Version)
    await wait(() => !d.v.Recover)
    send(d, "fold")
    await wait(() => c.v.Phase === "result")
    const rec = await api("history", { Token: tokens[0] })
    assert.equal(rec.Games.length, 1)
    assert.equal(rec.Stack, 1010)
    await stop()
    console.log("PASS", platform(), arch(), mode, "admin, join, call, crash, reconnect, retry and settle")
  }
} finally {
  await stop()
  rmSync(dir, { force: true, recursive: true, maxRetries: 5 })
}
