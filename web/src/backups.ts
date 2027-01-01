interface FileInfo {
  ID: string
  Kind: string
  Room: string
  Version: number
  At: string
  Valid: boolean
}
interface Result {
  Files: FileInfo[]
  Warning: string
  Key: string
  Challenge: string
  Confirm: string
  Current: number
  Preview: { Settled: number; Unfinished: number; Version: number }
  File: FileInfo
}
const kinds: Record<string, string> = {
  manual: "手动",
  scheduled: "定时",
  session: "散场",
  upgrade: "升级前",
}
export function download(blob: Blob, name: string) {
  const a = document.createElement("a")
  a.href = URL.createObjectURL(blob)
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 30000)
}
export function backups(
  parent: HTMLElement,
  token: () => string,
  settings: () => { KeyID?: string; HasPassword: boolean; Local: boolean; Warning?: string },
) {
  parent.innerHTML = `<div id="backup-status"></div>
 <div id="vault">
 <fieldset><legend>加密备份</legend>
 <p>同盘备份无法防止整盘损坏。可在配置中更改备份目录和保留策略。</p>
 <button class="rui-btn" id="save-copy">手动备份</button> <button class="rui-btn" id="refresh">刷新列表</button>
 <div id="copies"></div></fieldset>
 <fieldset><legend>从文件恢复</legend>
 <input type="file" id="restore-file" accept=".pbb">
 <input type="password" autocomplete="off" placeholder="换机时输入恢复密钥" id="restore-key">
 <button class="rui-btn" id="preview">预览恢复点</button>
 <div id="confirm-restore"></div>
 </fieldset>
 <fieldset><legend>恢复密钥</legend><p>请另存恢复密钥，和备份文件分开保管。两者同时泄露会暴露未公开底牌与剩余牌序。丢失全部密钥将无法恢复。</p>
 <button class="rui-btn" id="export-key">导出恢复密钥</button> <span id="approval"></span>
 </fieldset></div><p id="backup-result" role="status"></p>`
  const $ = (id: string) => document.getElementById(id)!
  const tell = (message: string) => {
    $("backup-result").textContent = message
  }
  const button = (name: string, fn: () => Promise<void>) => {
    const b = document.createElement("button")
    b.className = "rui-btn"
    b.textContent = name
    bind(b, fn)
    return b
  }
  function bind(b: HTMLElement, fn: () => Promise<void>) {
    b.onclick = async () => {
      b.setAttribute("disabled", "")
      try {
        await fn()
      } catch (e) {
        tell(String(e))
      } finally {
        b.removeAttribute("disabled")
      }
    }
  }
  async function api(Action: string, extra: object = {}): Promise<Result> {
    const res = await fetch("/api/manage", {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: "Bearer " + token() },
      body: JSON.stringify({ Action, ...extra }),
    })
    if (res.headers.get("Content-Type") === "application/octet-stream") {
      download(await res.blob(), (extra as { Value: string }).Value)
      return {} as Result
    }
    const data = await res.json()
    if (data.Error) throw new Error(data.Error)
    return data
  }
  async function preview(extra: object) {
    if (!confirm("预览将暂停当前场次。取消恢复后需要手动继续。")) return
    const result = await api("preview", extra)
    const p = result.Preview
    const dest = $("confirm-restore")
    dest.textContent = `${result.File.Room} · ${new Date(result.File.At).toLocaleString()} · 版本 ${p.Version}，最后结算第 ${p.Settled} 手。${p.Unfinished ? "第 " + p.Unfinished + " 手作废并退款。" : ""} 当前版本 ${result.Current}，恢复点之后的变更会丢失，旧授权失效。`
    dest.append(
      button("确认恢复", async () => {
        if (!confirm("确认覆盖当前数据并封存中断的场次？")) return
        await api("restore", { Token: result.Confirm, Confirm: true })
        sessionStorage.removeItem("pb-admin")
        alert("恢复完成。请从控制台获取新入口或使用管理员密码登录。")
        location.reload()
      }),
    )
    dest.scrollIntoView({ block: "nearest" })
  }
  async function list() {
    const v = settings()
    $("vault").hidden = !v.KeyID
    $("backup-status").textContent = v.KeyID
      ? "密钥标识 " + v.KeyID + "　" + (v.Warning ?? "")
      : "临时房间不保留长期备份"
    if (!v.KeyID) return
    const data = await api("list")
    const files = $("copies")
    files.replaceChildren()
    for (const m of data.Files) {
      const row = document.createElement("p")
      row.textContent = m.Valid
        ? `${new Date(m.At).toLocaleString()} · ${m.Room} · ${kinds[m.Kind]} · v${m.Version} · 校验通过 `
        : m.ID + " · 无法校验"
      if (m.Valid)
        row.append(
          button("下载", async () => {
            await api("download", { Value: m.ID })
          }),
          button("校验", async () => {
            await api("verify", { Value: m.ID })
            tell("校验通过")
          }),
          button("预览恢复", () => preview({ Value: m.ID })),
        )
      files.append(row)
    }
  }
  bind($("refresh"), list)
  bind($("save-copy"), async () => {
    await api("save")
    await list()
    tell("加密备份已保存并校验")
  })
  bind($("preview"), async () => {
    const f = ($("restore-file") as HTMLInputElement).files?.[0]
    if (!f) throw new Error("请选择备份文件")
    const key = $("restore-key") as HTMLInputElement
    const data = await new Promise<string>((resolve, reject) => {
      const r = new FileReader()
      r.onload = () => resolve(String(r.result).split(",")[1]!)
      r.onerror = reject
      r.readAsDataURL(f)
    })
    const secret = key.value
    key.value = ""
    await preview({ Upload: data, Secret: secret })
  })
  const saveKey = (k: string) => {
    download(new Blob([k], { type: "text/plain" }), "pokerbay-recovery-" + settings().KeyID + ".txt")
    $("approval").replaceChildren()
  }
  bind($("export-key"), async () => {
    if (!confirm("同时持有密钥和备份的人能读取隐藏牌面。确认单独保存密钥？")) return
    let Password = ""
    if (!settings().Local && settings().HasPassword && location.protocol === "https:") {
      const question = document.createElement("dialog")
      question.innerHTML =
        '<form method="dialog"><label>再次验证管理员密码 <input type="password" required></label><button value="ok">确认</button><button formnovalidate value="cancel">取消</button></form>'
      document.body.append(question)
      question.showModal()
      await new Promise((resolve) => (question.onclose = resolve))
      question.remove()
      if (question.returnValue !== "ok") return
      Password = question.querySelector("input")!.value
    }
    const result = await api("key", { Confirm: true, Password })
    if (result.Key) {
      saveKey(result.Key)
      return
    }
    $("approval").textContent = "请在服务器控制台输入 confirm " + result.Challenge + "，两分钟内有效。"
    $("approval").append(
      button("领取密钥", async () => {
        saveKey((await api("collect", { Token: result.Challenge, Confirm: true })).Key)
      }),
    )
  })
  return () => list().catch((e) => tell(String(e)))
}
