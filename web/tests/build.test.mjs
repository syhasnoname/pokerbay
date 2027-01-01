import assert from "node:assert/strict"
import { createHash } from "node:crypto"
import { readFile } from "node:fs/promises"
import { test } from "node:test"

test("ship the pinned BevelBay 1.2.0 theme and MIT notice (ff30b46)", async () => {
  const theme = await readFile("web/src/vendor/teal98.css")
  const license = await readFile("web/dist/BevelBay-LICENSE.txt")
  assert.equal(
    createHash("sha256").update(theme).digest("hex"),
    "3e49f5658a1dd421b04cdb154b81cfdb08df168df45dfdbe6728f0c344db5315",
  )
  assert.equal(
    createHash("sha256").update(license).digest("hex"),
    "b1cc13c63124c15350e23b3c75b725e8720976af1216428329ab96d17875561e",
  )
})

test("Vite emits a responsive page with local, versioned assets", async () => {
  const html = await readFile("web/dist/index.html", "utf8")
  assert.match(html, /name="viewport" content="width=device-width/)
  assert.match(html, /href="\/BevelBay-LICENSE.txt"/)
  const types = new Set()
  for (const [, ref] of html.matchAll(/(?:src|href)="([^"]+)"/g)) {
    if (
      ref === "/#join=public" ||
      ref === "/manifest.webmanifest" ||
      ref === "/#admin" ||
      ref.startsWith("data:") ||
      ref === "/BevelBay-LICENSE.txt"
    )
      continue
    assert.match(ref, /^\/assets\/[\w-]+-[\w-]+\.\w+$/)
    const asset = await readFile("web/dist" + ref, "utf8")
    assert.ok(asset.length > 0, ref)
    const type = ref.split(".").at(-1)
    types.add(type)
    if (type === "css") {
      assert.match(asset, /--rui-desk:/)
      assert.doesNotMatch(asset, /@import|url\(\s*["']?(?:https?:)?\/\//i)
    }
  }
  for (const type of ["js", "css", "svg"]) assert.ok(types.has(type), type)
})
