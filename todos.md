# Todos

<!-- next-id: 22 -->

## Inbox

## M1 局域网对战

1. [x] 创建 Go 单房间入口和 Vite 资源构建，验证一个程序提供桌面与手机页面 #package ~medium [[plans/03-architecture/overview]]
2. [x] 实现标准牌组、最佳五张比较及平局测试 #engine ~medium [[plans/03-architecture/overview]]
3. [x] 实现盲注、合法动作、四轮下注和双人庄位顺序，覆盖短码全下 #engine ~large [[plans/03-architecture/overview]]
4. [x] 实现未跟注退回、主池和边池分配，验证 A13 余筹样例 #engine ~medium [[plans/03-architecture/overview]]
5. [ ] 实现房间串行队列、就座、全员准备和逐手推进 #room ~large [[plans/03-architecture/overview]]
6. [ ] 接入本地 SQLite，快照、操作回执、账目和定时任务同事务提交，验证重复操作只生效一次 #store ~large [[plans/03-architecture/overview]]
7. [ ] 实现匿名入房、场次邀请、重连凭据及 WebSocket 个人视图，验证他人底牌不出服务器 #access ~large [[plans/03-architecture/overview]]
8. [ ] 按 docs/INTERACTION.md 将 Teal98 牌桌与昵称头像入口迁入 TypeScript，接入真实行动与回执 #client ~large [[plans/03-architecture/overview]]
9. [ ] 验证两台浏览器扫码或链接加入，完成下注、摊牌、结算与下一手，核对余额和断线重发 #e2e ~medium [[plans/03-architecture/overview]]

## M2 房间管理与可靠恢复

10. [ ] 完成 TOML 和命令行覆盖、数据目录独占、临时与持久化生命周期 #package ~medium [[plans/03-architecture/overview]]
11. [ ] 完成管理入口、房主权限、访问策略、邀请失效与审批界面 #access ~large [[plans/03-architecture/overview]]
12. [ ] 实现候补、补充、暂离、预操作、超时及时间银行 #room ~large [[plans/03-architecture/overview]]
13. [ ] 实现进程托管、原库重启缓冲、最后一手标记和五类存储故障提示 #store ~large [[plans/03-architecture/overview]]
14. [ ] 实现加密备份、独立轮换、恢复密钥分级导出及管理界面 #store ~large [[plans/03-architecture/overview]]
15. [ ] 实现旧备份隔离还原、中断场次封存、退款及旧授权失效 #store ~large [[plans/03-architecture/overview]]

## M3 界面与记录

16. [ ] 完成多窗口、双语、音效、聊天、触控和 PWA 静态资源缓存 #client ~large [[plans/03-architecture/overview]]
17. [ ] 完成普通观众与公共大屏的独立授权、配对期限、延迟和散场播放 #view ~large [[plans/03-architecture/overview]]
18. [ ] 实现逐手可见性、个人战绩、在线回放和单文件离线下载 #view ~large [[plans/03-architecture/overview]]
19. [ ] 接入在线与离线发牌核对，复测缺失证据、隐私和回放时点 #view ~large [[plans/03-architecture/overview]]

## M4 发行验收

20. [ ] 构建六平台单文件和双架构镜像，在真实数据卷验证安装、升级与回退 #package ~large [[plans/03-architecture/overview]]
21. [ ] 运行故障注入、72 小时稳定性和七项指标测试，逐项归档 A01 至 A31 的结果 #e2e ~large [[plans/03-architecture/overview]]
