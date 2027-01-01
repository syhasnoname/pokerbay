import assert from "node:assert/strict"
import { readFile, readdir } from "node:fs/promises"
import { test } from "node:test"
import { startServer } from "./server.mjs"

test("the standalone Go executable serves the complete Vite build", async (t) => {
  const url = await startServer(t)
  const assets = await readdir("web/dist/assets")
  const types = {
    html: /^text\/html/,
    txt: /^text\/plain/,
    js: /^(text|application)\/javascript/,
    css: /^text\/css/,
    svg: /^image\/svg\+xml/,
  }
  for (const file of ["index.html", "BevelBay-LICENSE.txt", ...assets.map(name => "assets/" + name)]) {
    const response = await fetch(new URL(file === "index.html" ? "/" : file, url))
    assert.equal(response.status, 200, file)
    assert.match(response.headers.get("content-type"), types[file.split(".").at(-1)])
    assert.deepEqual(Buffer.from(await response.arrayBuffer()), await readFile("web/dist/" + file), file)
  }
  const response = await fetch(new URL("/api/room", url))
  assert.deepEqual(await response.json(), { name: "PokerBay" })
})
