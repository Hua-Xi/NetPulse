# NetPulse 网脉

**摄像头黑屏、半夜掉线、设备找不到——在机柜旁边就能查清的现场排障工具。**

给网管、弱电施工和监控维保用的中文工具。手机或工程宝在现场查网卡和设备，Windows 做批量巡检、留证和交接。局域网诊断、分支排障树、现场记录全部离线可用，不注册、不上云、数据不出你的设备。

![NetPulse 界面总览](docs/screenshots/overview.png)

[下载](#下载) · [按故障找工具](#按故障找工具) · [第一次使用](#第一次使用) · [常见问题](#常见问题) · [手册与源码](#手册与源码)

## 下载

官方版本免费下载和使用。桌面与手机共用这套 GitHub 发布入口。

| 平台 | 最新现场测试版 | 安装方式 |
| --- | --- | --- |
| **Windows x64** | **[下载 1.6.6 便携 ZIP][windows]** · [发布说明][desktop-release] | 解压后运行 `NetPulse.exe`，需要 WebView2 Runtime。包内也提供 `netpulse-cli.exe`。 |
| **Android 手机 / 工程宝** | **[下载 1.8.7 APK][android]** · [发布说明][mobile-release] | Android 6.0（API 23）及以上，支持 ARM 32 位和 64 位。同包名、同签名的 FieldTest 版可覆盖升级。 |

[历史版本][releases] · [SHA-256 校验清单][checksums] · [Windows 源码 ZIP][desktop-src] · [Android 源码 ZIP][mobile-src]

> 1.6.6 / 1.8.7 已修复单机测速失败空卡和重测提示，手机版还改进了快传监听、排障树输入和小屏拓扑。详细变更见各平台发布说明。

## 按故障找工具

不用先学软件，先想你遇到了什么：

| 现场遇到的情况 | 从这里开始 |
| --- | --- |
| Wi-Fi 连上了，网页还是打不开 | 用 **网络分层诊断**依次看网关、DNS、TCP/TLS 和 HTTP，确认卡在哪一层。 |
| 白天好好的，半夜摄像头一起掉线 | 用 **分段丢包**比较网关、上联和目标。需要长时间留证时开 **过夜哨兵**，第二天按异常时间轴查哪些组同时抖动。 |
| 摄像头能 Ping 通，电视墙还是黑屏 | 先用 **抓图墙 / RTSP 体检**确认实际画面和码流，再到 **NVR 体检**查离线通道、硬盘、录像计划和时钟。 |
| 新装设备找不到、IP 撞车或不知道网线接在哪 | 用 **工程宝发现 / IPAM**核对型号、MAC、序列号及地址占用，再用 **MAC 溯源**查支持的交换机端口。 |
| 工程宝拿到 `169.254.x.x` | 打开 **169.254 自动地址排查**，沿链路、VLAN 和 DHCP 逐步核对。Windows 可用工程网卡档案切换现场配置或添加辅助 IPv4。 |
| 换了路由器，想知道卡在局域网还是出口 | 用 **内网对打测速**测双向吞吐、UDP 丢包和抖动，再用 **单机测速 + 网关带载**同时看自有测速源的下行和网关延迟。 |
| 忘了摄像头密码，现场只有手机 | 打开 **忘记密码**，在兼容的海康设备上生成官方申请二维码或 400 XML，拿到官方安全码或回执后提交。 |
| 同事接班，不知道设备在哪、已经查到哪 | 在 **现场底图**标出点位，用 **分支排障树**保存续查进度，再通过 **跨端直传**交接现场包、剧本和 DXF 图纸。 |

## 第一次使用

1. **选对网卡。** 让电脑、手机或工程宝接到设备所在的网络。在首页核对本机地址、网关和当前网卡。Windows 按 **Ctrl+K** 可直接查工具名。
2. **先查一台，再扩到整网。** 发现设备后核对 IP、MAC 和型号。要查监控，可从首页打开「一键整网监控诊断」。发现阶段可免密扫描，读取录像机通道、硬盘和计划时使用已知的设备凭据。
3. **把证据留给下一班。** 导出现场包（`.netpulse.json`）可继续编辑和复查。整网监控诊断可导出含设备对账与异常时间轴的离线 HTML。需要发群或交给 AI 时，先预览脱敏摘要。

## 界面预览

点截图可查看原图。检测结果均为示例数据。

### Windows · 单目标深度 Ping

在同一张图上对照延迟曲线、峰值、抖动和丢包，方便追查间歇卡顿。

[![Windows 单目标深度 Ping，显示延迟曲线、峰值、抖动和丢包统计](docs/screenshots/ping.png)](docs/screenshots/ping.png)

<details>
<summary>查看更多 Windows 功能截图 · IPAM 地址矩阵、NVR 体检、设备发现</summary>

**IPAM 地址矩阵** · 用色块查看地址占用、预留和冲突。

[![IPAM 地址矩阵，不同色块对应在线、预留或冲突状态](docs/screenshots/ipam.png)](docs/screenshots/ipam.png)

**NVR 体检** · 查看通道在线状态、异常原因和硬盘信息。

[![NVR 体检显示四路录像机通道状态和硬盘容量](docs/screenshots/nvr.png)](docs/screenshots/nvr.png)

**工程宝发现** · 对照设备身份，可将目标加入长 Ping。

[![Windows 设备发现列表，可核对摄像头和电脑并加入长 Ping](docs/screenshots/desktop-1.1.1/discovery.png)](docs/screenshots/desktop-1.1.1/discovery.png)

</details>

### Android · 过夜哨兵

异常时间轴记录丢包或延迟升高的时段，标出受影响设备和同一轮出现异常的分组。值守结果可带入离线 HTML 报告。

<a href="docs/screenshots/mobile-1.8.7/overnight-sentinel.png"><img src="docs/screenshots/mobile-1.8.7/overnight-sentinel.png" width="380" alt="Android 过夜哨兵记录一条跨组同步异常，显示发生与恢复时间、峰值延迟和丢包率"></a>

<details>
<summary>查看更多 Android 界面 · 单机测速与网关带载、现场诊断首页</summary>

**单机测速 + 网关带载** · 下载时同步观察默认网关延迟。

<a href="docs/screenshots/mobile-1.8.7/gateway-speed.png"><img src="docs/screenshots/mobile-1.8.7/gateway-speed.png" width="380" alt="Android 单机测速显示 24.8 Mbps 下载速率，网关 P90 延迟从 9 ms 变为 18 ms"></a>

**现场诊断首页** · 核对本机 IP、网关和当前网卡。

<a href="docs/screenshots/mobile-1.3.1/field-diagnostics.png"><img src="docs/screenshots/mobile-1.3.1/field-diagnostics.png" width="300" alt="Android 现场诊断首页，显示本机 IP、网关和常用故障入口"></a>

</details>

## 更多现场能力

- **监控台账与施工** · 导入平台 CSV/XLSX，对照平台清单、NVR 挂载和现场发现结果，找重复挂载、疑似漏录与历史失联。监控施工台可预览地址、点位名和 OSD，在确认后写入支持的设备。
- **交换机与光路** · 支持交换机终端、SNMP 接口与 PoE 状态、MAC 转发表、LLDP、光功率预算和 OTDR SOR 曲线。Windows 底层抓包使用 Npcap，Android 的部分底层探测需要 Root 或把任务交给电脑。
- **网络质量与长时间取证** · 支持批量长 Ping、故障黑匣子、抓包和限速测速。整网监控诊断会区分设备实报码率、配置上限和 RTSP 短时取样。
- **现场经验复用** · 两端都能导入分支排障树。仓库收录 36 套社区剧本，从常见 DNS、打印机故障到电梯启动丢包、云台一转就重启。AI 会诊可选自己的服务商，审核结果摘要后再发送。[社区排障树与导入说明](community-playbooks/README.md)

设备发现、读取与写入的覆盖范围取决于型号、固件、协议和账号权限。[现场使用手册](docs/FIELD_GUIDE.md)

## 常见问题

**要联网吗？要注册账号吗？**
不用。局域网诊断、排障树和现场记录全部离线可用，不注册、不上云。只有你主动使用 AI 会诊时，才会把你审核过的脱敏摘要发给你自己选的服务商。

**收费吗？**
官方版本免费下载和使用，源码以 GPL-3.0-only 开源。

**安卓版需要 Root 吗？**
日常诊断不需要。部分底层探测受安卓系统限制，需要 Root，或者把任务交给 Windows 版完成。

**Windows 版为什么要 WebView2？**
桌面版界面基于 WebView2 渲染。多数 Win10/Win11 已自带，缺失时按发布说明装一次 Runtime 即可，便携包本身不用安装。

**查不到设备怎么办？**
先确认电脑/手机和设备在同一网段、选对了网卡，再看 [现场手册](docs/FIELD_GUIDE.md) 的排查顺序。还是不行就提 Issue，附上版本号、设备型号和复现步骤。

## 手册与源码

- **操作与排障** · [现场手册](docs/FIELD_GUIDE.md) · [Android 使用说明][mobile-guide] · [社区排障树](community-playbooks/README.md)
- **开发与构建** · [Windows 1.6.6 源码][desktop-tag] · [Android 1.8.7 构建说明][mobile-build] · [架构说明](docs/ARCHITECTURE.md)
- **反馈** · 提交问题时可附上版本号、设备型号、复现步骤和脱敏日志。[GitHub Issues](https://github.com/Hua-Xi/NetPulse/issues)

NetPulse 采用 **GPL-3.0-only**。感谢 GPT、Gemini 和反重力在项目开发中提供的支持。[许可证](LICENSE) · [第三方组件与来源](docs/THIRD_PARTY.md)

[windows]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/51789361378bbbdd8b8891337ecf14f38c2014e3/NetPulse-1.6.6-Windows-x64.zip
[android]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/51789361378bbbdd8b8891337ecf14f38c2014e3/NetPulse-Mobile-1.8.7-FieldTest.apk
[checksums]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/51789361378bbbdd8b8891337ecf14f38c2014e3/SHA256SUMS.txt
[desktop-src]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/51789361378bbbdd8b8891337ecf14f38c2014e3/NetPulse-1.6.6-source.zip
[mobile-src]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/51789361378bbbdd8b8891337ecf14f38c2014e3/NetPulse-Mobile-1.8.7-source.zip
[desktop-release]: https://github.com/Hua-Xi/NetPulse/releases/tag/v1.6.6
[mobile-release]: https://github.com/Hua-Xi/NetPulse/releases/tag/mobile-v1.8.7
[releases]: https://github.com/Hua-Xi/NetPulse/releases
[desktop-tag]: https://github.com/Hua-Xi/NetPulse/tree/v1.6.6
[mobile-guide]: https://github.com/Hua-Xi/NetPulse/blob/mobile-v1.8.7/mobile/docs/MOBILE_RELEASE.md
[mobile-build]: https://github.com/Hua-Xi/NetPulse/blob/mobile-v1.8.7/mobile/README.md
