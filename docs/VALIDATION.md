# NetPulse 交付验证

## 0.1.0-alpha.2

在 Windows x64 使用 Go 1.22.12、Wails 2.10.2、Node 22.23.5、PowerShell 5.1 与 7.6 验证。三个发布脚本均以 `EF BB BF` 开头。

- `scripts/check.ps1` 包含 TypeScript、Vite、`go vet ./...` 和 `go test -race ./...`。Step 1 原测试保留。新测试覆盖 MOS、统计 JSON 舍入、CSV 畸形输入、同秒归因、打点 A/B、事件聚合、ARP 跳变、独立监控取消、PNG 和隐私、DB 兼容、MTR 帧、网卡备份/失败回滚及插线防抖。
- `scripts/build.ps1` 使用纯 Go 编译 Windows 桌面程序与 CLI。Windows 只读 CLI 列出网卡和路由。回环短时监控在每轮 4 个突发探测中全部收到响应。
- 真实 WebView2 联调通过烟雾图/MOS、MTR 框选、三个监控目标在两个普通探测名额占满时继续采样、工作区保存、打点对比、只读网卡/路由与哨兵开关。界面与控制台无错误。联调调试信道只在独立测试构建启用。
- 网卡写入、Metric、IP 方案和还原均由模拟执行器测试。真实网卡配置在验收期间保持原状。插线哨兵实机验证开关，物理拔插、驱动协商和 DHCP 重新获址留待现场验证。
- Toast 开始菜单快捷方式的应用标识通过临时文件写入与读回。Windows 通知中心横幅受开始菜单注册和通知设置影响，当前验证未向系统通知中心实际发出测试通知。
- 压缩包包含可重建的源码、锁文件、离线前端产物与构建素材。临时诊断数据、真实网卡清单、截图、开发依赖和程序文件留在构建工作区。

## 0.1.0-alpha.1

执行日期：2026-11-28（Asia/Shanghai）。交付为源码包，未包含工具链、node_modules、测试数据库或已编译程序。

## 环境与结果

Windows x64；Go 1.22.12；Wails CLI 2.10.2；Node 22.23.5；GCC/MinGW 16.2.0 仅供 race 检查。SQLite 使用 modernc 纯 Go 驱动，桌面及 CLI 成品使用 CGO_ENABLED=0 构建。

| 检查 | 结果 |
| --- | --- |
| 前端 TypeScript 检查 + Vite 生产构建 | 通过；本地资源，无 CDN |
| `go vet ./...` | 通过 |
| `go test -race ./...` | 全部通过，包含 CLI 与 8 个 internal 包 |
| `scripts/build.ps1 -SkipFrontend` | 通过；Wails 生成绑定、Windows 桌面与 CLI 编译成功 |
| `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...` | 通过；验证非 Windows stub 及纯 Go 包可编译，未声称在 Linux 实机运行桌面 |
| 最终 CLI 原生回环 Ping | 5/5 成功，0% 丢包，RTT 0.27–0.33ms；数值为当次环境样本，不是性能承诺 |

## 自动化覆盖

- IP/URL/源地址、端口、次数、50–60000ms 间隔、超时、载荷、TTL/TOS、DNS 名称与记录类型非法输入。
- CIDR `/8` 在展开前拒绝、最大 4096 地址、IPv4 范围、IPv6 单地址、小网段、去重及组播/未指定地址保护。
- 独立定时发包、100 个未响应探测可同时在途、128 上限、HTTP 请求重叠、任务取消后回收；Windows 原生句柄释放。
- Windows QPC 忙循环可分辨亚毫秒；成功样本的最小/最大/均值、Jitter、P95 nearest-rank、丢包率、取消不计入丢包和 P95 有界窗口。
- Windows IPv4 原生回环、IPv6 packed ABI 合成回包解析、source/scope/DF 结构；IPv6 地址 scope 偏移22、Status28、RTT32 按微软 SDK 核对。
- 本地 TCP 拒绝连接保留 Winsock 错误码、TCP 辅助成功不掩盖原始 ICMP 丢包。
- HTTP 状态/关键词/大小上限/重定向策略、每包 DNS 与总耗时预算、证书到期辅助计算；UDP 回显、指定 DNS 服务器实际应答。
- MTU 二分模拟覆盖576/1280/1492/1500、超时无法判定、取消；Size Sweep 范围/数量/步长溢出边界。
- MTR 回环、统计、路由变化与疑似重复跳点。
- OUI 查询与本地管理 MAC、中文解释覆盖、CSV BOM/公式转义、HTML 转义/离线图表、路由变化与 TCP 辅助字段导出。
- SQLite 持久化、并发更新、字面路径含特殊字符、损坏 JSON/数据库和较新版本保护；任务快照复制、同时运行上限、关闭与停止。
- CLI 参数解析至会话最终 JSON：HTTP、UDP、DNS、ICMP、MTU、Size、IP Sweep、MTR，以及独立 TCP 测试与 HTML 导出。

## 桌面联调

使用真实 Wails 绑定、原生 WebView2 与临时本地服务完成以下操作，无页面或控制台错误：

- 普通用户权限的回环 ICMP 3 次、MTR 3 轮；MTU 到达设定上限1500；32/64字节 Size Sweep；批量在线结果。
- TCP、HTTP、UDP、DNS 分别由本机临时服务实际回复；HTTP200与关键词匹配、DNS回答正确显示。
- 持续任务中途停止、历史列表与回看、中文界面和真实曲线布局。

为自动化检查，仅在独立 QA 依赖副本中增加了本地浏览器调试参数；交付依赖缓存、go.mod、发布程序不包含调试端口。QA 历史及包含本机网卡信息的截图均未打入源码包。报告导出数据格式通过单测与 CLI 实际文件验证；原生保存对话框不自动确认覆盖用户文件。

## 明确未覆盖的实机条件

- 当前机器自带 Windows `ping -6 ::1` 也返回 General failure，故未验证 IPv6 成功响应；IPv6 API、地址/结构解析和错误降级已实现，应在具备可用 IPv6 的 Windows 现场补验。
- 未在物理交换机、多跳真实公网、9000 MTU 巨帧链路、丢包故障网络或不同 Windows 驱动组合上做现场验收。MTU 与路由变化算法由模拟和回环覆盖。
- TOS 入参可能被 Windows 忽略；未承诺线上 DSCP 生效。0.01ms 是测量表示精度，不能等同线路级准确度。
- WebView2 需系统预装；Npcap/Nmap 可缺省。本版不调用 Nmap、不修改网卡配置、不包含 AI。

完整运行限制、统计口径及构建版本兼容说明见根目录 README。

