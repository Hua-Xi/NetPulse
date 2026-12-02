# NetPulse 网脉

NetPulse 网脉是面向现场运维的中文网络诊断工具，提供 Windows 桌面版、命令行和 Android 移动版。摄像头跳帧时，可以把网关延迟、交换机端口计数和 RTSP 实收帧率放在一起看。故障发生在夜间时，可以让黑匣子在托盘持续记录，次日按时间回查。

**Windows 电脑版当前版本为 V1.0.3。项目采用 GPL-3.0-only 许可证。** 桌面界面、厂商词典和 CAD 读取组件随程序提供，现场使用时无需加载外网 CDN。[全部版本与源码下载](https://github.com/Hua-Xi/NetPulse/releases) · [逐版更新说明](CHANGELOG.md) · [许可证](LICENSE)

## Android 手机版

**NetPulse Mobile 1.2.4** 面向安卓手机和弱电工程宝。最低 Android 6.0（API 23），支持 ARM 32 位和 64 位，界面与常用工具随 APK 打包。发布页提供 Debug APK、源码 ZIP 和 SHA-256 校验值。[下载手机版 1.2.4](https://github.com/Hua-Xi/NetPulse/releases/tag/mobile-v1.2.4)

- **现场诊断** · 检查网关、DNS、TCP/TLS 和 HTTPS，支持网段发现、IPAM 地址矩阵和四点丢包采样。
- **监控与安防** · 发现局域网摄像头、巡检画面。1.2.4 支持海康 SADP 单台或批量使用官方安全码重置、未激活设备批量激活、找回二维码和 400 申请文件导出。写回已用模拟设备验证，真机结果请以设备反馈为准。
- **现场交接** · 导入电脑版现场包和排障树，查看 DXF、整理交接资料。同网段传输与委托检查所需的电脑版版本见使用说明。

安装后，连接现场 Wi-Fi 或有线网卡，从「现场诊断」检查所选网卡和网关。海康找回入口在「交换机 / 监控 → 监控墙与救砖 → 摄像头恢复向导」。[手机版使用说明](mobile/docs/MOBILE_RELEASE.md) · [源码与编译说明](mobile/README.md)

[社区排障树 · 36 套](community-playbooks/README.md) 支持电脑版和手机版导入，收录常见网络问题与间歇性故障。

## Windows 电脑版

V1.0.2 可按自动排障树查手机看不到摄像头的问题，把勾选的设备送入长 Ping 或摄像头批量配置，并从底图标点跳回网络拓扑。电脑同时连着内网和热点时，可给 AI 选用能上网的网卡。[使用说明](docs/UPDATE_V1.0.2.md)

V1.0.0 支持从首页直接说问题，进入 AI 多步排查。首次使用选平台、粘贴 Key 即可。五步体检、打印机和办公网检查都能复制脱敏求助。[桌面版更新说明](docs/UPDATE_V1.0.0.md)

V0.8.0 首页可直接选择打印脱机、共享报错、上网慢等六种症状。新增打印急救、办公网排障、免驱动 DHCP 检查和局域网变化时间轴。[正式版使用说明](docs/UPDATE_V0.8.0.md)

在 V0.8.0-alpha.1，可以顺着交换机转发表找终端端口，也可以同时盯四段线路，把一段间歇丢包保存成离线可回放的 HTML。交换机终端支持本地配置核查与日志翻译，原有测速和探测页增加外网吞吐、DNS 和证书对照。[本版入口与使用方法](docs/UPDATE_V0.8.0-alpha.1.md)

V0.7.0 可把当前现场的资产、254 格地址表、交换机与监控读数整理成 Excel 和 A4 交付包。在「拓扑与基线 → 现场交付」保存进离场记录，在「运维工具箱 → Wi-Fi 信道雷达」查看无线环境。新增的防火墙速查位于「监听端口查进程」。[正式版使用说明](docs/UPDATE_V0.7.0.md) · [Windows 验收记录](docs/VALIDATION.md)

## 界面预览

以下是 V0.7.0-alpha.1 的实际界面，设备、地址和读数均为演示数据。点击图片可查看原图。

[![暗色首页，从本机链路、网关、代理与 Hosts、DNS 到 HTTPS 逐项显示体检结果](docs/screenshots/overview.png)](docs/screenshots/overview.png)

| 单目标 Ping | NVR 录像机体检 | IPAM 地址矩阵 |
| --- | --- | --- |
| [![Ping 延迟曲线上两次尖峰、平均值、P95 与单包读数](docs/screenshots/ping.png)](docs/screenshots/ping.png) | [![四路录像通道的在线状态、掉线原因和硬盘录像覆盖天数](docs/screenshots/nvr.png)](docs/screenshots/nvr.png) | [![户外浅色主题下的 254 格地址矩阵，标出网关、冲突和预留地址](docs/screenshots/ipam.png)](docs/screenshots/ipam.png) |
| 示例中 80 个包全部收到，曲线上仍可看见两次延迟尖峰。 | 仓库通道报密码错误，停车场报码流不兼容，可以按原因分别处理。 | 红色的 .82 有 IP 冲突，黄色的 .201 至 .210 已手动预留。 |

V0.7.0-alpha.1 加入摄像头登录保护、换机复刻、镜头控制和 NVR 体检。黑匣子能对比昼夜掉线，交换机支持查看 PoE 预算与手动重启单口供电。[本版使用说明](docs/UPDATE_V0.7.0-alpha.1.md)

V0.6.0 可在断网时检查网卡、代理和 DNS，逐项确认修复；光纤工具支持读光功率、看 OTDR 曲线，并与本现场的交换机读数一起出验收单。[V0.6.0 使用说明](docs/UPDATE_V0.6.0.md)

V0.5.0 在摄像头工具中加入批量配置与多宫格看图，在交换机终端中加入型号识别与离线手册。见 [使用说明与支持范围](docs/UPDATE_V0.5.0.md)。

V0.4.0 的扫描结果默认只列在线设备，拓扑默认只画局域网。工具箱增加手机扫码遥控、端口闪灯寻线、远端自检报告和排障剧本。使用方法见 [V0.4.0 更新说明](docs/UPDATE_V0.4.0.md)。


## 从现场问题找到工具

| 遇到的问题 | 从哪里开始 | 可以得到什么 |
| --- | --- | --- |
| 连接总被重置，想看现场报文 | 运维工具箱 → 小白抓包 | 按网卡、协议、地址和端口观察报文，查看中文异常提示，保存 Wireshark 格式的 PCAPNG |
| 想查看交换机接口或定位铜线故障 | 运维工具箱 → 交换机终端 | SSH、Telnet 或 COM 登录，使用厂商巡检模板，读取线对状态与距离 |
| 网页打开慢，想分清网络和业务端的影响 | 首页 → 网络与业务分锅诊断 | 默认网关、DNS、TCP/TLS 和首字节耗时 |
| 摄像头在线，录像却跳帧 | 运维工具箱 → 摄像头 RTSP 体检 | 实收码率、估算 FPS、RTP 序号缺口、关键帧间隔，以及对应的排查建议 |
| 设备偶尔在半夜掉线 | 运维工具箱 → 故障黑匣子 | 按现场记录 1–8 个关键 IP，导出近 24 小时或 7 天的故障段 |
| 想查哪台设备占了地址，或两次巡检间发生了什么变化 | 扫描与资产 | 设备发现、端口核验、资产台账、IPv4 地址矩阵和快照对比 |
| 需要把设备位置交接给下一位工程师 | 拓扑与基线 → 现场网络拓扑 → 现场底图 | 导入 DXF、DWG 或照片，绑定 IP、拖动标点，导出带在线状态的巡检 PNG |
| 需要临时接日志或向设备提供文件 | 运维工具箱 → 临时现场服务 | Syslog 接收、只读 TFTP、可重复下载的 HTTP 共享（可选仅首位浏览器领取链接），用完即可停服 |

按 **Ctrl+K** 可以直接搜索工具。双端测速、流量 Top N、二层雷达、SNMP 体检、网卡回滚和便携模式的使用方法见[现场使用手册](docs/FIELD_GUIDE.md)。

抓包的采样边界、交换机首次配对和测距操作见本版说明。[V0.4.0-alpha.1 使用与更新说明](docs/UPDATE_V0.4.0.md)

## 构建并运行

已验证的构建环境为 Windows x64、Go 1.22.12 和 Wails CLI 2.10.2。前端需要 Node.js 和 npm，仓库的 Windows 工作流使用 Node.js 22。桌面端需要 WebView2 Runtime。

在仓库根目录打开 PowerShell，执行以下命令。首次构建会下载开发依赖。

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
$env:Path = "$(go env GOPATH)\bin;$env:Path"
.\scripts\build.ps1
.\build\bin\NetPulse.exe
```

桌面程序和 CLI 都位于 `build/bin/`。常规构建使用 `CGO_ENABLED=0`。Nmap 和 Npcap 是可选组件，可在首页环境体检中查看安装状态。

## 第一次测量

以下命令分别读取本机环境、对回环地址发四次 Ping，以及采样两秒本机网卡与进程连接。都可以在没有外网或现场设备的情况下运行。

```powershell
.\build\bin\netpulse-cli.exe env
.\build\bin\netpulse-cli.exe ping -target 127.0.0.1 -count 4
.\build\bin\netpulse-cli.exe traffic -seconds 2
```

巡检结果按现场保存。在程序同级目录创建空的 `portable.txt`，下次启动时可将数据放入同级 `portable-data/`。交接现场时，使用「当前现场」导出 `.netpulse.json`。摄像头和 AI 凭据由本机 Windows 用户的凭据库保护。

## 测试与文档

安装 Windows x64 GCC/MinGW 并加入 PATH 后，执行 `.\scripts\check.ps1`。脚本运行前端测试、TypeScript 检查、Vite 构建、`go vet` 和两轮全仓 Go 竞态测试。Windows CI 的配置和各版本实际验证范围可分别查阅。[构建工作流](.github/workflows/build-windows.yml) · [验收记录](docs/VALIDATION.md)

- [现场使用手册](docs/FIELD_GUIDE.md)涵盖 CLI 参数、数据目录、协议限制和实机示例。
- [架构说明](docs/ARCHITECTURE.md)介绍探测调度、数据存储与桌面绑定。
- [第三方依赖与来源](docs/THIRD_PARTY.md)列出项目使用的组件和参考资料。

## 致谢

由gpt，Gemini，反重力大力支持
