import assert from "node:assert/strict"
import { spawn } from "node:child_process"
import { once } from "node:events"
import { copyFile, mkdtemp, rm } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { createInterface } from "node:readline"

// Start only the shipped file, without a source tree, asset directory or Node on PATH.
export async function startServer(t, invited = false, args = []) {
  const dir = await mkdtemp(join(tmpdir(), "pokerbay-"))
  const name = process.platform === "win32" ? "pokerbay.exe" : "pokerbay"
  const binary = join(dir, name)
  await copyFile(join("bin", name), binary)
  const child = spawn(binary, ["--host", "127.0.0.1", "--port", "0", ...args], {
    cwd: dir,
    env: { ...process.env, PATH: "" },
    stdio: ["ignore", "pipe", "inherit"],
  })
  t.after(async () => {
    if (child.kill()) await once(child, "exit")
    await rm(dir, { recursive: true, force: true })
  })
  const lines = createInterface({ input: child.stdout })
  const invitation = new Promise((resolve) => {
    lines.on("line", (line) => {
      if (
        line.split(" ").at(-1).startsWith("http") &&
        line.includes(invited === "admin" ? "/#admin=" : "/#join=")
      )
        resolve(new URL(line.split(" ").at(-1)))
    })
    child.once("exit", () => resolve(null))
  })
  const [line] = await once(lines, "line", { signal: AbortSignal.timeout(5000) })
  assert.match(line, /http:\/\/127\.0\.0\.1:\d+\/$/)
  if (invited) return invitation
  return new URL(line.split(" ").at(-1))
}
