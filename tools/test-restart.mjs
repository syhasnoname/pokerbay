// Exercise actual process death with two browser connections and committed wagers.
import { test } from "node:test"
import assert from "node:assert/strict"
import { spawn } from "node:child_process"
import { once } from "node:events"
import { mkdtemp, rm } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { createInterface } from "node:readline"
import { setTimeout as delay } from "node:timers/promises"
import { chromium } from "playwright-core"

for (const mode of ["temporary", "persistent"]) {
  test("crash, reconnect, settle last hand · " + mode, { timeout: 35000 }, async (t) => {
    const dir = await mkdtemp(join(tmpdir(), "pb-restart-"))
    let child,
      port = "0",
      invite
    const start = async () => {
      child = spawn(
        "bin/pokerbay",
        [
          "--host",
          "127.0.0.1",
          "--port",
          port,
          "--mode",
          mode,
          "--data-dir",
          dir,
          "--action-seconds",
          "5",
          "--initial-seconds",
          "0",
        ],
        { stdio: ["ignore", "pipe", "inherit"] },
      )
      const lines = createInterface({ input: child.stdout })
      for await (const line of lines) {
        const addr = line.split(" ").at(-1)
        if (addr.includes("#join=")) {
          if (invite) assert.ok(addr === invite, "invitation changed during restart")
          invite = addr
          port = new URL(invite).port
        }
        if (addr.includes("#admin=")) return addr
      }
      throw new Error("server failed")
    }
    t.after(async () => {
      if (child?.kill()) await once(child, "exit")
      await rm(dir, { recursive: true, force: true })
    })
    const browser = await chromium.launch({ executablePath: process.env.CHROME })
    t.after(() => browser.close())
    const admin = await browser.newPage({ locale: "zh-CN" })
    await admin.goto(await start())
    const a = await browser.newPage({ locale: "zh-CN" }),
      b = await browser.newPage({ locale: "zh-CN" })
    const click = (p, name) => p.getByRole("button", { name, exact: true }).click()
    for (const [i, p] of [a, b].entries()) {
      p.setDefaultTimeout(10000)
      await p.goto(invite)
      await p.locator("[name=name]").fill("新手" + i)
      await p.getByRole("button", { name: /加入房间/ }).click()
      await click(p, "准备")
      await p.getByRole("button", { name: "取消准备" }).waitFor()
    }
    await click(a, "跟注 5")
    await b.getByRole("button", { name: "过牌", exact: true }).waitFor()
    admin.on("dialog", (d) => d.accept())
    await click(admin, "结束场次")
    await a.getByText("这是本场最后一手").waitFor()
    const cards = () => a.locator("#pair0 canvas").evaluateAll((rows) => rows.map((row) => row.ariaLabel))
    const initial = await cards()
    assert.equal(initial.length, 2)
    child.kill("SIGKILL")
    await once(child, "exit")
    await delay(5400)
    await start()
    await b.getByText("重连缓冲中").first().waitFor()
    await b.getByRole("button", { name: "过牌", exact: true }).waitFor()
    assert.deepEqual(await cards(), initial)
    assert.equal(await b.locator("#pot").innerText(), "底池 20")
    await click(b, "弃牌")
    await a.getByText(/场次已结束/).waitFor()
  })
}
