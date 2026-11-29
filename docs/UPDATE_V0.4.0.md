# V0.4.0 正式版

## 扫描和拓扑

扫描结果默认仅看在线设备。旧的 ARP 缓存只用来补 MAC；网卡最近确认过设备在线，或当前探针收到回复时，才计入在线。点筛选按钮可看开放端口、无响应设备或全部地址。在线设备会补查 NetBIOS 名、反向 DNS；扫描开放的 Web 端口时还会读取页面标题与服务名。当前现场已经通过二层发现认出的型号优先显示，遇到同一 IP 换了 MAC 会跳过旧型号。

现场拓扑以本机为根，同一 IP 合并显示，回环记录自动过滤。默认显示局域网；勾选「展开外网路由路径」可看 MTR，连续无响应的跳点收成一格。点击「下一处插线位置」可定位内网设备。工程宝发现可勾选「同时读取本机 ARP / 网段探活」，只检查选定网卡直连的私网范围，单次优先检查本机所在 /24。

系统体检显示代理地址及 Hosts 规则数。未装 Npcap 或 Nmap 时可从界面打开官网；程序旁的 tools 目录内有自备的 npcap*.exe 时可选中运行。

## 工具箱

| 工具 | 现场用法 |
| --- | --- |
| 手机扫码遥控 | 在电脑上选好网卡和设备，开启后用同网手机扫码。配对码 5 分钟内有效，只能使用一次。手机可以查看或启动延迟、通断、分层诊断和抓包摘要。退出或关闭遥控时会断开配对。 |
| 端口闪灯寻线 | 选同网段设备，观察端口灯长亮、停、短亮、停的节拍。默认 15 秒，每秒最多 10 个 32 字节 ICMP 探针，最长 60 秒。现场流量较大或设备按固定节奏显示活动时，灯效可能不明显。 |
| 远端自检报告 | 导出 NetPulse-10s-Check.ps1，交给对方用 Windows PowerShell 运行。把脚本同目录的 NetPulse-selfcheck.json 导回工具箱，可以看到网卡、无线信号、代理、路由计数及三项 Ping，并复制群聊简报。没有完成的项显示为未测到。 |
| 排障剧本 | 按现场选择办公网、监控或新机柜剧本。可开启现场录制，依次到五步体检、发现、分锅、雷达或 SNMP 页面操作，再回来调整顺序、保存到当前项目。仅记录步骤名，回放时重新选择网卡和设备。也可手动按顺序添加、移除步骤。每步显示结果，可中途停止、复制验收简报。自定义剧本随项目交接包转移。 |

命令行支持 `netpulse-cli playbook list`，执行示例为 `netpulse-cli playbook run -name "新机柜上线快速验收" -interface 7 -target 192.168.1.1`，请换成本机网卡号及现场设备地址。

## V0.4.0-alpha.1 · 报文与交换机现场诊断

## 小白抓包

打开「运维工具箱 → 记录与体检 → 小白抓包」，选择现场网卡和采集时间。可以组合 HTTP/HTTPS、DNS、ARP、DHCP、ICMP 和监控端口筛选，再用一个 IP 或一个端口缩小范围。桌面默认观察 5 秒，CLI 默认 60 秒。界面展示单次采集的报文，支持按异常筛选、翻页、停止并查看已采数据。

| 看到的现象 | 如何解读 |
| --- | --- |
| TCP RST | 查看发送方向，核对对应主机的服务状态或中间防火墙。 |
| TCP 序号回退 | 数据与先前观察到的序号进度重叠，可能重传或乱序。单点观测不能判定具体丢包位置。 |
| DNS NXDOMAIN / SERVFAIL | 前者表示该名称不存在，后者表示服务器未能完成查询。 |
| 同一 IP 的 ARP 映射改变 | 结合主备切换、更换设备或地址冲突核实 MAC。 |
| ICMP 不可达 | 目标或中间设备返回不可达消息，可继续检查目标、路由和端口。 |

常见业务协议按端口标注；DNS 错误和 TCP 标志从报文字段读取。采集范围为所选 Ethernet 接口可见的收发数据，依赖 Windows Npcap 与本机捕获权限。单次达到 5000 包、60 秒或 32 MiB 原始数据即停止。每个报文最多保存 65535 字节，导出保留捕获时间、捕获长度与线上原长。

群聊简报遵循全局外发打码。PCAPNG 是原始证据，包含真实地址与捕获内容，桌面保存前会再次提醒。AI 工具 `run_packet_capture` 固定采集 5 秒，只返回包数、异常类型和计数。

```powershell
.\build\bin\netpulse-cli.exe env
.\build\bin\netpulse-cli.exe capture -interface 7 -seconds 5 -filter dns -out dns.pcapng
```

## 交换机终端

进入「运维工具箱 → 排障与现场辅助 → 交换机终端」。SSH 输入管理地址、端口与用户名，首次连接时用 Console 或管理员提供的值核对 SHA-256 主机指纹。保存密码需勾选，成功登录后由当前 Windows 用户的 DPAPI 加密。后续连接可留空密码。已保存的主机指纹发生变化时会拒绝登录。

Telnet 适用于可信管理网，账号和密码在链路上明文传输。COM 模式列出当前 Windows 串口，使用 9600 或 115200、8N1。Telnet 与 Console 登录提示可在单行输入栏逐项应答，密码请选择「隐藏输入」。离开终端页面会断开会话。

| 厂商系统 | 铜口测距 | 结果读取 |
| --- | --- | --- |
| 华为 VRP | 进入指定接口后执行 `virtual-cable-test` | 从设备回显匹配线对长度与状态 |
| H3C Comware | 进入指定接口后执行 `virtual-cable-test` | 支持分行线对与整线结果 |
| 锐捷 RGOS | 进入指定接口后执行 `line-detect` | 解析线对结果，支持查询已有检测结果 |
| Cisco IOS | 对指定接口启动 TDR | 轮询 `show cable-diagnostics tdr interface` 获取结果 |

启动测距可能短时中断业务。确认接口名称后才执行，最多等待 30 秒。型号、固件、接口介质与账号角色影响命令支持情况；保留设备回显，未报告的距离保持为空。四套模板另含接口摘要、光模块、MAC、ARP 和系统日志。手工输入的非模板命令均须二次确认，粘贴多行命令会被拒绝。

可先备份运行配置，保存为仅当前 Windows 用户可解密的 `.dpapi` 文件。配置备份、终端会话、抓包原文和 SSH 凭据均不纳入工程交接包。

```powershell
.\build\bin\netpulse-cli.exe switch ports
.\build\bin\netpulse-cli.exe switch run -target 192.0.2.10:22 -user operator -vendor cisco -task interfaces
.\build\bin\netpulse-cli.exe switch run -parse tdr-output.txt
```

CLI 在线巡检使用桌面端已配对的 SSH 主机与当前项目凭据。CLI 可查询已有测距结果或离线解析回显。启动测距需要在桌面确认。

厂商命令参考可查阅[华为](https://info.support.huawei.com/network/ptmngsys/Web/tsrev_ce/en/content/ce/06_edesk_dc_copper_interface_down/edesk_dc_copper_interface_down_edesk003.html)、[H3C](https://wwwsg.h3c.com/en/d_202503/2384993_294551_0.htm)、[锐捷](https://eo-sgp-cos.ruijie.com/background/Document/2023-04-14/e65c90bdd3ca44f095d116fe00e5b208.pdf)及[Cisco](https://www.cisco.com/c/en/us/td/docs/switches/lan/c9000/infra/tdr/tdr-for-cable-status.html)文档。

## 界面与回归

- 保留六个主导航。工具箱四组各五个入口，临时现场服务与黑匣子共用无边框的自适应表单。
- Windows 原生 ICMP 句柄用例仍发送 50 次探测，把并发运行时允许的系统句柄波动调整至 8。
- 产品构建使用 CGO_ENABLED=0。模块依赖及桌面资源在构建时准备，前端无需运行时 CDN。
- 回环验收补修双端测速的自动端口分配。请求端口 0 时会先为 TCP 和 UDP 保留同一端口，再交付会话口令；显式指定端口仍沿用原有策略。
- 黑匣子启动时复制并规范化目标列表，避免调用方重复使用同一配置时与后台巡检并发读写。
