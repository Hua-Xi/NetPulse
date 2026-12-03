# NetPulse 网脉

NetPulse 是给网络运维和弱电工程师用的中文现场排障工具，有 Windows 桌面版和 Android 版。站在摄像头旁边，可以用手机确认自己连的是哪张网、网关在哪里；回到机房，可以用电脑找设备、核对点位，或留下长时间记录，查清昨晚哪一路先掉线。扫描、排障树和现场记录都可以在没有外网的局域网里使用。

## 下载

| 平台 | 安装包 | 对应源码 |
| --- | --- | --- |
| Windows 64 位 | [桌面版 1.1.1 ZIP][windows] · 解压后运行 `NetPulse.exe`，需要 WebView2 | [桌面源码 ZIP][desktop-src] |
| Android 手机 / 工程宝 | [手机版 1.3.1 APK][android] · FieldTest 测试版，支持 Android 6.0 起的 ARM 32 位和 64 位设备 | [手机源码 ZIP][mobile-src] |

[桌面版发布说明][desktop-release] · [手机版发布说明][mobile-release] · [下载文件的 SHA-256 校验值][checksums]

## 第一次到现场

**先看自己连到了哪里。** 手机打开「现场诊断」，核对本机 IPv4、当前网卡和网关。如果手机还在用移动数据，先接入设备所在的 Wi-Fi 或插上网线。遇到「摄像头没画面」等问题，可以直接点首页的症状，也可以进「分支排障树」，跟着每一步的观察结果继续查。

<a href="docs/screenshots/mobile-1.3.1/field-diagnostics.png"><img src="docs/screenshots/mobile-1.3.1/field-diagnostics.png" width="300" alt="Android 现场诊断首页，显示本机地址、网关、当前网卡以及摄像头没画面和分支排障树入口"></a>

**再找现场设备。** 在电脑打开「扫描与资产 → 工程宝发现」，选接在现场交换机上的网卡。图中找到了南门摄像头和一台办公电脑；如果想知道摄像头会不会间歇掉线，可以只勾选它，加入批量长 Ping。下次巡检时，再用同一范围的扫描结果对比设备变化。

[![桌面版工程宝发现，示例网段里列出南门摄像头与办公电脑，可选中设备加入长 Ping](docs/screenshots/desktop-1.1.1/discovery.png)](docs/screenshots/desktop-1.1.1/discovery.png)

**离场前留下记录。** 在「当前现场」导出现场包（`.netpulse.json`），交给下一班继续查。电脑和手机在同一局域网时，也可以用「跨端直传」配对，传现场包、排障剧本或 DXF 底图。

## 按故障找工具

| 现场遇到什么 | 打开哪里 | 看哪条线索 |
| --- | --- | --- |
| 摄像头能 Ping 通，录像还是跳帧 | 桌面「摄像头 RTSP 体检」 | 看实收码率、帧率和 RTP 序号缺口，再对照交换机端口的丢包计数。 |
| 白天一切正常，夜里偶尔掉线 | 桌面「故障黑匣子」 | 把网关和可疑设备一起加入监测。次日按时间回看，是单台设备先掉，还是几台同时掉。 |
| 要给新设备分配地址，手里的台账可能过期 | 桌面「扫描与资产 → IPAM 地址矩阵」 | 对照已发现设备和预留地址，在改 IP 前检查拟用地址是否被占用。 |
| 手机拿到了 169.254 开头的地址 | 双端「分支排障树」中的 169.254 剧本 | 按现场条件逐项核对网线、上联端口和 DHCP，记录哪一步开始不通。 |
| 要把摄像头的位置交给接班同事 | 桌面「现场底图」 | 导入图纸或照片，把点位和设备 IP 绑在一起，导出巡检图。 |

桌面首页也可以按症状开始检查。知道工具名时，按 **Ctrl+K** 搜索即可。以下桌面和手机截图均来自上述发布版本的测试环境，使用示例现场数据。

[![桌面暗色首页按症状列出常用排查入口](docs/screenshots/desktop-1.1.1/home.png)](docs/screenshots/desktop-1.1.1/home.png)

## 手册与开发

- 想查工具的使用条件、命令行参数或便携模式，见[现场使用手册](docs/FIELD_GUIDE.md)和[手机版使用说明][mobile-guide]。
- 想把班组经验做成大家都能用的剧本，可以从[社区排障树](community-playbooks/README.md)下载示例，也可以提交自己的剧本。
- 想复现发布版本，请使用上表对应的源码包，或检出[桌面 1.1.1 源码][desktop-tag]及[手机 1.3.1 源码][mobile-tag]。Windows 在仓库根目录运行 `.\scripts\build.ps1`，Android 构建步骤见[手机版源码说明][mobile-build]。

NetPulse 采用 **GPL-3.0-only** 许可证。感谢 GPT、Gemini 和反重力在项目开发中提供的支持。[许可证](LICENSE) · [第三方组件与来源](docs/THIRD_PARTY.md)

[windows]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/6ee5a447f582cd9e43c318a72b1b85ae6acea076/NetPulse-1.1.1-Windows-x64.zip
[android]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/6ee5a447f582cd9e43c318a72b1b85ae6acea076/NetPulse-Mobile-1.3.1-FieldTest.apk
[desktop-src]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/6ee5a447f582cd9e43c318a72b1b85ae6acea076/NetPulse-1.1.1-source.zip
[mobile-src]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/6ee5a447f582cd9e43c318a72b1b85ae6acea076/NetPulse-Mobile-1.3.1-source.zip
[checksums]: https://raw.githubusercontent.com/Hua-Xi/NetPulse/6ee5a447f582cd9e43c318a72b1b85ae6acea076/SHA256SUMS.txt
[desktop-release]: https://github.com/Hua-Xi/NetPulse/releases/tag/v1.1.1
[mobile-release]: https://github.com/Hua-Xi/NetPulse/releases/tag/mobile-v1.3.1
[desktop-tag]: https://github.com/Hua-Xi/NetPulse/tree/v1.1.1
[mobile-tag]: https://github.com/Hua-Xi/NetPulse/tree/mobile-v1.3.1/mobile
[mobile-guide]: https://github.com/Hua-Xi/NetPulse/blob/mobile-v1.3.1/mobile/docs/MOBILE_RELEASE.md
[mobile-build]: https://github.com/Hua-Xi/NetPulse/blob/mobile-v1.3.1/mobile/README.md
