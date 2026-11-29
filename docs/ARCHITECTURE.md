# 架构与维护约定

`main.go` 仅负责 Windows Wails/WebView2 壳；`app.go` 提供稳定的桌面绑定、文件对话框和本地持久化路径。CLI 与桌面共用 `session.Manager`、`ping`、`mtr`、`probeops`。非 Windows 原生 ICMP 提供明确不可用的 stub，TCP/HTTP/UDP/DNS、统计、报告及模拟测试可运行。

任务创建时在同一锁内检查关闭状态和并发上限并增加 WaitGroup。每个任务持有自己的 context、cancel 和 done。所有后台工作退出后才关闭 done；Close 先拒绝新任务、取消全部任务，再等待结束。回调在任务所有者线程聚合，并在 Manager 锁内写快照；前端只能读取复制后的快照。原生 ICMP 每包独立创建并关闭句柄，同步调用与其载荷缓冲区同寿命，不在 context 取消后提前释放内核仍使用的内存。

Ping 调度器按独立 ticker 触发而不等前包结果，最多 128 个在途。达到上限时不会无界排队；实际完成样本才进入统计。TCP/HTTP/UDP/DNS 使用 context 与 socket 截止时间。MTR 顺序逐跳、逐轮完成，在每跳后发布快照；轮次间隔表示最小轮距，不代表每跳固定频率。

`probeclock` 在 Windows 使用 QueryPerformanceCounter / Frequency，而不是依赖 Go 1.22 的粗粒度中断时钟。QPC 仅用于耗时，墙上时间戳、证书到期和 socket 截止时间仍使用 time.Time。频率经 sync.Once 缓存，异常情况下退回 Go 时钟。50ms / 5s 的常规配置最多约 100 个在途包；128 上限留有余量。辅助 TCP/反查耗时更长或系统过载时，调度合并超额 tick，不补发瞬时突发。

SQLite 位于用户数据目录，单连接、WAL、busy timeout 和参数化写入。`user_version=1`，`sessions` 表保存元数据与受 10MiB 限制的 JSON 快照。不覆盖损坏/较新版本数据库。最终快照入库失败时保留内存结果并展示警告。CLI `-no-history` 可不接触持久化。

Step 2 在同一事务中增加 `documents` 表，以 kind/name 为键保存工作区、方案和备份。原会话表和版本号不变，alpha.1 记录可立即读取。监控另有独立生命周期、每秒采样批次和有界通知队列。MTR 把最后 360 次完整轮次作为附加字段保存，旧会话仍可显示末次路径。

网卡操作经串行 `netcard.Service` 核对管理员权限、接口索引和 GUID。只读 PowerShell 返回结构化 JSON；写操作把已校验的参数作为 JSON 标准输入传给固定脚本，并再次核对接口 GUID。备份先于写入，失败后按此次操作的范围回滚，随后可人工选择备份还原。实现只改 ActiveStore，IPv6 地址、DNS 和其他路由保持独立。

前端每 750ms 读取活动会话，无网络后端或测量前显示空态。样本最多最近 10000 条，绘图按前端有限窗口显示。历史列表仅查元数据，打开时才读取快照。API 变更应同步 Go JSON tag、前端 types 和 CLI 参数，并运行 `scripts/check.ps1`。

报告不加载外部资源，HTML 使用模板转义、内联样式和 SVG；CSV 使用 UTF-8 BOM，并处理公式注入字符。`data/` 是可审阅的离线知识源；内嵌副本与原始数据同步测试。不得将实际用户的网卡配置、内部地址清单或诊断历史提交到源码包。


## AI 接入

`internal/ai` 的 ToolRegistry 包含 JSON Schema、风险等级、页面路由及执行器。DataProvider 从桌面适配层读取网卡环境、路由、历史、事件和打点。扩展工具须注册可校验的参数和执行器，并补充权限与限流测试。网卡方案卡不会进入执行器。会话管理器承载新的 AI 测量，复用取消、并发限额、持久化和历史回看。

每轮最多一个请求或工具在执行。审批绑定轮次和卡片，停止、暂停和转向会取消在途请求。两种协议共用后端授权逻辑，Gemini 的模型签名与原生工具应答成对回传。传输、模型步数、单次测量、观测取样、历史上下文均有上限。系统数据只从选定的数据源取值。客户端仅接收预设元数据和密钥是否已保存的标志。工具结果与诊断包从测量数据单独组装。

协议参考见 [OpenAI Chat Completions 流事件](https://developers.openai.com/api/reference/resources/chat/subresources/completions/streaming-events/) 与 [Gemini 函数调用](https://ai.google.dev/gemini-api/docs/function-calling)。
