# V0.1.0 迭代日志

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

