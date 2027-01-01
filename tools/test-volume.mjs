// Exercise an M2 snapshot on disposable, host-local Docker volumes.
import { execFileSync } from "node:child_process"
import { resolve } from "node:path"
import { randomBytes } from "node:crypto"
import { setTimeout as sleep } from "node:timers/promises"
import assert from "node:assert/strict"

const id = () => randomBytes(32).toString("hex")
const volume = "pokerbay-test-" + id().slice(0, 12),
  backup = volume + "-rollback"
const old = resolve(process.argv[2]),
  image = process.argv[3] || "pokerbay:local-rc"
const docker = (...args) => execFileSync("docker", args, { encoding: "utf8", timeout: 30000 }).trim()
const containers = [],
  volumes = []
function create(data, m2) {
  const cid = docker(
    "create",
    "--pull=never",
    "-p",
    "127.0.0.1::8080",
    "-v",
    data + ":/data",
    ...(m2 ? ["--mount", "type=bind,src=" + old + ",dst=/old,readonly", "--entrypoint", "/old"] : []),
    image,
    "--mode",
    "persistent",
  )
  containers.push(cid)
  return cid
}
async function wait(fn) {
  for (let i = 0; i < 100; i++) {
    if (fn()) return
    await sleep(100)
  }
  throw Error("Timed out")
}
async function start(cid) {
  docker("start", cid)
  let secret
  await wait(() => {
    secret = docker("logs", cid).match(/#admin=(\w+)/)?.[1]
    return secret
  })
  const url = "http://" + docker("port", cid, "8080/tcp")
  let token
  const api = async (path, body) => {
    const r = await fetch(url + "/api/" + path, {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer " + token },
      body: JSON.stringify(body),
    })
    assert.ok(r.ok, path)
    const data = await r.json()
    assert.equal(data.Error, undefined)
    return data
  }
  const manage = (Action, params = {}) => api("manage", { Action, ...params })
  token = (await manage("login", { Token: secret })).Token
  return { api, manage, url }
}
try {
  for (const v of [volume, backup]) {
    assert.equal(docker("volume", "create", v), v)
    volumes.push(v)
  }
  const initial = create(volume, true),
    rollback = create(backup, true)
  const m2 = await start(initial)
  const invite = (await m2.manage("status")).Room.Invite
  await m2.manage("settings", { Changes: { "table.seats": 8 } })
  const people = [id(), id()]
  for (const [i, Token] of people.entries())
    await m2.api("join", { Invite: invite, Token, Name: "Player" + i })
  docker("stop", initial)
  const saved = execFileSync("docker", ["cp", initial + ":/data/.", "-"])
  execFileSync("docker", ["cp", "-", rollback + ":/data/"], { input: saved })
  const current = create(volume, false)
  const app = await start(current)
  const status = await app.manage("status")
  assert.equal(status.Room.Invite, invite)
  assert.equal(status.Room.Players.length, 2)
  assert.equal(status.Saved["table.seats"], 8)
  assert.ok((await app.manage("list")).Files.some((f) => f.Kind === "upgrade" && f.Valid))
  const players = people.map((Token) => {
    const ws = new WebSocket(app.url.replace("http", "ws") + "/ws")
    const p = { ws }
    ws.onopen = () => ws.send(JSON.stringify({ Token, Invite: invite }))
    ws.onmessage = ({ data }) => {
      const msg = JSON.parse(data)
      if (msg.Seats) p.v = msg
    }
    return p
  })
  const send = (p, Action) =>
    p.ws.send(JSON.stringify({ ID: id(), Version: p.v.Version, Hand: p.v.Hand, Action }))
  await wait(() => players.every((p) => p.v && !p.v.Recover))
  for (const p of players) send(p, "ready")
  await wait(() => players[0].v.Phase === "playing")
  send(players[0], "fold")
  await wait(() => players[0].v.Phase === "result")
  await app.manage("end")
  for (const p of players) p.ws.close()
  docker("stop", current)
  const fresh = create(volume, false)
  const next = await start(fresh)
  const previous = await next.api("history", { Token: people[0] })
  assert.equal(previous.Games.length, 1)
  assert.equal(previous.Stack, 995)
  assert.equal((await next.manage("new")).Room.Occupied.length, 8)
  docker("stop", fresh)
  const prior = await start(rollback)
  const info = await prior.manage("status")
  assert.equal(info.Room.Invite, invite)
  assert.equal(info.Room.Players[0].Stack, 1000)
  assert.equal(info.Saved["table.seats"], 8)
  console.log("PASS install, upgrade backup, hand, container recreation, personal history and rollback")
} finally {
  for (const cid of containers) docker("rm", "-f", cid)
  for (const v of volumes) docker("volume", "rm", v)
}
