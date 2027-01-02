# PokerBay v1.0 候选版验收

当前未发布。验收范围见 [PRD 第 9 和 10 节](../PRD.md#quality)。原始验收基线为 `cb39395`，Linux x64 可执行文件的 SHA-256 为 `e7917cb4407d03b62c24bdd0a94f72f39232ae339655352d536d8228f74f2e30`。不同构建的结果独立记录。

## 如何重建和安装

在项目根目录运行，需 Go、Node 22.12+、Python 3 和 Bash。

```sh
npm ci
tools/package-release
python3 tools/check-release.py bin/release
(cd bin/release && sha256sum -c SHA256SUMS)
```

从 `bin/release/` 选择对应平台的单文件。Windows、Linux、macOS 分别提供 amd64 和 arm64。运行 `--mode persistent --data-dir ./data --supervise` 开启持久化与进程重启。只在本机验收时加 `--host 127.0.0.1`。

在支持多架构 OCI 导入的 Docker 上运行以下命令。镜像已启用托管，默认使用持久化房间。管理员一次性链接由容器输出，避免分享容器日志。

```sh
docker load -i bin/release/pokerbay-oci.tar
docker volume create pokerbay-data
docker run --name pokerbay -p 127.0.0.1:8080:8080 -v pokerbay-data:/data pokerbay:local-rc
```

升级前停服，将完整数据目录和外置备份目录复制到独立位置。新版本在打开旧版持久库前验证并创建升级备份。回退时停新版本，用旧程序打开升级前的目录副本。新版本的更改需另存，避免用旧程序覆盖新版数据。已验证的 Docker 测试使用单独的回退卷。

## 复测方法

```sh
npm run lint
npm test
go vet ./...
go test -race ./...
python3 tools/test-lifecycle.py
CHROME=/path/to/chromium node --test web/tests/browser.test.mjs tools/test-restart.mjs

# 在每个目标系统本地运行，替换为对应文件名
node tools/test-native.mjs bin/release/pokerbay-linux-amd64
# 容器主机需要先载入镜像，再提供旧版同架构可执行文件
node tools/test-volume.mjs /path/to/m2/pokerbay
```

在 Linux x64 和 ARM64 NAS 各自的本地卷执行下列命令。脚本需 Node 22+、可读的 /proc 和 df。测试目录只放合成牌局，包含临时房间、备份密钥和账本，不应上传。每次在新子目录记录进度、采样与服务日志。恢复测试只向自己启动的工作进程发送退出信号。完整验收应将故障注入与连续负载分开运行。

```sh
mkdir -p test-results
exe=bin/release/pokerbay-linux-arm64
node tools/acceptance.mjs "$exe" smoke test-results
node tools/acceptance.mjs "$exe" temporary test-results 100
node tools/acceptance.mjs "$exe" persistent test-results 100
node tools/acceptance.mjs "$exe" soak test-results
```

每次进程退出都在新目录中完成双人入座、准备和一次跟注。计时从终止工作进程开始，包含托管重启、原库检查和重连，直到收到第一份快照。核对座位、承诺、底池、轮次和余额。缓冲期单列。第 95 个有序样本须在 5 秒以内。

连续负载使用 10 个独立客户端，第一手独立采集满桌内存，随后接入实时观众和延迟 2 秒的大屏。每 10 秒行动一次，按固定顺序混合弃牌、跟注、过牌和摊牌，每 17 次操作重试原编号。每手核对 20,000 筹码总额，定期读回个人牌谱，每 100 手换场并重新审批，定时备份间隔 60 分钟。服务端耗时从读出操作至事务提交和生成回执，含排队。采样时记录进程树 RSS、数据库大小及备份数。

## 七项指标

本机为 Intel i9-13900K，Linux x64 WSL2，ext4 虚拟块设备，未核验物理介质。下列短测取自同一次约 24 秒的混合负载，覆盖两场、四手、72 条操作、4 次重复提交。硬件和时长均需按目标环境单独验收。

| 指标 | 目标 | x64 本地证据 | ARM64 NAS |
| --- | --- | --- | --- |
| 首次启动 | ≤ 2 s | 短测 107 ms | 待实测 |
| 进程恢复 | P95 ≤ 5 s | 两种模式独立统计，见下文 | 待实测 |
| 单文件 | ≤ 50 MB | 六种格式均检查，最大 12,719,104 字节 | Linux arm64 为 11,665,568 字节 |
| 空闲 RSS | ≤ 50 MB | 短测 22,308 KiB | 待实测 |
| 十人无观众 RSS | ≤ 128 MB | 短测峰值 28,236 KiB | 待实测 |
| 操作耗时 | P95 ≤ 30 ms | 短测 5.495 ms | 待实测 |
| 连续运行 | 72 h | 原基线运行 19 小时 14 分后中断，未通过验收 | 等待环境 |

上一构建 `ebd7c7f5` 已完成[两组恢复测试](recovery-ebd7c7f5.csv)。临时房间 100/100，P95 为 1046.710 ms，最长 1056.759 ms。持久化房间 100/100，P95 为 1043.541 ms，最长 1056.276 ms。随后修复了客户端横屏筹码被截断的问题。构建 `e7917cb4` 两组恢复测试各通过 100/100，临时房间 P95 为 1047.599 ms，最长 1055.661 ms，持久化房间 P95 为 1042.787 ms，最长 1046.644 ms。混合负载中断前完成 621 手，峰值 RSS 139,900 KiB。

### 备份优化后的复测

[内存对照记录](../brain/codebase/backup-memory.md)列出了同一副本下三组独立进程的峰值。开发分支 `7b9ab78` 的 Linux x64 构建 SHA-256 为 `e08534d731e0f0e5b755575732c8f8b5df648e44862d306640aecd3aba0c1aa1`。本机混合短测完成两场四手、72 条操作和 4 次重试。十人无观众峰值为 30,600 KiB，混合峰值为 33,148 KiB，操作 P95 为 7.281 ms。

该构建于 2027-01-02 13:04:44 UTC 在 WSL2 启动了新的 72 小时观察。尚无完整结果。此前各构建的计时和恢复结果独立保留。目标环境仍需单独验证。

连续负载与故障注入使用独立进程树和数据目录，同主机部分时段并行。运行时以各测试目录中的 `progress.json` 与 `samples.jsonl` 为准。任何中断都需重新计时，不能累计短测时长。正式验收前还需检查全部日志、账本和备份文件。

## A01–A31

「覆盖」表示所列自动化检查已跑通。「部分」后列出的场景仍待验证，不能据此认定整项通过。

| 编号 | 结果 | 证据和剩余范围 |
| --- | --- | --- |
| A01 | 部分 | 两平台命令行、邀请和一次性后台通过，待双击启动和手机实扫 |
| A02 | 部分 | TestPriority、TestNewRulesOnlyAfterNewSession、test-lifecycle.py，待全部目录权限组合 |
| A03 | 部分 | Linux 与 Windows x64 两种房间原生测试、Docker amd64 实卷升级和回退通过。其余架构仅检查文件头和 OCI 内容 |
| A04 | 部分 | Chromium 拦截外部资源，待真实局域网、域名、公网及组网 |
| A05 | 部分 | TestAccess、TestAudience 和浏览器配对撤销通过，待所有入口和有效期组合 |
| A06 | 部分 | TestSixReadyFromSameView 和双人、十人开局，待候补与准备并发 |
| A07 | 部分 | 暂离、候补和后续发牌已有覆盖，待四人连续退出组合 |
| A08 | 部分 | TestWaitlist、TestBankAndBoundaries，待双空位与三人排队组合 |
| A09 | 部分 | TestWaitlist 和新场规则，待超上限筹码重新入座专项 |
| A10 | 部分 | TestPreAndTimers，待跟注金额变化组合 |
| A11 | 部分 | TestBankAndBoundaries、TestTimeoutSitOut 及关闭计时，待真机提醒与换座组合 |
| A12 | 部分 | TestRebuy 覆盖审批入账，待全下后自动补充组合 |
| A13 | 覆盖 | TestHeadsUp、TestA13、TestTenSeatsShortStacks、TestCountdownAndFold 和逐手总额 |
| A14 | 部分 | TestTimeoutAndAllIn 与浏览器结算，待逐街展示时长采样 |
| A15 | 覆盖 | TestPrivateHistory 和 single-card reveal，含单张亮牌、离线回退、缺证、错牌、位置冲突与未知版本 |
| A16 | 部分 | 已有托管逻辑，待多管理员先后离线与返回 |
| A17 | 部分 | test-native.mjs、test-restart.mjs、TestRecoveryLastHand，待各发牌及分池时点 |
| A18 | 覆盖 | TestRecoveryLastHand、TestRestoreBetweenHands、浏览器重启结算和跨场授权 |
| A19 | 部分 | 跨场重启重读与断网 HTML 已验证，待手机文件管理器、提前离桌及正常关服确认流程 |
| A20 | 部分 | 十人桌 4 种视口、丢回执、聊天、语言和任务栏，待真机多端同桌 |
| A21 | 部分 | 回环安全上下文缓存清单通过，待可信 HTTPS 安装及局域网普通 HTTP 实机 |
| A22 | 部分 | TestAudience 的 60 秒与 15 秒截止、撤销和散场，待实际慢客户端连续播放 |
| A23 | 进行中 | 两类恢复测试与连续负载独立计时，等待 NAS |
| A24 | 部分 | TestFaultMatrix 验证两种房间的事务中止、账本差异和跟注 50 幂等。四类错误由 SQLite 触发器模拟，另有真实文件离线测试，未拔盘或写满物理卷 |
| A25 | 部分 | TestVault、TestUpgradeGateAndInterruptedImport、容器升级，待长跑轮换验证 |
| A26 | 部分 | TestBuckets 模拟 42 天、TestVault 测试断卷重试，待定时策略运行中修改 |
| A27 | 部分 | TestVault 覆盖换机密钥和损坏，待完整换机还原 |
| A28 | 部分 | TestExportPolicy、浏览器加密备份，待真实远程 TLS 与日志核验 |
| A29 | 部分 | TestRollbackRefundAndRevoke 和 TestRestoreBetweenHands，待切换中断后的全流程重试 |
| A30 | 部分 | TestVault 验证 11 份散场和 4 份升级前备份，待自定义目录同组测试 |
| A31 | 覆盖 | TestPairExpiryAndConcurrentRedemption 和 TestAudience，含截止边界、重启、并发、提前散场及撤销 |
