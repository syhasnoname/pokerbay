import assert from "node:assert/strict"
import { test } from "node:test"
import { chromium } from "playwright-core"
import { startServer } from "./server.mjs"

test("desktop and touch entry load with all external requests blocked", async (t) => {
  const url = await startServer(t)
  const browser = await chromium.launch({ executablePath: process.env.CHROME })
  t.after(() => browser.close())
  const errors = []

  const sizes = [[1280, 800], [768, 1024], [390, 844], [844, 390], [320, 568], [568, 320], [480, 320]]
  for (const [width, height] of sizes) {
    const mobile = width < 1024
    const page = await browser.newPage({ viewport: { width, height }, isMobile: mobile, hasTouch: mobile })
    page.setDefaultTimeout(5000)
    page.on("pageerror", error => errors.push(error.message))
    page.on("response", response => {
      if (!response.ok()) errors.push(response.url())
    })
    await page.route("**/*", route => {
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
      return visualViewport.width === expectedWidth && root.scrollWidth <= expectedWidth &&
        root.scrollHeight <= visualViewport.height &&
        target.height >= 44 && target.width >= 44 &&
        [...document.images].every(img => img.complete && img.naturalWidth > 0)
    }, width)
    assert.ok(fits, size)

    // A failed probe must clear the last result and allow another attempt.
    const probe = () => mobile ? button.tap() : button.press("Enter")
    await page.route("**/api/room", route => route.abort(), { times: 1 })
    await probe()
    await page.getByText("连接失败，请重试").waitFor()
    assert.equal(await page.locator("#room").innerText(), "—")
    await probe()
    await page.getByText("连接正常").waitFor()
    await page.close()
  }
  assert.deepEqual(errors, [])
})
