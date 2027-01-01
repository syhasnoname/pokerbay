import assert from "node:assert/strict"
import { test } from "node:test"
import { chromium } from "playwright-core"
import { startServer } from "./server.mjs"

test("desktop and touch entry load with all external requests blocked", async (t) => {
  const url = await startServer(t)
  const browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const errors = []

  const sizes = [
    [1280, 800],
    [768, 1024],
    [390, 844],
    [844, 390],
    [320, 568],
    [568, 320],
    [480, 320],
  ]
  for (const [width, height] of sizes) {
    const mobile = width < 1024
    const page = await browser.newPage({
      locale: "zh-CN",
      viewport: { width, height },
      isMobile: mobile,
      hasTouch: mobile,
    })
    page.setDefaultTimeout(5000)
    page.on("pageerror", (error) => errors.push(error.message))
    page.on("response", (response) => {
      if (!response.ok()) errors.push(response.url())
    })
    await page.route("**/*", (route) => {
      const request = route.request().url()
      if (new URL(request).origin === url.origin) return route.continue()
      errors.push(request)
      return route.abort()
    })
    await page.goto(url.href)
    await page.getByText("连接正常").waitFor()
    assert.equal(await page.locator("#room").innerText(), "PokerBay")
    assert.equal(await page.locator("#address").innerText(), url.origin)
    const button = page.getByRole("button", { name: "检查连接" })
    const size = `${width}x${height}`
    await page.screenshot({ path: `test-results/${size}.png` })
    const fits = await page.evaluate((expectedWidth) => {
      const root = document.documentElement
      const target = document.querySelector("button").getBoundingClientRect()
      return (
        visualViewport.width === expectedWidth &&
        root.scrollWidth <= expectedWidth &&
        root.scrollHeight <= visualViewport.height &&
        target.height >= 44 &&
        target.width >= 44 &&
        [...document.images].every((img) => img.complete && img.naturalWidth > 0)
      )
    }, width)
    assert.ok(fits, size)

    // A failed probe must clear the last result and allow another attempt.
    const probe = () => (mobile ? button.tap() : button.press("Enter"))
    await page.route("**/api/room", (route) => route.abort(), { times: 1 })
    await probe()
    await page.getByText("连接失败，请重试").waitFor()
    assert.equal(await page.locator("#room").innerText(), "—")
    await probe()
    await page.getByText("连接正常").waitFor()
    await page.close()
  }
  assert.deepEqual(errors, [])
})

test("two private seats, lost call receipt, showdown and next deal", { timeout: 45000 }, async (t) => {
  const url = await startServer(t, true)
  const browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const errors = []
  const desk = await browser.newPage({ locale: "zh-CN", viewport: { width: 1280, height: 800 } })
  const phone = await browser.newPage({
    locale: "zh-CN",
    viewport: { width: 390, height: 844 },
    isMobile: true,
    hasTouch: true,
  })
  const calls = []
  const snapshots = []
  let dropped = false
  await desk.routeWebSocket("**/ws", (socket) => {
    const server = socket.connectToServer()
    socket.onMessage((message) => {
      const data = JSON.parse(message)
      if (data.Action === "call") calls.push(data)
      server.send(message)
    })
    server.onMessage((message) => {
      const data = JSON.parse(message)
      if (data.Seats) snapshots.push(data)
      if (!dropped && data.ID && data.ID === calls[0]?.ID && !data.Error) {
        dropped = true
        socket.close()
        return
      }
      socket.send(message)
    })
  })
  for (const [i, page] of [desk, phone].entries()) {
    page.setDefaultTimeout(9000)
    page.on("pageerror", (error) => errors.push(error.message))
    page.on("console", (message) => {
      if (message.type() === "error") errors.push(message.text())
    })
    await page.goto(url.href)
    await page.locator("input[name=name]").fill(i ? "水手" : "小船")
    await page
      .locator("#avatars label")
      .nth(i + 1)
      .click()
    if (i) await page.screenshot({ path: "test-results/invite.png" })
    await page.getByRole("button", { name: /加入房间/ }).click()
    await page.getByRole("button", { name: "准备", exact: true }).click()
    await page.getByRole("button", { name: "取消准备" }).waitFor()
  }
  const click = (page, label) => page.getByRole("button", { name: label, exact: true }).click()
  await desk.locator("#call").waitFor()
  await desk.screenshot({ path: "test-results/game-desktop.png" })
  await phone.screenshot({ path: "test-results/game-mobile.png" })
  assert.equal(await desk.locator("#pair0 .card").count(), 2)
  assert.equal(await phone.locator("#pair5 [aria-label=背面]").count(), 2)
  await click(desk, "3BB")
  assert.equal(await desk.locator("#raise").textContent(), "加注到 30")
  await desk.getByLabel("本轮总额").fill("18")
  assert.ok(await desk.locator("#raise").isDisabled())
  await click(desk, "跟注 5")
  await desk.waitForFunction(
    () =>
      document.querySelector("#balance")?.textContent === "筹码 990" &&
      !Object.keys(localStorage).some((key) => key.endsWith(":pending")),
  )
  assert.equal(dropped, true)
  assert.equal(calls.length, 2)
  assert.deepEqual(calls[0], calls[1])
  assert.equal(snapshots.at(-1).Pot, 20)
  assert.ok(
    snapshots.filter((v) => v.Phase === "playing").every((v) => !v.Seats[1].Cards && !v.Hole && !v.Invite),
  )
  await click(phone, "过牌")
  await phone.getByText("第 1 手 · 翻牌").waitFor()
  await click(phone, "1/2")
  await phone.setViewportSize({ width: 844, height: 390 })
  assert.equal(await phone.locator("#raise").textContent(), "下注 10")
  await phone.screenshot({ path: "test-results/game-landscape.png" })
  await click(phone, "下注 10")
  await click(desk, "跟注 10")
  await phone.setViewportSize({ width: 390, height: 844 })
  for (const street of ["转牌", "河牌"]) {
    await phone.getByText("第 1 手 · " + street).waitFor()
    await click(phone, "过牌")
    await click(desk, "过牌")
  }
  for (const page of [desk, phone]) {
    await page.getByText("第 1 手 · 结算").waitFor()
    const stacks = await page.locator(".stack").allTextContents()
    assert.equal(
      stacks.reduce((sum, n) => sum + Number(n), 0),
      2000,
    )
    assert.equal(await page.locator("#board [role=img]").count(), 5)
    assert.equal(await page.locator("#pot").innerText(), "已分配 40")
  }
  await phone.screenshot({ path: "test-results/showdown.png" })
  await phone.getByText("第 2 手 · 翻牌前").waitFor()
  await phone.getByRole("button", { name: "跟注 5" }).waitFor()
  await desk.reload()
  await desk.getByText("第 2 手 · 翻牌前").waitFor()
  assert.equal(await desk.locator("#seat0").getAttribute("data-seat"), "1")
  assert.deepEqual(errors, [])
})

test("one-time admin, approval, seat reservation, lock and session end", { timeout: 35000 }, async (t) => {
  const url = await startServer(t, "admin")
  const browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const admin = await browser.newPage({ locale: "zh-CN" })
  const player = await browser.newPage({ locale: "zh-CN", viewport: { width: 390, height: 844 } })
  const errors = []
  for (const page of [admin, player]) {
    page.setDefaultTimeout(8000)
    page.on("pageerror", (e) => errors.push(e.message))
  }
  await admin.goto(url.href)
  await admin.getByText("生成二维码").click()
  await admin.locator("#qr").waitFor()
  await admin.locator("#access").selectOption("approval")
  await admin.locator("#change").click()
  await player.goto(url.href)
  await player.getByText(/入口无效/).waitFor()
  await player.goto(url.origin + "/#join=public")
  await player.locator("[name=name]").fill("待批")
  await player.getByRole("button", { name: "申请加入房间" }).click()
  await player.locator("#turn").getByText("等待房主审批").waitFor()
  await admin.getByRole("button", { name: "批准", exact: true }).click()
  await player.getByRole("button", { name: "确认入座" }).click()
  await player.getByRole("button", { name: "准备", exact: true }).waitFor()
  await admin.getByRole("button", { name: "锁房" }).click()
  await admin.getByRole("button", { name: "解锁" }).waitFor()
  admin.on("dialog", (d) => d.accept())
  await admin.getByRole("button", { name: "结束场次" }).click()
  await player.getByText(/场次已结束/).waitFor()
  await admin.getByRole("button", { name: "创建新场次" }).click()
  await admin.getByRole("button", { name: "锁房" }).waitFor()
  assert.deepEqual(errors, [])
})

test("persistent admin creates, verifies, downloads and restores a backup", { timeout: 35000 }, async (t) => {
  const url = await startServer(t, "admin", ["--mode", "persistent"])
  const browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const page = await browser.newPage({ locale: "zh-CN" })
  const errors = []
  page.on("pageerror", (e) => errors.push(e.message))
  page.setDefaultTimeout(7000)
  await page.goto(url.href)
  const click = (name) => page.getByRole("button", { name, exact: true }).first().click()
  await click("备份与恢复")
  await click("手动备份")
  await page.getByText("加密备份已保存并校验").waitFor()
  await click("校验")
  await page.locator("#backup-result").getByText("校验通过").waitFor()
  const downloaded = page.waitForEvent("download")
  await click("下载")
  assert.match((await downloaded).suggestedFilename(), /\.pbb$/)
  page.on("dialog", (d) => d.accept())
  await click("预览恢复")
  await page.getByText(/最后结算第/).waitFor()
  await click("确认恢复")
  await page.locator("#login").waitFor()
  assert.deepEqual(errors, [])
})

test("chat, language, desktop windows and cache scope", async (t) => {
  const url = await startServer(t, true)
  const browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const page = await browser.newPage({ locale: "en-US" })
  page.setDefaultTimeout(7000)
  let sockets = 0
  page.on("websocket", () => sockets++)
  await page.goto(url.href)
  await page.locator("input[name=name]").fill("过牌")
  await page.getByText(/Join room/).click()
  await page.locator("#tools").getByText("Chat").click()
  await page.locator(".aux").getByText("All In").click()
  await page.locator(".bubble").getByText("All In").waitFor()
  await page.getByText("过牌 › All In", { exact: true }).waitFor()
  await page.locator(".aux header").getByText("−").click()
  await page.locator("#tasks button").click()
  await page.locator("#tools").getByText("Settings").click()
  await page.getByText("简体中文").click()
  await page.locator("#controls").getByText("准备").waitFor()
  assert.equal(sockets, 1)
  assert.equal(await page.locator("#balance").textContent(), "筹码 1000")
  await page.screenshot({ path: "test-results/windows.png" })
  const paths = await page.evaluate(async () => {
    await navigator.serviceWorker.ready
    return (await (await caches.open("pokerbay-ui-1")).keys()).map((r) => r.url)
  })
  assert.ok(paths.length > 2 && paths.every((p) => new URL(p).pathname.startsWith("/assets/")))
})

test("pair a read-only TV and revoke it", async (t) => {
  const url = await startServer(t, "admin"),
    browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const admin = await browser.newPage({ locale: "zh-CN" }),
    tv = await browser.newPage({ locale: "zh-CN" })
  tv.setDefaultTimeout(6000)
  admin.setDefaultTimeout(6000)
  await admin.goto(url.href)
  await tv.goto(url.origin + "/#pair")
  await tv.getByText(/配对码/).waitFor()
  const code = (await tv.locator("main").innerText()).match(/[A-Z2-7]{8}/)[0]
  await admin.locator("#code").fill(code)
  await admin.locator("#pair").click()
  await tv.getByText("只读观战").waitFor()
  await tv.screenshot({ path: "test-results/screen.png" })
  await admin.locator("#devices button").click()
  await tv.getByText(/观战已结束/).waitFor()
  assert.equal(await tv.locator("#stage").count(), 0)
})

test("single-card reveal, replay and offline evidence", { timeout: 30000 }, async (t) => {
  const url = await startServer(t, "admin"),
    browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const page = () => browser.newPage({ locale: "zh-CN" })
  const admin = await page(),
    a = await page(),
    b = await page()
  for (const p of [a, b, admin]) p.setDefaultTimeout(8500)
  await admin.goto(url.href)
  await admin.locator("#invite[href]").waitFor()
  const invite = await admin.locator("#invite").getAttribute("href")
  for (const [i, p] of [a, b].entries()) {
    await p.goto(invite)
    await p.locator("[name=name]").fill(i ? '乙<"牌>' : "甲")
    await p.getByRole("button", { name: /加入房间/ }).click()
    await p.getByRole("button", { name: "准备", exact: true }).click()
  }
  await a.getByRole("button", { name: "弃牌", exact: true }).click()
  await a.getByText("亮左").click()
  await b.locator("#pair5 .card").first().waitFor()
  await b.locator("#tools").getByText("牌谱").click()
  await b.frameLocator("iframe").getByText("可见牌与承诺一致").waitFor()
  admin.on("dialog", (d) => d.accept())
  await admin.getByText("结束场次").click()
  const file = b.waitForEvent("download")
  await b.getByText("下载个人 HTML 记录").click()
  const path = "test-results/record.html"
  await (await file).saveAs(path)
  const offline = await browser.newPage({ viewport: { width: 390, height: 844 }, offline: true })
  offline.setDefaultTimeout(4500)
  const network = []
  offline.on("request", (r) => {
    if (r.url().startsWith("http")) network.push(r.url())
  })
  await offline.goto("file://" + process.cwd() + "/" + path)
  await offline.getByText("可见牌与承诺一致").waitFor()
  const record = await offline.evaluate(() => JSON.parse(document.querySelector("#record").textContent))
  assert.equal(record.Name, '乙<"牌>')
  const h = record.Games[0]
  assert.equal(Object.keys(h.Evidence).length, 3)
  assert.equal(h.Steps.at(-1).Seats[0].Cards[1], "")
  await offline.screenshot({ path: "test-results/offline.png" })
  const visible = h.Steps.at(-1).Seats[0].Cards[0]
  await offline.locator("#prev").click()
  assert.ok(!(await offline.locator("#table").textContent()).includes(visible))
  const results = await offline.evaluate(() => {
    const h = JSON.parse(document.querySelector("#record").textContent).Games[0]
    const check = window.verify
    const first = check(h)
    const wrong = structuredClone(h)
    wrong.Steps[0].Seats[1].Cards[0] = "X"
    const conflict = check(wrong)
    const absent = check({ ...h, Commitment: null })
    delete h.Evidence["0-0"]
    const second = check(h)
    h.Evidence["1-1"].Position++
    const third = check(h)
    h.Format = 999
    return [first, second, third, check(h), conflict, absent]
  })
  assert.match(results[1], /无法验证/)
  assert.match(results[2], /验证失败/)
  assert.match(results[3], /无法验证/)
  assert.match(results[4], /验证失败/)
  assert.match(results[5], /无法验证/)
  assert.deepEqual(network, [])
})

test("ten seats retain orientation and typed amount while rotating", { timeout: 35000 }, async (t) => {
  const url = await startServer(t, true, ["--seats", "10"])
  const browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const phone = await browser.newPage({
    locale: "zh-CN",
    isMobile: true,
    hasTouch: true,
    viewport: { width: 390, height: 844 },
  })
  phone.setDefaultTimeout(8500)
  await phone.goto(url.href)
  await phone.locator("[name=name]").fill("水手")
  await phone.locator("[name=seat]").selectOption("4")
  await phone.getByRole("button", { name: /加入房间/ }).tap()
  await phone.locator("#seat0").waitFor()
  await phone.evaluate(async () => {
    const Invite = location.hash.split("=")[1]
    window.testSeats = []
    for (let i = 1; i <= 10; i++) {
      if (i === 4) continue
      const Token = crypto.randomUUID().replaceAll("-", "") + crypto.randomUUID().replaceAll("-", "")
      const info = await fetch("/api/join", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ Token, Invite, Seat: i, Name: "P" + i }),
      })
      if (!(await info.json()).OK) throw Error("Join failed")
      await new Promise((resolve, reject) => {
        const ws = new WebSocket("ws://" + location.host + "/ws")
        window.testSeats.push(ws)
        ws.onopen = () => ws.send(JSON.stringify({ Invite, Token }))
        let sent = false
        ws.onmessage = ({ data }) => {
          const v = JSON.parse(data)
          if (v.Error) reject(Error(v.Error))
          if (v.ID) resolve()
          if (v.Seats && !sent) {
            sent = true
            ws.send(JSON.stringify({ ID: "ready", Version: v.Version, Hand: v.Hand, Action: "ready" }))
          }
        }
      })
    }
  })
  await phone.getByRole("button", { name: "准备", exact: true }).tap()
  await phone.locator("#call").waitFor()
  await phone.getByLabel("本轮总额").fill("75")
  for (const [width, height] of [
    [390, 844],
    [844, 390],
    [768, 1024],
    [1280, 800],
  ]) {
    await phone.setViewportSize({ width, height })
    await phone.evaluate(
      () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
    )
    assert.equal(await phone.locator("#raise").innerText(), "加注到 75")
    const ids = await phone.locator(".seat").evaluateAll((nodes) => nodes.map((n) => n.dataset.seat))
    assert.deepEqual(ids, ["4", "5", "6", "7", "8", "9", "10", "1", "2", "3"])
    assert.equal(await phone.locator(".pair .card").count(), 20)
    assert.ok(
      await phone
        .locator(".stack")
        .evaluateAll((nodes) => nodes.every((n) => n.scrollWidth <= n.clientWidth)),
      "clipped stack at " + width,
    )
    assert.equal(await phone.locator(".pair [aria-label=背面]").count(), 18)
    await phone.screenshot({ path: "test-results/ten-" + width + ".png" })
  }
})
