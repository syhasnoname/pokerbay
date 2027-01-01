# Pokerbay

一个程序就是一张六人德州扑克牌桌。M1 支持局域网内的手机和电脑浏览器对战，使用虚拟筹码。[离线练习桌](docs/pokerbay.html)仍可独立打开，联机牌局由 Go 服务端裁决。

## 构建与运行

在仓库根目录使用 Go 1.25 或更新版本、Node.js 22.12 或更新版本和 npm。首次安装构建依赖需要访问 npm 和 Go 模块仓库或使用已有缓存。

```sh
npm ci
npm run build
./bin/pokerbay
```

## 玩第一手

1. 运行 `./bin/pokerbay`。Windows 构建的产物为 `bin/pokerbay.exe`。默认监听所有网络接口的 8080 端口。按 Ctrl+C 停止。
2. 将控制台打印的**局域网邀请链接**发给同一网络里的玩家，保留完整的 `/#join=…`。如果电脑有多个地址，选择手机能访问的那个。各设备须能访问该端口。裸地址只显示连接检查，localhost 只能在房主电脑使用。
3. 每人填写昵称，选一个像素头像和座位，或使用快速入座。每人带入 1,000，盲注 5 / 10。首手至少两人入座，所有人准备后倒计时 5 秒。首手后自动换庄，途中加入的人从下一手开始。
4. 轮到自己时选择弃牌、过牌、跟注或加注。快捷金额只调整输入，点击最终行动按钮才会提交。跟注显示本次补入额，加注显示目标总额。30 秒超时自动过牌或弃牌。
5. 断线后使用同一浏览器、同一地址和邀请重连。请保留网站存储。两人同机测试应使用独立浏览器配置或普通窗口与无痕窗口。两个普通标签页会使用同一座位。

M1 面向可信局域网，HTTP 和 WebSocket 没有传输加密。只给参局者分享邀请，避免将服务端口直接暴露到公网。本机试玩可用 `./bin/pokerbay --host 127.0.0.1 --port 9000`。

SQLite 数据默认位于程序旁的 `data/room.db`，含本场邀请和未公开牌面。可用 `--data-dir 目录` 指定独立的可写目录。同一目录只运行一个实例。重启会读取已提交牌局，行动时间按实际时钟流逝。需要新房间时使用新目录。房主后台、临时房间清理、离座、补充筹码、时间银行和停机恢复缓冲留在后续里程碑。

部署时只复制可执行文件。HTML、脚本、样式、图片和 BevelBay 许可都嵌在程序内，运行时无需源码目录、Node.js 或外网。可以用空目录复测。

```sh
dir=$(mktemp -d)
cp bin/pokerbay "$dir/"
(cd "$dir" && ./pokerbay --port 9000)
```

## 开发与验证

`npm run build` 先执行 `npm run build:web`，检查 TypeScript、运行 Vite 并验证构建产物，再编译 Go 程序。`web/dist/` 不入库。新工作树在直接运行 Go 命令前先执行 `npm ci && npm run build:web`。改动前端后需要重新构建，Go 会在编译时嵌入磁盘上已有的产物。

```sh
npm run typecheck
npm run lint
npm test
go vet ./...
go test -race ./...
```

`npm test` 重新构建并执行 `go test ./...` 和单文件测试。测试将程序复制到临时目录，清空子进程的 `PATH`，从系统分配的端口请求入口、接口和全部资源，逐一对照 Vite 产物。竞态检查需要支持该模式的 Go 平台和 C 工具链。

### 浏览器验证

在构建后运行。使用已有的 Chromium 时可通过环境变量 `CHROME` 指定程序路径，跳过浏览器下载。Linux 需具备 Chromium 的系统运行库。

```sh
npx playwright-core install chromium --only-shell
npm run test:browser
```

浏览器测试从新复制的单文件程序加载页面，拦截并拒绝所有外部请求。检查桌面、平板和手机横竖屏的可见范围、触控尺寸、断线提示及重试，将截图保存到 `test-results/`。手机和平板使用 Chromium 触屏模拟。


双人对战测试使用两个独立浏览器上下文，从邀请链接开始，丢弃一次跟注回执，核对重发编号、余额和对手底牌的可见性，再验证横竖屏切换、摊牌分配、下一手换庄和刷新回座。测试截图为本机模拟结果。

## Noodle 调度

在 Linux 或 WSL 项目根目录运行。需要 Python 3、Go 和 patch。项目本地的 Noodle v0.1.5 使用命令行和本地控制 API，构建不含上游 Web 面板，不改变全局安装。构建时会运行监督审批和待办回写的模拟测试。

```sh
tools/build-noodle
python3 adapters/test_backlog.py
bin/noodle skills list
adapters/backlog-sync
POKERBAY_MILESTONE=M1 adapters/backlog-sync
tools/noodle-m1
```

最后一条命令启动监督循环，Ctrl+C 结束。它直接读写本工作树的 `todos.md`，只向调度器提供依赖已满足的 M1 任务。M1 全部完成时应待机。无筛选的同步会列出所有里程碑和已完成项。检查 `bin/noodle status` 时同时确认进程仍在运行，状态文件可能是上次退出时的快照。详见[维护笔记](brain/codebase/noodle-backlog.md)。
