# V0.1.0 迭代日志

## 0.1.0 正式版

- 新增可切换的 OpenAI 兼容与原生 Gemini 预设，支持流式应答、原生函数调用和 JSON 协议降级，Key 使用 Windows 当前用户 DPAPI 保护。
- 全局诊断抽屉提供教学与自主两种模式、当页实测分析、工具审批、暂停、停止、补充线索和多轮追问。所有诊断页面加入离线 Markdown 复制入口。
- 新增 ToolRegistry 与 DataProvider。内置 10 项只读、3 项高负载和 1 项网卡建议工具，命令行新增只读 `ai-tools`。探测结果可回到对应波形或历史会话。内网地址支持双向脱敏，疑似 TUN 首跳提示换物理网卡源 IP。
- Ping 与 MTR 的平均值、抖动、P95 和丢包率在 JSON 导出时统一四舍五入至两位小数。Windows QPC 测试分别验证计数器前进与亚毫秒换算，消除依赖线程调度时长的断言。
- 源码打包剔除校验缓存、TypeScript 增量缓存与临时文件。三个 PowerShell 脚本继续保留 UTF-8 BOM。

## 0.1.0-alpha.2 — 2026-11-28

- 保留 Step 1 探测与报告入口。三个 PowerShell 脚本改用 UTF-8 BOM，报告统计输出四舍五入至三位小数，Size Sweep 未指定起点时使用 32B。
- 单目标新增烟雾抖动图和 MOS 估算。MTR 支持按轮次框选回放、比较两次路由变化并高亮差异。
- 独立多目标监控按秒对齐延迟、抖动和丢包，支持工作区、表格导入、分组提示、操作打点及 A/B 数据。办公和摄像头专查提供预设参数。事件流记录恢复与 ARP 跳变，支持本地 Toast、提示音、PNG 与 MTR 证据。
- 工程宝网卡管家显示物理链路和接口跃点数，并提供方案、辅助 IP、临时地址、备份还原和插线哨兵。网卡变更应用到 Windows 活动配置，需管理员权限、表单确认和成功备份。
- 新增只读 CLI `netcard`、`monitor`，以及 MOS、A/B、拓扑、CSV、告警、ARP、证据、网卡回滚和插线防抖测试。

## 0.1.0-alpha.1 — 2026-11-28

第一阶段从零交付标准 Windows 桌面工程与可调用的基础诊断闭环。

- 新增 Wails v2 + React/TypeScript/Vite 本地静态界面，版本、构建脚本、Windows CI。
- 新增 Windows 原生 ICMPv4/ICMPv6、128 个在途发包、50ms 最小间隔、源地址/TTL/DF/TOS、反查与防禁 Ping 辅助。
- 新增 TCP、HTTP/HTTPS 分段耗时/证书/关键词、UDP 响应探测与 DNS 查询。
- 新增 IPv4 DF Path MTU 二分、Size Sweep、受限 IP Sweep、ARP/MAC/OUI 补全。
- 新增 MTR 每跳统计/P95/抖动、路由变化和疑似环路提示。
- 新增权限/网卡/网关/协商速率/WebView2/Npcap/Nmap 环境体检。
- 新增 SQLite Schema v1 历史、中文问号词典、CSV/JSON/离线 HTML 报告和共享 CLI。
- 新增输入/取消/并发/统计/MTU/报告/数据库/Windows ABI 测试。

此 alpha 不包含 AI、网卡 IP 配置、Nmap 调度、二层嗅探、SNMP、抓包。协议/环境限制见 README 与 VALIDATION；后续版本在现有纯 Go 引擎上扩展。

