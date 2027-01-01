// Run with Node 22+ on Linux. Uses a fresh data directory for every run.
import assert from "node:assert/strict"
import { spawn } from "node:child_process"
import { randomBytes, createHash } from "node:crypto"
import { once } from "node:events"
import {
  readFileSync,
  appendFileSync,
  writeFileSync,
  statSync,
  readdirSync,
  mkdtempSync,
  renameSync,
} from "node:fs"
import { resolve, join } from "node:path"
import { createInterface } from "node:readline"
import { setTimeout as sleep } from "node:timers/promises"
import os from "node:os"
import { execFileSync } from "node:child_process"
const [binary, task = "smoke", destination = "test-results", amount] = process.argv.slice(2)
const exe = resolve(binary)
const dir = mkdtempSync(resolve(destination, task + "-"))
const key = () => randomBytes(32).toString("hex")
const now = () => performance.now()
const p95 = (list) => [...list].sort((a, b) => a - b)[Math.ceil(list.length * 0.95) - 1] ?? 0
const metrics = {
  task,
  start: new Date().toISOString(),
  arch: os.arch(),
  os: os.release(),
  cpu: os.cpus()[0].model,
  storage: execFileSync("df", ["-T", dir], { encoding: "utf8" }).trim(),
  binaryBytes: statSync(exe).size,
  sha256: createHash("sha256").update(readFileSync(exe)).digest("hex"),
  sessions: 0,
  hands: 0,
  actions: 0,
  retries: 0,
  history: 0,
  samples: 0,
  peakKiB: 0,
}
const report = (extra = {}) => {
  const data = { ...metrics, at: new Date().toISOString(), ...extra }
  writeFileSync(join(dir, "progress.tmp"), JSON.stringify(data, null, 2))
  renameSync(join(dir, "progress.tmp"), join(dir, "progress.json"))
  appendFileSync(join(dir, "samples.jsonl"), JSON.stringify(data) + "\n")
}
console.log(dir)
function children(pid) {
  const tasks = "/proc/" + pid + "/task/"
  return readdirSync(tasks).flatMap((t) => {
    try {
      return readFileSync(tasks + t + "/children", "utf8")
        .trim()
        .split(/\s+/)
        .map(Number)
        .filter(Boolean)
    } catch {
      return []
    }
  })
}
function rss(pid) {
  const size = readFileSync("/proc/" + pid + "/status", "utf8").match(/VmRSS:\s+(\d+)/)
  return Number(size[1]) + children(pid).reduce((a, p) => a + rss(p), 0)
}
async function until(fn, limit = 12000) {
  const start = now()
  while (!fn()) {
    if (now() - start > limit) throw Error("Timeout: " + fn.toString())
    await sleep(12)
  }
}
const times = []
async function server(folder, mode) {
  const start = now()
  const child = spawn(
    exe,
    [
      "--supervise",
      "--host",
      "127.0.0.1",
      "--port",
      "0",
      "--data-dir",
      folder,
      "--mode",
      mode,
      "--seats",
      "10",
      "--display-delay-seconds",
      "2",
      "--interval-minutes",
      "60",
      "--initial-chips",
      "2000",
    ],
    { stdio: ["ignore", "pipe", "pipe"] },
  )
  child.stderr.on("data", (b) => appendFileSync(join(dir, "server.log"), b))
  let url,
    admin,
    invite,
    boots = 0
  const lines = createInterface({ input: child.stdout })
  lines.on("line", (line) => {
    const addr = line.split(" ").at(-1)
    if (addr.includes("#join=")) {
      url = new URL(addr).origin
      invite = addr.split("=")[1]
    }
    if (addr.includes("#admin=")) {
      admin = addr.split("=")[1]
      boots++
    }
  })
  const stop = async () => {
    if (child.exitCode !== null || child.signalCode !== null) return
    child.kill()
    await once(child, "exit")
  }
  try {
    await until(() => boots === 1)
    let auth = ""
    async function api(path, body) {
      const response = await fetch(url + "/api/" + path, {
        method: "POST",
        headers: { "Content-Type": "application/json", Authorization: "Bearer " + auth },
        body: JSON.stringify(body),
        signal: AbortSignal.timeout(45000),
      })
      assert.ok(response.ok, path + " " + response.status)
      const data = await response.json()
      assert.ok(!data.Error, data.Error)
      return data
    }
    const manage = (Action, extra = {}) => api("manage", { Action, ...extra })
    const info = await api("join", { Invite: invite })
    assert.equal(info.Occupied.length, 10)
    metrics.startupMs = Math.ceil(now() - start)
    metrics.idleKiB = rss(child.pid)
    auth = (await manage("login", { Token: admin })).Token
    // The synthetic host renews its own login between sessions. A single
    // administrative session expires before the 72 hour run finishes.
    const password = key()
    if (task === "soak" || task === "smoke") await manage("password", { Password: password })
    async function connect(token) {
      const ws = new WebSocket(url.replace("http", "ws") + "/ws")
      const c = { ws, token }
      ws.onopen = () => ws.send(JSON.stringify({ Invite: invite, Token: token }))
      ws.onmessage = ({ data }) => {
        const msg = JSON.parse(data)
        if (msg.ID) c.ack = msg
        else c.view = msg
      }
      await until(() => c.view)
      assert.ok(c.view.Seats && !c.view.Error)
      return c
    }
    async function send(c, Action, Amount = 0, retry = false) {
      const { Version, Hand } = c.view
      const cmd = JSON.stringify({ ID: key(), Version, Hand, Action, Amount })
      for (let i = 0; i <= (retry ? 1 : 0); i++) {
        c.ack = null
        c.ws.send(cmd)
        await until(() => c.ack)
        assert.ok(!c.ack.Error, c.ack.Error)
        assert.equal(c.ack.Version, Version + 1)
        if (i === 0) {
          times.push(c.ack.Micros / 1000)
          metrics.actions++
        } else metrics.retries++
        await until(() => c.view.Version >= c.ack.Version)
      }
    }
    async function seat(count, approval = false) {
      const players = []
      if (approval) await manage("access", { Value: "approval" })
      for (let i = 0; i < count; i++) {
        const Token = key(),
          Name = "P" + i
        await api("join", { Invite: invite, Name, Token, Seat: i + 1 })
        if (approval) await manage("approve", { Value: Name })
        const c = await connect(Token)
        if (approval) await send(c, "accept", 2000)
        players.push(c)
        if (approval && i === 0) {
          await manage("access", { Value: "invite" })
          approval = false
        }
      }
      for (const c of players) {
        await until(() => players.every((p) => p.view.Version === players.at(-1).view.Version))
        await send(c, "ready")
      }
      await until(() => players.every((p) => p.view.Phase === "playing"))
      return players
    }
    return {
      child,
      manage,
      seat,
      connect,
      api,
      send,
      stop,
      get boots() {
        return boots
      },
      get invite() {
        return invite
      },
      async newRoom() {
        auth = (await manage("login", { Password: password })).Token
        invite = (await manage("new")).Room.Invite
      },
    }
  } catch (e) {
    await stop()
    throw e
  }
}
async function crash(mode, count) {
  const values = []
  for (let i = 0; i < count; i++) {
    const app = await server(join(dir, "trial-" + i), mode)
    try {
      const [a, b] = await app.seat(2)
      await app.send(a, "call", 5)
      await until(() => b.view.Pot === 20)
      const [worker] = children(app.child.pid)
      assert.ok(worker > 1)
      const start = now()
      process.kill(worker, "SIGKILL")
      await until(() => app.boots === 2)
      const c = await app.connect(a.token)
      const elapsed = now() - start
      for (const field of [
        "Hand",
        "Dealer",
        "Actor",
        "Pot",
        "Commitment",
        "Seats",
        "Board",
        "Mine",
        "Version",
      ])
        assert.deepEqual(c.view[field], a.view[field], field)
      assert.ok(c.view.Recover > 0)
      values.push(elapsed)
      report({
        completed: values.length,
        reconnectMs: elapsed,
        reconnectP95Ms: p95(values),
        maxMs: Math.max(...values),
        bufferMs: c.view.Recover - c.view.Now,
      })
      c.ws.close()
    } finally {
      await app.stop()
    }
  }
  report({
    complete: true,
    completed: count,
    reconnectP95Ms: p95(values),
    maxMs: Math.max(...values),
    passed: p95(values) <= 5000,
  })
}
async function mixed(hours) {
  const app = await server(join(dir, "room"), "persistent")
  const smoke = task === "smoke"
  const started = now()
  const step = smoke ? 45 : 10000
  metrics.intervalMs = step
  metrics.seats = 10
  metrics.verifiedHands = 0
  let audience, screen, players
  async function sample() {
    assert.equal(app.boots, 1)
    assert.equal(app.child.exitCode, null)
    const mem = rss(app.child.pid)
    metrics.peakKiB = Math.max(metrics.peakKiB, mem)
    if (!audience && metrics.sessions === 1 && metrics.hands === 0)
      metrics.fullKiB = Math.max(metrics.fullKiB || 0, mem)
    metrics.samples++
    const files = readdirSync(join(dir, "room", "backups")).filter((n) => n.endsWith(".pbb"))
    report({
      elapsedSeconds: (now() - started) / 1000,
      rssKiB: mem,
      p95Ms: p95(times),
      backups: files.length,
      dbBytes: readdirSync(join(dir, "room"))
        .filter((n) => n.startsWith("room.db"))
        .reduce((sum, n) => sum + statSync(join(dir, "room", n)).size, 0),
    })
    if (audience) {
      for (const Token of [audience, screen]) {
        const a = await app.api("watch", { Action: "poll", Token })
        if (a.Table) {
          assert.equal(a.Table.Mine, -1)
          assert.ok(!a.Table.Legal)
          if (Token === screen) assert.ok(Date.now() - a.Table.Now >= 1990)
          if (a.Table.Phase === "playing") assert.ok(a.Table.Seats.every((s) => !s.Cards))
        }
      }
    }
  }
  const target = started + hours * 3600000
  try {
    do {
      if (metrics.sessions) await app.newRoom()
      metrics.sessions++
      players = await app.seat(10, true)
      let hand = 0
      while (true) {
        await until(() => players[0].view.Phase === "playing" && players[0].view.Hand > hand)
        hand = players[0].view.Hand
        const base = players[0].view.Commitment
        assert.equal(base.length, 52)
        while (players[0].view.Phase === "playing") {
          await sample()
          const v = players[0].view
          const actor = players[v.Actor]
          await until(() => actor.view.Version === v.Version)
          assert.ok(actor.view.Legal)
          await sleep(step)
          if (!smoke && now() - started > hours * 3600000 + 600000) throw Error("Load exceeded deadline")
          // Rotate a full heads-up showdown among otherwise short hands.
          const showdown = hand % 4 === 1 && v.Seats.filter((s) => s.In && !s.Folded).length === 2
          const call = actor.view.Legal.Call
          const action = showdown ? (call ? "call" : "check") : "fold"
          await app.send(actor, action, action === "call" ? call : 0, metrics.actions % 17 === 0)
          await until(() => players[0].view.Version > v.Version)
        }
        const result = players[0].view
        assert.equal(result.Phase, "result")
        assert.deepEqual(result.Commitment, base)
        assert.equal(
          result.Seats.reduce((a, s) => a + s.Stack, 0),
          20000,
        )
        metrics.hands++
        metrics.verifiedHands++
        if (hand === 1 && !audience) {
          audience = (await app.api("watch", { Action: "watch", Invite: app.invite })).Token
          const link = (await app.manage("screen-link")).Screen
          screen = (await app.api("watch", { Action: "link", Value: link })).Token
        }
        if (hand === 1 || hand % 20 === 0) {
          const rec = await app.api("history", { Token: players[0].token })
          assert.equal(rec.Games.length, hand)
          assert.deepEqual(rec.Games.at(-1).Commitment, base)
          metrics.history++
        }
        if (hand >= (smoke ? 2 : 100) || (!smoke && now() >= target)) break
      }
      await app.manage("end")
      for (const p of players) p.ws.close()
      audience = screen = null
      const done = await app.api("history", { Token: players[0].token })
      assert.ok(done.Complete)
      assert.equal(done.Hands, hand)
      await sample()
    } while (smoke ? metrics.sessions < 2 : now() < target)
    const status = await app.manage("status")
    assert.ok(!status.Warning)
    report({
      complete: true,
      elapsedSeconds: (now() - started) / 1000,
      p95Ms: p95(times),
      maxMs: Math.max(...times),
      passed:
        p95(times) <= 30 &&
        app.boots === 1 &&
        metrics.startupMs <= 2000 &&
        metrics.idleKiB <= 50000 &&
        metrics.fullKiB <= 128000,
    })
  } finally {
    await app.stop()
  }
}
try {
  if (["temporary", "persistent"].includes(task)) await crash(task, Number(amount || 100))
  else if (["soak", "smoke"].includes(task)) await mixed(task === "smoke" ? 0.00001 : 72)
  else throw Error("Unknown scenario")
} catch (err) {
  report({ error: err.message.slice(0, 250), complete: false })
  throw err
}
