# NetPulse-Mobile

为安卓手机和弱电工程宝设计的离线现场工作台。版本 `1.2.4`，最低 Android 6.0（API 23），targetSdk 34。应用在设备内启动一个 Go 子进程，通过 WebView 显示随 APK 打包的中文界面。网络诊断只在操作时访问目标，字典、计算器、SOR 查看和现场包读写可断网使用。

[下载 1.2.4 Debug APK 与源码 ZIP](https://github.com/Hua-Xi/NetPulse/releases/tag/mobile-v1.2.4) · [现场使用说明](docs/MOBILE_RELEASE.md)

## 1.2.4 海康现场恢复

在「监控墙与救砖 → 摄像头恢复向导」选择现场网卡。海康设备的二维码卡片可保存或分享 400 申请文件，填入与本轮申请匹配的官方安全码可重置密码。批量面板逐台执行，激活前会重新核对设备是否未激活。设备未确认写回时，先核对状态再操作。

400 文件使用 176 字节申请串拼接 36 字节完整设备序列号，文件名使用序列号末尾 9 位。其他长度的设备可继续使用二维码，或使用原厂工具处理。

## 1.2.3 工程宝测试包

1.2.3 的工程宝测试 APK 使用独立应用 ID `org.netpulse.mobile.fieldtest`，名称为「NetPulse 工程宝（测试）」，可与已有正式版并列安装。它包含 `arm64-v8a` 和 `armeabi-v7a` 两个核心。正式版的应用 ID 为 `org.netpulse.mobile`。

要从这份源代码重建同用途的测试包，请在独立副本中把 `android/app/build.gradle.kts` 的 `applicationId` 改为 `org.netpulse.mobile.fieldtest`，把 `android/app/src/main/AndroidManifest.xml` 的应用名称改为「NetPulse 工程宝（测试）」。使用自己的签名证书，按原有 Release 构建步骤打包。安装时 Android 还会核验签名。

在「同网段直传」与 NetPulse Windows 1.0.4 或 1.0.5 配对后，可将 DHCP 和二层雷达检查委托给电脑，或从手机的「忘记密码」页领取电脑单独共享的材料。接收前核对厂商、设备 IP、序列号和材料来源。在同一局域网内，选择带 MAC 的海康设备后，手机可直接申请找回二维码，查看密保是否启用，并把二维码保存到相册。使用微信「海康威视客户服务」扫码获取安全码。现场同时保留原有的 ISAPI 恢复邮箱二维码入口。

在「工具与交接 → 6 合 1 小工具 → NAT / 宽带会话」中，可选择现场网卡，与电脑、另一台工程宝或自建 Linux 接收端做 TCP 配对诊断。容量估算使用同一现场、同一设备会话表的基准和读数。500、2000、5000、10000 档位用于离线模拟。分支排障树的「批量导入 JSON / ZIP」也可直接读取整个共享剧本包。

## 从哪里开始

安装 Debug APK 后打开「现场诊断」，接入 Wi-Fi 或插入 Type-C 网卡，查看接口、IP 和网关。同时连着移动数据和现场 Wi-Fi 时会优先选择现场链路，也可手动选卡。没网时可直接打开 Wi-Fi 设置，连接后返回刷新。摄像头问题可从首页「摄像头没画面」直接进入监控墙。在「工具与交接」设置现场名称，也可从系统文件选择器导入桌面版现场包。

| 工作区 | 现场操作 |
| --- | --- |
| 现场诊断 | 对网关或自选目标进行轻体检。分层诊断按网关、DNS、TCP/TLS 和 HTTP 首字节展示结果。寻线在通断变化时蜂鸣、闪屏并播报中文，可手动结束。 |
| 无线与扫描 | 查看 2.4 / 5 GHz 主信道上的可见 AP 数和走动时的 BSSID、RSSI 变化。输入本网或已有路由的目标 CIDR 扫活，运行局域网多播发现，管理 /24 的 254 格地址及备注。 |
| 交换机 / 监控 | 按厂商、关键词筛选桌面版 66 条交换机命令，使用 90 条英文日志词典翻译现场日志。连接 USB-OTG、SSH 或 Telnet 终端，按设备类型进行线缆诊断。在监控施工台查看抓图、镜头控制、RTSP 体检和录像机状态。 |
| 工具与交接 | 光功率四档判定、链路损耗估算、SOR 曲线和事件、监控带宽 / RAID 存储 / PoE 预算、照片与 DXF 底图标点、巡检 PNG、桌面遥控、复制脱敏简报及现场包交接。 |

通过顶部眼睛可为屏幕与巡检图片打码。微信简报和求助摘要始终使用脱敏结果。现场交接包供接班人恢复现场，保留资产地址、项目名和备注。导入确认后替换当前现场。机房暗色与户外浅色可随时切换。

详细的 USB 芯片兼容表、现场图和电脑互导操作见 [移动版现场使用说明](docs/MOBILE_RELEASE.md)。

## 核心与现场数据

- `core/` 使用纯 Go 和原子替换的 JSON 文件。启动后只监听 IPv4 回环地址的随机端口，每次从系统随机源生成 24 字节令牌。标准输出只发布一行就绪信息。API 校验令牌、Host、Origin 或同源 Referer，健康检查可匿名读取。
- `android/` 从安装时解出的原生库目录启动可执行文件。`libnetpulse_core.so` 是可执行 ELF。Activity 关闭时回收进程；父进程意外终止时，管道 EOF 触发 Go 服务退出。
- WebView 用同一回环源打开 `/app/index.html`，在壳内映射到 APK 的 `assets/www/index.html`。导航封闭、资源按路径放行，HTML 使用 CSP。连接令牌经本地 JS 桥取得。系统文件选择器可读写现场包，无需共享存储权限。
- Kotlin 使用 ConnectivityManager 的 LinkProperties 提供网卡、网关和系统 DNS，补充 Android 限制访问的 netlink、邻居和路由信息。主动探测优先无特权 ICMP，按系统可用性尝试系统 ping，并回退到有超时的 TCP。TCP 拒绝连接也能证明主机有响应。
- 单次扫活最多 /22，局域网多播发现支持 SSDP、mDNS、ONVIF、海康 SADP、大华 DHDiscover。发现结果取决于交换机、AP 隔离、系统权限及设备是否应答。IPAM 按项目观测和预留计算，达到 85% 提示。
- 现场包使用 `netpulse.site/1`。读入时按桌面字段白名单解码、移除凭据字段，对可识别的凭据文本拒绝保存。支持桌面拓扑、底图、工作区等字段随包往返。单个 JSON 或 SOR 上限均为 16 MiB。
- OTDR 支持 Telcordia SR-4731 v1/v2 单脉宽记录，报告 CRC-16 状态，曲线保峰下采样至最多 1200 点。多脉宽记录请在仪表上先导出单条曲线。

### 串口与监控施工台

在「交换机 / 监控 → 终端」选择 USB、SSH 或 Telnet。USB 需要支持 Host 模式的手机或工程宝、OTG 转接头和数据线。系统弹窗授权后可选 9600 或 115200，格式为 8N1。SSH 首次连接时请核对设备端 SHA-256 指纹；指纹改变会停止连接。记住 SSH 密码需主动选择，保存到 Android Keystore 加密的应用私有存储。Telnet 以明文在现场网络内传输。终端输出用于当前会话，交接包不包含密码、SSH 指纹和命令历史。

在支持 TDR 的 Cisco IOS 电口可发起测距并读回结果。华为 VRP 和 H3C Comware 需要先进入对应接口视图。TDR 可能短暂中断链路，执行前会显示待发命令。不支持已知命令的系列可以查看离线手册。

在「监控施工台」选择发现结果或手动添加摄像机，再设置通道、账号与刷新间隔。镜头按钮取决于设备固件及权限。验收拼图导出为 PNG；开启外发打码后隐藏原始画面，避免烧录在画面内的 OSD 泄露。RTSP 通过 TCP 交织传输采样，丢包比例按收到的 RTP 序号缺口计算，无法衡量 TCP 链路重传。NVR 读取海康与大华的通道和硬盘信息，ONVIF 通用接入只展示设备提供的信息。

认证失败的设备会暂停后续请求，其他设备可继续巡检。核对账户后在施工台手动解除。批量改 IP、名称、OSD 时先从设备读取原值，核对差异后再提交。设备固件缺少对应接口或当前值已改变时，按屏幕回执处理。

### Android 权限与设备差异

在无线页按需授权精确位置，并开启系统定位。Android 13 起同时申请附近 Wi-Fi 设备权限。被限频时显示系统缓存状态和采样时间；Wi-Fi 信道柱高表示可见 AP 数。工程宝若未安装中文语音包，可使用蜂鸣和屏幕提示。[Android Wi-Fi 扫描说明](https://developer.android.com/develop/connectivity/wifi/wifi-scan)

### V1.1.0 新工具

| 到哪里找 | 可以做什么 |
| --- | --- |
| 现场诊断 → 测速与外网 | 从手机测上下行、延迟和抖动，在本地与另一台 NetPulse 对测 TCP，比较 DNS/DoH 应答，查看站点证书链和有效期。 |
| 现场诊断 → 幽灵丢包与黑匣子 | 同时采样最多四个位置，按时间回放通断，保存或分享离线 HTML。 |
| 无线与扫描 → 网络拓扑图 / 变动时光机 | 查看连接位置的证据，点节点打开探测或终端。两次完成扫描后分别保存快照，比较设备和地址变化。 |
| 交换机 / 监控 → SNMP 面板与溯源 | 读取端口、错误计数、LLDP、光模块和 PoE，跨已选交换机查设备接在哪个口；需要重启供电时先核对端口和影响。 |
| 工具与交接 | 算子网、查 MAC 厂商、唤醒设备、查常用服务、比较配置、闪灯找线；分享一个本机文件、使用离线排障剧本，或导出四张工作表的 Excel 台账。 |
| 工具与交接 → AI 指挥台 | 选服务商和要带入的诊断、交换机日志、拓扑或四点采样摘要，预览再发送。API Key、读写团体字、已记住的设备凭据用 AndroidKeyStore 加密，换手机需重新录入。 |

### V1.2.1 跨端联动

- 「工具与交接 → 传文件与 SOP → 分支排障树」可读取 `netpulse.playbook/1` 和 `netpulse.playbook/2`，用电脑版 1.0.3 支持的 `/2` 格式保存编辑后的剧本。内置摄像头、办公室和机柜三套剧本，可在路径图点已走节点重选分支。AI 会诊节点会把已走路径的证据带入 AI 问题草稿。
- 「变动时光机」按 /24 显示 254 格扫描差异，点地址格可看详情。「现场图」可从资产和拓扑选择设备打点，显示拓扑连线，并在拓扑图定位对应设备。
- 「监控施工台」可保存名称和 OSD 模板、预览后批量套用。支持在线时预存旧点位配置，替换时复用旧 IP 和通道。替换需要同厂商设备接口及新机账号。
- 临时传文件默认显示四位数字短路径，也可以输入 1–16 位字母或数字。跨端直传使用单独的六位配对码。电脑 1.0.4 可在应用中开启配对，手机 1.2.3 可拍摄二维码连接。配对后可双向交换现场包、排障树和 DXF，也可在免 Root 工程宝上委托电脑执行 DHCP 与雷达检查。随包的 `netpulse-link` 命令行接收程序仍支持文档传输。用法见 [移动版现场使用说明](docs/MOBILE_RELEASE.md#局域网直传)。
- 「工具与交接 → 设置」中可按需启用 Root 增强。从所选网卡核对 DHCP、观察二层帧并导出 PCAPNG、进行 IPv4 MTR 或在 UDP 69 与指定设备传文件。关闭开关或退出核心将结束子进程。

### 安卓架构

64 位使用 `GOOS=android GOARCH=arm64`，32 位使用静态 `GOOS=linux GOARCH=arm GOARM=7` 兼容核心。两个目标均以 `CGO_ENABLED=0` 编译。源码随附两个 ABI 的核心与 Chrome 44 兼容的 ES5 经典 IIFE 离线前端，应用声明 `minSdk=23`、`targetSdk=34`。

## 构建与验收

准备 PowerShell（Windows PowerShell 5.1 或 PowerShell 7）、Go 1.22.12、Node.js 22 LTS（22.13+）、JDK 17、Android SDK Platform 34 和 Build Tools 34.0.0。设置 `JAVA_HOME`、`ANDROID_HOME`，将 Go、Node 和宿主 C 编译器加入 PATH。Windows 的 Go race 检查需要支持 race 运行库的 MinGW-w64 GCC。首次构建需联网取得锁定依赖与 Gradle 8.9。

```powershell
./scripts/check.ps1
./scripts/build-android.ps1 -Variant Debug
./scripts/build-android.ps1 -Variant Release
```

默认脚本检查宿主机、前端和两种交付 ABI。要独立验证前端，可在 `web/` 执行 `npm ci && npm run typecheck && npm test && npm run build`。使用随源码提供的核心和前端资源，可在 `android/` 单独运行以下命令。

```sh
./gradlew :app:testDebugUnitTest :app:assembleDebug
```

产物在 `android/app/build/outputs/apk/debug/app-debug.apk`。Debug 默认使用调试密钥，启用 V1 与 V2 签名。Release 供自行签名。要在构建时用自己的密钥启用 V1 与 V2 签名，请设置 `NETPULSE_RELEASE_STORE_FILE`、`NETPULSE_RELEASE_STORE_PASSWORD`、`NETPULSE_RELEASE_KEY_ALIAS`、`NETPULSE_RELEASE_KEY_PASSWORD` 后运行 Release 构建。修改核心或前端后，重新运行构建脚本同步两种 ABI 的 `libnetpulse_core.so` 和 `assets/www/`。

```text
core/       Go 核心、离线词典、桌面交接样例、单元测试
web/        React / TypeScript / CSS、构建配置、前端测试
android/    Kotlin 壳、系统桥接、权限、Gradle 项目与 Wrapper
scripts/    跨平台 PowerShell 构建与检查
.github/    Android 构建工作流
licenses/   随附组件的上游许可和归属
```

## 许可与来源

本项目采用 GNU GPL 第 3 版（SPDX 标识 `GPL-3.0-only`）。完整条款见根目录 `LICENSE`。现场包格式、命令与日志词典、OUI 数据、光纤工具移植自用户提供的 NetPulse 源码，排障树、路径图、DXF 联动和二层分析参考电脑版 1.0.2。React、Lucide、Go 及 Gradle Wrapper 等组件保留各自许可。
