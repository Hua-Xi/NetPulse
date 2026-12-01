# NetPulse 更新日志

## V1.0.3

卡片式排障树、现场服务、摄像头确认重启及 AI 逐行确认交换机配置。[功能与设备支持范围](docs/UPDATE_V1.0.3.md)

## V1.0.2

基于 V1.0.1 加入自动分支剧本、24 台设备长 Ping、扫描勾选送入摄像头施工列表、取消人工挂载、底图与拓扑联动，以及 AI 网卡出口选择。

[1.0.2 使用说明](docs/UPDATE_V1.0.2.md)

## V1.0.1

现场网络拓扑合并同网关、同网段的未确认设备，隐藏空历史接入口，区分 MTR 上行和局域网下联。拖动节点文字可以平移画布。[更新说明](docs/UPDATE_V1.0.1.md)

## V1.0.0

首页一句话交给 AI，首次只需填写平台 Key。三个症状页增加结论和脱敏求助，统一快捷搜索、主题与表单布局。[更新说明](docs/UPDATE_V1.0.0.md)

## V0.8.0

新增打印机与共享急救、办公网四项排障、免驱动 DHCP 检查和现场资产变化时间轴。首页按六种现场症状整理入口。[正式版更新说明](docs/UPDATE_V0.8.0.md)

## V0.8.0-alpha.1

新增 MAC 物理口溯源、四点同轴丢包取证和交互式 HTML 导出、交换机配置与互联检查、90 条离线日志翻译、HTTP(S) 上下行测速、多 DNS/DoH 对照、TLS 证书检查、会话环图及中文语音播报。六个主导航、四组六项工具箱保持原布局。[使用与验证说明](docs/UPDATE_V0.8.0-alpha.1.md)

## V0.7.0

新增四表 Excel 工程交付包、点位标签与二维码打印、进离场对比、操作流水和故障现场快照。交换机支持配置逐行对比与 24/48 口灯阵，监控页可核算带宽、硬盘和供电，并对照同一时段的三段实测。新增 Wi-Fi 信道与漫游记录、Windows 入站防火墙速查。[使用说明](docs/UPDATE_V0.7.0.md)

## V0.7.0-alpha.1

新增单机登录保护、摄像头编码与换机预览、四个镜头快捷键、NVR 通道与硬盘体检、手机抓拍预览，以及夜间掉线分析和交换机 PoE 体检。端口断电需在交换机终端确认。[更新说明](docs/UPDATE_V0.7.0-alpha.1.md)

## V0.6.0

新增六类离线修复建议、30 秒网卡还原、AI 逐项审批、光功率计算与 SOR 曲线。接口预设加入 DeepSeek、智谱、硅基流动与 Lacanien。[更新说明](docs/UPDATE_V0.6.0.md)

## V0.5.0

新增摄像头配置预览、逐台回执、实时与抓图墙，以及六品牌交换机识别和离线手册。见 [使用说明](docs/UPDATE_V0.5.0.md)。

## V0.4.1

修复控件比例、首页 SSID 与主机名打码、IPAM 格子编号和拓扑翻页布局。扫描支持一键填入当前网段，IPAM 自动加载当前 /24。见 [补丁说明](docs/UPDATE_V0.4.1.md)。

## V0.4.0

新增局域网手机遥控、端口闪灯、远端自检与项目排障剧本。扫描默认仅看在线，设备型号复用二层发现记录；拓扑按 IP 合并，插线建议可在画布定位。详见 [使用说明](docs/UPDATE_V0.4.0.md)。


按版本从新到旧排列。每个版本的发布页都附有对应的原始源码 ZIP 和 SHA-256 校验值，预览版分别标为 Alpha 或 Beta。

## [v0.4.0-alpha.1](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.4.0-alpha.1) · 小白抓包与交换机终端

- 按网卡和协议采集有界报文，识别连接重置、序号回退、DNS 错误、ARP 地址变化和 ICMP 不可达，导出原始 PCAPNG 或群聊简报。
- 新增 SSH、Telnet 与 Windows COM 终端，四种交换机系统提供巡检和铜口测距模板。SSH 首次连接核对指纹，手动命令按风险确认，运行配置可用当前 Windows 用户加密留档。
- 工具箱调整为四组各五项，修整现场服务与黑匣子表单，放宽并发测试期间的系统句柄波动余量。[使用与更新说明](docs/UPDATE_V0.4.0.md)
- 修复双端测速在 TCP 自动选定的端口已被 UDP 占用时偶发提前断开。

- 黑匣子启动时复制并规范化目标列表，避免调用方重复使用同一配置时与后台巡检并发读写。

## [v0.3.0](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.3.0) · 修复 Win64 Ping 崩溃，加入 CAD 底图与故障黑匣子

- 修正 Windows 原生 IPv4/IPv6 Ping 请求结构的指针对齐，解决 64 位环境下的页边界访问冲突。
- 现场底图支持离线 DXF 和 DWG，可切换图层、绑定设备并导出巡检 PNG。新增按需启停的 Syslog 接收、只读 TFTP 和 HTTP 文件共享。
- 故障黑匣子可在托盘记录 1–8 个目标，导出 24 小时或 7 天故障摘要。正式版提供 GPL-3.0 许可全文。

## [v0.3.0-beta.1](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.3.0-beta.1) · 双端测速与摄像头抽检

- 两台 NetPulse 可配对测量 TCP 吞吐和分方向的 UDP 丢包、抖动与乱序。本机连接可按进程汇总，Npcap 可用时增加网口可见流量排名。
- RTSP 体检可对照实收码率、估算帧率、RTP 序号缺口和关键帧间隔，并从 14 条离线规则中匹配现场排查建议。

## [v0.3.0-alpha.2](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.3.0-alpha.2) · 二层雷达与交换机体检

- 在选定网卡观察广播、重复帧、视频流量、生成树变化与 DHCP Offer，按来源汇总异常。
- 只读 SNMPv2c 体检列出端口利用率、错包、降速、可用的光功率和 CPU 数据。声光寻线通过实时探测记录断线、恢复及现场端口备注。

## [v0.3.0-alpha.1](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.3.0-alpha.1) · 多现场隔离与地址矩阵

- 项目隔离历史、资产、拓扑和基线，支持导入导出 .netpulse.json 交接包。凭据统一归入加密库。
- /24 地址矩阵展示占用、冲突、预留和可用地址。分层诊断比较网关、DNS、TCP/TLS 与 HTTP 首字节，网卡管家支持恢复办公网快照。

## [v0.2.1](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.2.1) · 便携部署与远程改网保护

- 通过 portable.txt 启用便携数据目录。远程改网卡可开启 15 秒自动回滚，未确认网络正常会恢复之前的配置。
- 首页新增五步体检与 Wi-Fi 信号诊断，提供国内 DNS 快捷目标、地址语义和厂商提示。现场结果可打码、复制群聊简报或打印 A4 验收单。

## [v0.2.1-alpha.1](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.2.1-alpha.1) · 统一工作台与现场交互

- 重组为六个主入口、四类工具，支持机房暗色、户外浅色与 Ctrl+K 搜索。全屏 AI 指挥台和抽屉共享同一段对话。
- 延迟曲线可逐点查看平均值与 P95，多目标监控支持精简挂机视图，现场照片支持拖动标点并导出带状态的 PNG。

## [v0.2.0](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.2.0) · 多轮出席矩阵与现场拓扑

- 多轮发现累计设备命中次数，可从 2–8 次记录对比谁新增、消失或换了地址。桌面版双击启动会唤回已有窗口。
- 拓扑可结合邻居信息和本地照片标点，健康基线可对比路由、核心目标和资产端口。工具箱加入端口查进程、Hosts、CIDR、MAC 转换与网络唤醒。

## [v0.2.0-alpha.2](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.2.0-alpha.2) · 工程宝发现与资产巡检

- 可按网卡发现 ONVIF、海康、大华、mDNS 和 SSDP 设备。已安装 Nmap 的电脑可选择原生引擎，并沿用同一报告格式。
- 设备可归入资产台账，记录分组、备注与信任状态。历史对比与定时巡检可提示设备、地址和端口的变化。

## [v0.2.0-alpha.1](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.2.0-alpha.1) · 实时扫描与资产核验

- 内置 Go 引擎支持多网段、多端口实时核验，提供目标和端口排除、限流、进度与停止。保留单服务核验、离线 Nmap XML 导入和多格式导出。
- Ping 和监控曲线可全屏查看，烟雾图增加分位带与防毛刺显示。AI 抽屉支持离线 Markdown、自定义话风及脱敏后的服务端错误说明。

## [v0.1.0](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.1.0) · 带审批的 AI 排障助手

- 可配置 OpenAI 兼容或 Gemini 服务，在教学与自主排障模式间切换。高负载工具逐次审批，密钥使用 Windows 当前用户凭据保护。
- 断网时仍可复制 Markdown 诊断包。Ping 与 MTR 的统计输出统一保留两位小数，改进 Windows 高精度计时测试。

## [v0.1.0-alpha.2](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.1.0-alpha.2) · 多目标盯盘与网卡管家

- Ping 增加烟雾图和 MOS 体验评分。MTR 支持回看历史时段，多目标工作区可以对齐多条曲线、打标记并比较操作前后变化。
- 网卡管家可查看协商速率和接口跃点数、管理辅助 IP 与备份，插线哨兵在有线接口接通时启动体检。

## [v0.1.0-alpha.1](https://github.com/Hua-Xi/NetPulse/releases/tag/v0.1.0-alpha.1) · 首版桌面与命令行工具

- 在 Windows 上测量 IPv4/IPv6 Ping、TCP、HTTP/HTTPS、UDP 和 DNS，按跳查看 MTR 延迟与丢包。
- 现场可检查网卡、网关及权限，测路径 MTU、比较不同包长，并导出 CSV、JSON 和离线 HTML 报告。

