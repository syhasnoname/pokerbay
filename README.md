# Pokerbay

一个 Go 程序提供一个房间的中文入口。桌面、平板和手机共用同一地址。页面从 `GET /api/room` 读取默认房间名 `PokerBay`，可以重新检查连接。当前还不能入座或对局。[离线练习桌](docs/pokerbay.html)仅供设计参考，服务不会发布它。

## 构建与运行

在仓库根目录使用 Go 1.25 或更新版本、Node.js 22.12 或更新版本和 npm。首次安装构建依赖需要访问 npm 仓库或使用已有缓存。

```sh
npm ci
npm run build
./bin/pokerbay
```

Windows 的产物为 `bin/pokerbay.exe`。程序默认监听所有网络接口的 8080 端口。本机打开 [房间入口](http://localhost:8080/)。同一局域网内的手机使用运行程序的电脑地址，例如电脑 IP 为 `192.168.1.20` 时打开 `http://192.168.1.20:8080/`。设备之间需要能访问该端口。只想在本机使用时可运行 `./bin/pokerbay --host 127.0.0.1 --port 9000`。按 Ctrl+C 停止。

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
