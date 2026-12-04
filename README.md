# NetPulse 网脉

**面向网络运维、弱电施工和监控巡检的中文现场排障工作台。** NetPulse 主打局域网故障定位、摄像头与录像机巡检，以及手机和电脑之间的现场交接。用手机或工程宝在设备旁核对网卡和 IP，用 Windows 在机房做批量盘点和长时间取证。常用局域网工具、排障树和现场记录都可以离线使用。

## 下载

| 平台 | 安装包 | 对应源码 |
| --- | --- | --- |
| Windows 64 位 | [桌面版 1.5.1 ZIP][windows] · 解压后运行 `NetPulse.exe`，需要 WebView2 | [桌面源码 ZIP][desktop-src] |
| Android 手机 / 工程宝 | [手机版 1.7.0 APK][android] · FieldTest 测试版，支持 Android 6.0 起的 ARM 32 位和 64 位设备 | [手机源码 ZIP][mobile-src] |

[桌面版发布说明][desktop-release] · [手机版发布说明][mobile-release] · [桌面 SHA-256][checksums] · [手机 SHA-256][mobile-checksums]

## 本轮新增

- **Windows 1.5.1**统一默认网卡选择，修复 Wi-Fi 扫描等待、分锅诊断英文报错和现场工具的布局问题。
- **整网监控诊断**补充录像计划和时钟核对，支持导入平台 CSV / XLSX 做三表对账，可导出带异常时间轴的离线 HTML。分段丢包可开启过夜哨兵。
- **NVR 跨网段发现与摄像头对账**支持在指定范围内发现录像机、做 RTSP 短时取样，并核对重复挂载、疑似漏录及历史在线设备。抓包可显示 VRRP、HSRP 和 OSPF Hello 线索。
- **设备扫描识别**固定展示设备类型、型号、MAC、厂商和序列号，复制结果时会带上这些字段。未识别的项目会明确标记。
- **内网对打测速**可在电脑、Android 手机和工程宝之间测 TCP 上下行及 UDP 丢包和抖动。显示空载与满载延迟，也可限速并监测电视墙或平台，探活异常时自动停止测速。
- **一键整网监控诊断**从首页打开。先在当前网卡免密扫描 NVR，再逐台填写或沿用已加密保存的凭据。跨网段录像机可手动添加。可查看 NVR 码流、分段丢包和优先整改项，复制诊断单或交给 AI 分析。

## 现场遇到什么，先用哪个功能

| 现场痛点 | 从哪里开始 | 能拿到什么证据 |
| --- | --- | --- |
| Wi-Fi 连上了，网页打不开或特别慢 | 双端「网络分层诊断」 | 逐项看网关、DNS、TCP / TLS 和 HTTP 首字节耗时，缩小故障范围。 |
| 设备偶尔掉线，到了现场又正常 | 桌面「故障黑匣子」或手机「四点幽灵丢包」 | 对照同一时段网关、上联和目标的延迟与中断，判断几台设备是否同时异常。 |
| 摄像头能 Ping 通，监控还黑屏或跳帧 | 「监控施工台」抓图、RTSP 体检和 NVR 体检 | 分开看网络可达、是否有画面、码流收到了多少，以及录像机通道和硬盘状态。 |
| 新装摄像头找不到、IP 撞车，或者不知道接在哪个口 | 「工程宝发现」「IPAM 地址矩阵」「MAC 溯源」 | 按结果核对 IP、MAC、型号和序列号。比对预留地址与历史快照，在支持的交换机上用转发表和 LLDP 找端口。 |
| 工程宝拿到 `169.254.x.x`，调试电脑也进不了设备网段 | 「169.254 自动地址排查」「工程网卡档案」 | 逐项核对链路、VLAN 和 DHCP。Windows 可以切换现场网卡档案或添加辅助 IPv4。 |
| 摄像头忘了密码，现场只有手机 | 「忘记密码」 | 对支持的海康设备获取申请二维码或导出 400 XML，收到官方安全码或回执后提交重置。 |
| 同事接班时不知道查到哪一步，设备位置也说不清 | 「分支排障树」「现场底图」「现场交接」 | 保存当前分支和现场记录，给设备标注图纸位置，并导出可继续使用的现场包。 |

## 核心功能

### 网络与设备盘点

- 在选定网卡和网段做**设备发现与资产盘点**。用 IPAM 记录地址占用、预留和备注，再用快照对比找新增设备、离线线索和地址变化。
- 用**单台或批量长 Ping** 对照多个观测点的偶发丢包，用双端测速测量现场路径的上传和下载。桌面可查看流量 Top N 并按条件抓包，导出 PCAPNG。
- 在**交换机终端**通过 SSH、Telnet 或支持的串口查配置和日志。SNMP 可读取接口计数和 PoE 状态，查线可结合 MAC 转发表、LLDP 和设备自带测距功能。

### 监控巡检与弱电施工

- 用**多宫格抓图**查看多台摄像头的当前画面，用 RTSP 体检查实收码率、帧率和 RTP 序号缺口，再用 NVR 体检查支持机型的通道和硬盘。
- 在**监控施工台**预览地址、点位名、OSD 和网络配置，确认后再修改。可保存监控模板、换机后复用点位，或对支持的摄像头执行软重启。
- 在**海康官方找回流程**中获取申请二维码、导出 400 XML 或导入官方回执。兼容机型可在手机上完成申请、分享材料和提交重置。其他品牌可按向导查看对应的厂商恢复方式。
- 用**光功率、链路损耗和 SOR 曲线**核对光路。把设备绑定到照片或 CAD 底图的点位，巡检后导出带状态的现场图。

### 排障经验与交接

- 把常见故障写成**可导入的分支排障树**。程序自动执行可以测量的项目，现场人员按指引看灯、换线或核对配线。用续查卡交接当前进度。
- 用**现场包**（`.netpulse.json`）让接班人继续编辑。手机和电脑可在局域网配对后传现场包、剧本和 DXF，也可用快传收发文字和文件。发群时可用脱敏简报或巡检图。
- 需要辅助分析时，可在 **AI 会诊**选择自己的服务商，只带入勾选的检测结果，预览后再发送。

## 电脑和手机怎么选

| 使用场景 | Windows 桌面版 | Android 手机 / 工程宝 |
| --- | --- | --- |
| 最适合 | 机房值守、批量配置、夜间盯盘、台账和图纸整理 | 设备旁快速确认网络、走动测 Wi-Fi、插 Console 线、拍照标点 |
| 常用入口 | 黑匣子、抓包、IPAM、工程网卡档案、RTSP 体检 | 轻体检、无线与扫描、监控施工台、分支排障树 |
| 怎么配合 | 按现场集中存档，接收手机带回的现场包和材料 | 先在设备旁留证，直接传给电脑或导出给下一班 |

现场能取到哪些数据，取决于设备协议、账号权限和所选网卡。需要底层抓包的场景可按手册配置 Windows Npcap，或在支持条件下使用手机的 Root 增强及电脑委托探针。 [现场使用手册](docs/FIELD_GUIDE.md) · [手机版使用说明][mobile-guide]

## 第一次到现场

**先看自己连到了哪里。** 手机打开「现场诊断」，核对本机 IPv4、当前网卡和网关。如果手机还在用移动数据，先接入设备所在的 Wi-Fi 或插上网线。遇到「摄像头没画面」等问题，可以直接点首页的症状，也可以进「分支排障树」，跟着每一步的观察结果继续查。

<a href="docs/screenshots/mobile-1.3.1/field-diagnostics.png"><img src="docs/screenshots/mobile-1.3.1/field-diagnostics.png" width="300" alt="Android 现场诊断首页，显示本机地址、网关、当前网卡以及摄像头没画面和分支排障树入口"></a>

**再找现场设备。** 在电脑打开「扫描与资产 → 工程宝发现」，选接在现场交换机上的网卡。图中找到了南门摄像头和一台办公电脑；如果想知道摄像头会不会间歇掉线，可以只勾选它，加入批量长 Ping。下次巡检时，再用同一范围的扫描结果对比设备变化。

[![桌面版工程宝发现，示例网段里列出南门摄像头与办公电脑，可选中设备加入长 Ping](docs/screenshots/desktop-1.1.1/discovery.png)](docs/screenshots/desktop-1.1.1/discovery.png)

**离场前留下记录。** 在「当前现场」导出现场包（`.netpulse.json`），交给下一班继续查。电脑和手机在同一局域网时，也可以用「跨端直传」配对，传现场包、排障剧本或 DXF 底图。

桌面首页也可以按症状开始检查。知道工具名时，按 **Ctrl+K** 搜索即可。页面截图来自桌面 1.1.1 和手机 1.3.1 的测试环境，使用示例现场数据。

[![桌面暗色首页按症状列出常用排查入口](docs/screenshots/desktop-1.1.1/home.png)](docs/screenshots/desktop-1.1.1/home.png)

## 手册与开发

- 工具的使用条件、命令行参数和便携模式见[现场使用手册](docs/FIELD_GUIDE.md)及[手机版使用说明][mobile-guide]。
- 想把班组经验做成大家都能用的剧本，可以从[社区排障树](community-playbooks/README.md)下载示例，也可以提交自己的剧本。
- 想复现发布版本，请使用上表对应的源码包，或检出[桌面 1.5.1 源码][desktop-tag]及[手机 1.7.0 源码][mobile-tag]。Windows 在仓库根目录运行 `.\\scripts\\build.ps1`，Android 构建步骤见[手机版源码说明][mobile-build]。

NetPulse 采用 **GPL-3.0-only** 许可证。感谢 GPT、Gemini 和反重力在项目开发中提供的支持。[许可证](LICENSE) · [第三方组件与来源](docs/THIRD_PARTY.md)

[windows]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/b6de76006bbf197c9d99d6a529d03e863cc1cc88/NetPulse-1.5.1-Windows-x64.zip
[android]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/7a7f4ba3b7edb9f24e2a3e9d264956d3b7f8c63e/NetPulse-Mobile-1.7.0-FieldTest.apk
[desktop-src]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/b6de76006bbf197c9d99d6a529d03e863cc1cc88/NetPulse-1.5.1-source.zip
[mobile-src]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/7a7f4ba3b7edb9f24e2a3e9d264956d3b7f8c63e/NetPulse-Mobile-1.7.0-source.zip
[checksums]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/b6de76006bbf197c9d99d6a529d03e863cc1cc88/SHA256SUMS.txt
[desktop-release]: https://github.com/Hua-Xi/NetPulse/releases/tag/v1.5.1
[mobile-release]: https://github.com/Hua-Xi/NetPulse/releases/tag/mobile-v1.7.0
[desktop-tag]: https://github.com/Hua-Xi/NetPulse/tree/v1.5.1
[mobile-tag]: https://github.com/Hua-Xi/NetPulse/tree/mobile-v1.7.0/mobile
[mobile-guide]: https://github.com/Hua-Xi/NetPulse/blob/mobile-v1.7.0/mobile/docs/MOBILE_RELEASE.md
[mobile-build]: https://github.com/Hua-Xi/NetPulse/blob/mobile-v1.7.0/mobile/README.md

[mobile-checksums]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/7a7f4ba3b7edb9f24e2a3e9d264956d3b7f8c63e/SHA256SUMS.txt
