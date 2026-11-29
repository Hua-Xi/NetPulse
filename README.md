# NetPulse（网脉）

**0.3.0** — 面向 Windows 10/11、Windows Server 运维现场的网络诊断桌面软件。

Go 1.22+、Wails v2、Windows WebView2、React + TypeScript + Vite、本地纯 Go SQLite。静态资源、白话词典和 OUI 厂商库随软件携带；运行时不加载 CDN、远程字体或外部脚本。常规探测访问用户指定的目标与其 DNS，工程宝发现使用所选网卡的本地链路组播；反向 DNS、自动 TCP 甄别均可关闭。

## V0.3.0 正式版

在「现场网络拓扑 → 现场底图」选择或拖入 DXF、DWG、PNG 或 JPEG。矢量底图支持图层显隐、缩放平移、拖动标点和导出带状态的 PNG。DWG 通过随应用分发的本地 WASM 转换。原始文件限 4 MiB，项目交接包保存可编辑的二维几何、图层选择与设备坐标。

「运维工具箱 → 排障与现场辅助 → 临时现场服务」手动启动 Syslog、只读 TFTP 或 HTTP。选择明确的本机网卡 IP 供同网设备访问。HTTP 首次领取链接后使用浏览器会话，停服即失效。TFTP 仅适合现场可信网络，选定目录中的文件均可被可达客户端读取。

「记录与体检 → 故障黑匣子」可巡检 1–8 个关键 IP。界面支持 24 小时和 7 天故障时间轴、完整文本导出与微信简报。需要收起窗口继续挂机时，在「设置与关于」开启托盘常驻。默认关闭窗口即退出。

```powershell
netpulse-cli serve syslog -listen 127.0.0.1:5514
netpulse-cli serve tftp -listen 192.168.1.20:69 -root C:\FieldShare
netpulse-cli serve http -listen 192.168.1.20:8080 -root C:\FieldShare
netpulse-cli blackbox status
netpulse-cli blackbox events -hours 168
```

NetPulse 免费开源，采用 GNU GPL 第 3 版（GPL-3.0-only）。许可证全文随源码和 Windows 构建一同分发，可在「设置与关于」离线查看。[许可证全文](LICENSE)

## 0.3.0-beta.1 现场入口

在「运维工具箱 → 排障与现场辅助」打开双端带宽测速、流量 Top N 或摄像头 RTSP 体检。三个入口均支持停止采样。使用外发打码后再复制简报，可隐藏 IP 和 MAC。

```powershell
# 接收端输出监听地址与一次性口令。客户端按提示输入口令。
netpulse-cli perf serve -listen :19520
netpulse-cli perf test -target 192.168.1.20:19520 -seconds 3 -direction both
# 新开一轮监听后测 UDP；该端口的 TCP 控制连接和 UDP 数据都需要可达。
netpulse-cli perf test -target 192.168.1.20:19520 -seconds 3 -udp
netpulse-cli traffic -seconds 2
netpulse-cli cctv -target rtsp://192.168.1.80:554/stream -seconds 3
```

测速方向以客户端为参照。TCP 使用每方向一个数据流，UDP 每方向以 5 毫秒节拍发送 1200 字节探针，用对端实收包数计算丢包。监听等待上限五分钟，口令只能成功使用一次。请在可信测试网络中传递口令。

摄像头批量体检支持每行一个地址，单次最多 16 路，同时采样最多 3 路。可在界面单独填写用户名和密码，成功鉴权后按需记入当前现场凭据库。CLI 会读取同一凭据库。先在界面保存凭据，再用无凭据 URL 运行 CLI，可以避免终端历史留下密码。

## 0.3.0-alpha.2 现场入口

在「运维工具箱 → 排障与现场辅助」打开二层网络雷达、交换机端口体检或声光寻线。可从资产表的 IP 快捷菜单或 IPAM 地址详情直接带入寻线目标。

```powershell
netpulse-cli env
netpulse-cli radar -interface 7 -seconds 5
netpulse-cli radar -interface 7 -seconds 5 -dhcp
netpulse-cli snmp -target 192.0.2.2 -community public
```

网卡编号从 `env` 的接口列表读取。雷达需要 Windows 管理员权限和 Npcap。勾选 DHCP 时只发送一次 Discover，按当前事务收集 Offer，不申请地址。SNMP 体检只读取指定 IP 的 UDP 161；使用设备已授权的 v2c 团体名。成功后凭据加密保存在当前现场，下次可省略 `-community`。图形界面的掩码输入可避免在终端历史中留下团体名。

声光寻线按 250–1000 毫秒节拍测 ICMP。拔线事件的时间为本机观测到失联的时刻，禁 Ping、掉电与拥塞也可能造成未应答。拔插复核后可选择该次事件，记录机柜与端口。停止或离开页面会关闭声音和探测。

## 0.3.0-alpha.1 现场入口

- 顶栏的「当前现场」切换项目。旁边的文件夹按钮用于新建、重命名和交接。切换会提示结束当前窗口内的任务，再打开选定现场；等待确认网卡变更期间禁止切换。
- 「扫描与资产 → IPAM 地址矩阵」可查 IPv4 /24 的 254 个可分配地址。空闲表示还没有占用证据，地址分配前仍需探活。点格子查看依据、预留地址或前往 Ping。
- 首页和「运维工具箱 → 排障与现场辅助」可打开「网络与业务分锅诊断」，看网关、DNS、逐跳丢包、TCP、TLS 与首字节结果。普通 host:port 可只核验端口，HTTP(S) URL 测应用响应。
- 网卡管家的「保存为办公网」记录所选接口。恢复会备份当前配置并启动 15 秒倒计时，连通后点击「确认网络正常」。Windows 凭据库绑定当前 Windows 用户，现场交接包仅包含诊断与资产数据。

```powershell
netpulse-cli toolbox mac 74:39:89:22:9d:44
netpulse-cli env
netpulse-cli project list
netpulse-cli project create -name "东区机房"
netpulse-cli project export -id default -file "东区.netpulse.json"
netpulse-cli project import -file "东区.netpulse.json"
netpulse-cli ipam -cidr 192.168.0.0/24
netpulse-cli blame -target http://127.0.0.1:8080/health
```

交接内容和容量限制见 [0.3.0 更新记录](docs/UPDATE_V0.3.0.md)。

## 0.2.1 正式版现场入口

- **带 U 盘出勤**。在桌面版和 CLI 所在目录创建空的 `portable.txt`。下次启动后，历史、台账和目标星标使用同级 `portable-data/history.db`，WebView2 用户数据也放入便携目录。先把应用关掉再拔盘。Windows DPAPI 保护的 AI 密钥在另一台电脑需重新填写。
- **远程改网卡**。从「运维工具箱 → 工程宝网卡管家」提权，选中远程防失联模式并确认变更。后端在应用成功后开始 15 秒倒计时，只有确认网络正常才保留新配置。
- **快速判断网页故障**。从首页启动五步体检，依次查看网卡、网关、代理与 Hosts、DNS 和百度 HTTPS。默认先等待用户点击，体检会向出口网关、配置的 DNS、阿里 DNS 和百度发起检查。
- **发给客户或群聊**。打开顶栏外发打码开关，从探测、监控或扫描结果复制简报，保存长图，或填写项目、测试人及结论后打印 A4 验收单。

### 桌面工作台

从首页进入探测、资产、拓扑或工具箱。按 **Ctrl+K** 搜索具体功能，顶栏可切换机房暗色和户外浅色。右键结果表中的设备地址可带入下一项诊断，底栏可查看并停止运行中的任务。布局和快捷键详见 [本版更新说明](docs/UPDATE_V0.2.1.md)。

## 0.2.0 核心功能

再次打开桌面程序会唤起已有窗口。「工程宝发现」默认在选定网卡连扫三轮，继续补扫会保留历史命中。开启哨兵后，插入网线即可在该物理接口自动采集。

| 页面 | 现场操作 |
| --- | --- |
| 多轮出席矩阵 | 勾选 2–8 条快照，筛选新增、消失、部分缺席与变化，导出 CSV/HTML 或请 AI 总结。 |
| 现场网络拓扑 | 按网关和邻居证据拼接拓扑，确认下联挂载；上传现场底图并点击标注设备 IP。 |
| 网络健康基线 | 健康时保存快照，故障时对比网关、路由、核心延迟、资产和端口。 |
| 运维工具箱 | 查监听端口和进程，计算 CIDR，转换 MAC，读取 Hosts 或确认发送 WOL。 |

新增只读 CLI 入口见 `netpulse-cli toolbox ports`、`netpulse-cli toolbox cidr 192.168.1.0/24 -bits 26` 和 `netpulse-cli baseline -compare`。多轮口径及实测边界见 [正式版更新说明](docs/UPDATE_V0.2.0.md)。


- 在「Nmap 扫描中心」选择内置或本机原生引擎。内置引擎默认可用；安装 Nmap 后可选 TCP Connect、UDP、轻量版本识别、OS 识别、受支持的路由追踪和四个具名资产脚本。
- 「工程宝发现」选择已连接的 IPv4 网卡。五种 UDP 协议可直接发现本地链路设备；有 Npcap 时可附加只读 LLDP、CDP、ARP 及 IPv4 广播元数据。跨网段设备可以转到网卡管家预填表单。
- 从扫描或发现结果归档，在「资产台账与巡检」编辑备注、区域、标签和信任基线。可以比较两份扫描、查看基线差异并配置 15/30/60 分钟巡检。定时任务只在桌面软件运行期间执行。
- CLI 使用 `discover -list` 列网卡，使用 `discover -interface 7 -seconds 3` 在指定网卡上发现。`inventory -view assets`、`inventory -view diff -before trusted` 和 `inventory -view logs` 分别查看台账、基线差异和巡检日志。


- 单目标延迟图和多目标时间轴支持全宽及全屏显示。烟雾图在低频采样时按 5–10 个连续包分组，在高频时按秒分组。带宽表示响应时延的分位区间。防毛刺开关只调整纵轴，实际峰值仍保留在图表提示和明细中。
- 在 AI 配置中心保存「大肥鱼口语搭子」或「极简专业报告」，可另填自定义系统提示词。历史预设自动使用口语话风。助手支持离线 Markdown 与代码复制。服务端错误仅取 JSON 的短消息，凭据与内部地址在显示前处理。
- 「Nmap 扫描中心」默认显示实时扫描。输入 IP、域名、CIDR 或多行地址范围，选择主机发现、Top 100/1000、安防端口或跳过存活检测。高级参数可排除地址和端口，调整探针间隔、超时及并发，或启用 UDP。每个主机可以展开查看端口与识别依据。
- 单服务核验、Nmap XML 离线导入、SQLite 历史和四种报告格式继续可用。实时命令栏提供 Nmap 对照命令；软件本身使用 Go 套接字和 Windows 的普通用户 ICMP/邻居表接口。
- 批量 AI 复核须先在资产页选定至多 16 台主机及常用 TCP 端口，每次点击工具确认卡后使用一次。已选范围中的域名在选定时固定为 IP。


```powershell
netpulse-cli scan -targets 127.0.0.1 -preset camera -export camera.xml
netpulse-cli scan -preset http -targets 127.0.0.1 -ports 8080
netpulse-cli scan -preset inventory -import site.xml -exclude 192.168.1.1 -exclude-ports 22 -export assets.csv
```

## 已实现

- 环境体检：进程管理员权限、IPv4/IPv6 网卡、MAC、MTU、默认网关、发送/接收协商速率，以及 WebView2、Npcap、Nmap 状态。Npcap/Nmap 均为可选，不阻止基础探测。
- Windows 原生 IPv4 `IcmpSendEcho2Ex` / IPv6 `Icmp6SendEcho2`，无原始套接字依赖。支持源地址、TTL/Hop Limit、载荷、IPv4 DF、TOS 入参、反向 DNS。间隔 50–60000ms，持续或有限次运行，最多 128 个在途探测。TCP 防禁 Ping 辅助甄别单独记录，不掩盖 ICMP 丢包。
- TCP 握手、HTTP/HTTPS（DNS/TCP/TLS/TTFB/总耗时、状态码、正文关键词、证书颁发者与到期天数）、可指定载荷的 UDP、指定 DNS 服务器的查询探测。
- IPv4 DF Path MTU 二分（默认 576–1500、可至 9000）、DF 包大小递增扫描、CIDR/IPv4 范围/多行 IP 批量探测。最多 4096 地址、64 并发；读取本地 IPv4 ARP 缓存补充 MAC 和离线厂商。
- 连续 MTR：逐跳统计、丢包、最新/最小/平均/最大/P95/抖动，疑似重复跳点提示，路由变化记录。
- 中文暗色界面、可折叠高级参数、问号白话说明、等效命令复制、实时延迟图、批量筛选、SQLite 历史、CSV/JSON/离线 HTML 报告。
- `cmd/netpulse-cli` 与桌面共享引擎，提供 `env / ping / tcping / http / udp / dns / mtu / size / sweep / mtr` 子命令。

## AI 诊断助手

所有页面右上角都有「让 AI 分析当前结果」和「复制诊断包」。后者复制含时间、页面名称与本地实测值的 Markdown，断网或未配置模型时也能用。MTR 回放会附上选中的轮次。

在「AI 诊断助手 → 配置中心」新建预设，填入服务商提供的 Base URL、模型与 Key，保存并启用后点击「测试连通性」。OpenAI 兼容预设可以填完整的聊天接口或版本前缀，如 `https://api.openai.com/v1`、`http://127.0.0.1:11434/v1`。Gemini 原生预设可填 `https://generativelanguage.googleapis.com/v1beta`。每个预设独立配置超时、脱敏、工具步数和告警分析冷却期。Key 按当前 Windows 用户用 DPAPI 加密后存入 SQLite。可跨重启切换预设，测试使用已保存的配置。

- **教学带路**聚焦一个动作，卡片可执行一步、填表或跳到测量详情。**自主排障**以实测反馈继续排查。工具预算默认 8 次、最多 15 次。暂停会中断当前请求或测量，继续后依据现有证据重新规划。补充线索可以立即转向。
- 「本轮全部同意只读工具」只对本轮有效。已选地址可自动进行有限次测量，新增目标或服务端口仍显示确认卡。批量 IP（最多 64 个地址、4 并发）、包长递增与四包 1400B 突发均逐次确认。网卡写入沿用网卡管家的备份、管理员权限和二次确认。
- 遇到模型明确拒绝原生工具时自动改用 JSON 工具协议。模型写出的工具名、参数与预算都在后端复核。诊断层识别本机 TUN 与首跳回包吻合的情况，并提示使用物理网卡源 IP 复测。
- 开启内网 IP 脱敏后，问题、实测数据、工具结果与追问中的私有地址以稳定别名发送，显示和本地执行时还原。服务商仍会收到用户选择发送的文字、主机名及测量值。密钥、预设配置和对话不属于诊断包内容。
- 对话保存在当前进程内，跨页保留。可选的监控告警自动分析在监控页接收新事件，默认冷却 300 秒。使用 `netpulse-cli ai-tools` 离线查看全部 24 项工具、参数与风险级别。

## 监控与网卡管家

- 单目标页面可切换烟雾图。每秒成功样本的中位数为主线，分布为烟雾；丢包用三色标识。MOS 用 RTT/2、抖动和丢包估算通话体验，取值 1.00–5.00。提高发包频率能显示每秒内的分布。MTR 保留最近 360 个完整轮次，拖动框选后上方跃点表跟随，并可比较两条路由变化。
- 在「多目标同屏监控」粘贴五列表格（IP、名称、分组、协议、端口），支持 CSV 和制表符，支持 ICMP、TCP 和 DNS，每个工作区最多 24 个地址。用分组名标记区域/光口以及汇聚或核心管理目标。工作区存 SQLite，每次运行在内存保留最近一小时帧、128 条标记和 256 条事件。普通探测的两个并发名额独立保留。一轮最多每目标突发 8 个包，摄像头专查还包含 50ms 在途发包、64B 对照及 TCP 握手。
- 打点自动开启前后窗口对比。告警可选 Toast、提示音及自动波形 PNG 和单轮 MTR JSON，密集事件在通知通道合并，事件列表保留明细。证据保存在用户数据目录的 `evidence/`。隐私开关启用时，界面遮盖目标和分组，后续证据隐藏 MTR 地址；之前导出的文件请在分享前检查。波形 PNG 无地址文字。首次使用 Toast 会注册当前用户开始菜单快捷方式；Windows 的通知设置和免打扰会影响实际显示。
- 网卡管家列出速率、双工、路由及组合 Metric。管理员可在确认后应用静态/DHCP 方案、叠加静态辅助 IP、在 /24–/30 内探测临时地址和设置 IPv4/IPv6 Metric。每次应用与还原前都保存备份，失败时尝试自动回滚。变更仅作用于当前活动配置，方案和备份跨重启保存在 SQLite。辅助 IP 要求静态 IPv4 网卡，限制改动 DHCP 时的意外断连。探测及系统 DAD 只能降低临时地址冲突风险。
- 顶部开启插线哨兵后，以两次稳定采样识别物理有线 Link Up，按 8 秒诊断预算检查速率、双工、网关大小包和 MAC；未获取 DHCP/网关时显示待检查。插拔实际链路和管理员写操作需要现场验收。

```powershell
.\build\bin\netpulse-cli.exe netcard
.\build\bin\netpulse-cli.exe monitor -target 127.0.0.1 -seconds 5 -burst 4 -size 1400
```

## 构建与启动

准备 Windows x64、Go 1.22+（本版 完整验证使用 Go 1.22.12）、Node.js 20.19+ 或 22.12+、npm、WebView2 Evergreen Runtime。普通发布构建 **不需要 GCC、不需要 CGO、不需要 Npcap/Nmap**。首次下载开发依赖需要网络；锁文件及编译后的 `frontend/dist/` 已提供，成品运行时不联网获取资源。

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
cd frontend
npm ci
npm run build
cd ..
$env:CGO_ENABLED='0'
wails build -platform windows/amd64 -webview2 error -trimpath
go build -trimpath -o build/bin/netpulse-cli.exe ./cmd/netpulse-cli
```

也可运行 `powershell -ExecutionPolicy Bypass -File scripts/build.ps1`。产物位于 `build/bin/`。目录部署时将 `data/` 与生成的程序放在同一目录；词典与 OUI 同时有内嵌备份，移动工作目录不影响运行。若电脑未安装 WebView2，需事先安装微软官方离线安装程序；本项目不会自动下载或安装它。

本版 的可复现桌面构建使用 **Go 1.22.12 + Wails CLI 2.10.2**，CI 也使用 Go 1.22。已确认 Wails 2.10.2 的旧绑定分析器与 Go 1.27 不兼容；编译本版 请将 Go 1.22.12 放在 PATH 前部。引擎源码声明 Go 1.22 最低版本，不代表所有后续 Go 与旧版 Wails CLI 的组合都经过验证。

开发界面：`wails dev`。单独 `npm run dev` 只用于界面开发，会明确显示未连接桌面后端并禁用探测。

## CLI 实机验收

```powershell
.\build\bin\netpulse-cli.exe env
.\build\bin\netpulse-cli.exe ping -target 127.0.0.1 -count 10 -interval 50 -timeout 1000
.\build\bin\netpulse-cli.exe ping -target 192.168.1.1 -source 192.168.1.20 -df -size 1400 -ttl 64 -dscp 0
.\build\bin\netpulse-cli.exe tcping -target 192.168.1.1 -port 443 -count 4
.\build\bin\netpulse-cli.exe http -target https://example.com -keyword Example
.\build\bin\netpulse-cli.exe udp -target 192.168.1.10 -port 7 -payload NetPulse
.\build\bin\netpulse-cli.exe dns -target 192.168.1.1 -dns-name example.com -dns-type A
.\build\bin\netpulse-cli.exe mtu -target 192.168.1.1 -min 576 -max 1500
.\build\bin\netpulse-cli.exe size -target 192.168.1.1 -start-size 32 -end-size 1472 -step 128 -count 3
.\build\bin\netpulse-cli.exe sweep -targets 192.168.1.0/24 -concurrency 32
.\build\bin\netpulse-cli.exe mtr -target 192.168.1.1 -count 3 -max-hops 30 -export route.html -format html
```

`sweep -mode size` 也支持包大小扫描。参数写在位置目标之前，推荐统一使用 `-target`。`-count 0 -stream` 为持续探测和逐秒 JSONL 快照；Ctrl+C 停止后输出最终 JSON。`-export` 和 `-format csv|json|html` 可用于各探测子命令。`-h` 显示参数说明。

## 数据与边界

- 默认历史：`%LOCALAPPDATA%\NetPulse\history.db`。可用 `NETPULSE_HOME` 指定目录，也可启用上述便携模式；支持 `-data-dir` 的 CLI 子命令以显式参数为准；不可写/损坏数据库保留原文件并提示，探测仍可运行。历史只保存完成/取消/失败时的快照，意外断电不保证保存正在运行的任务。
- 同时最多 2 个任务。单次探测超时 100–5000ms。Windows 同步 ICMP 无直接取消接口：取消后停止新发包，并等待在途调用最多一个超时窗口退出；退出时等待工作线程和句柄释放。
- Windows RTT 和 HTTP 各阶段使用原生 QueryPerformanceCounter / Frequency 高精度单调计时并保留 0.01ms；其他平台使用 Go 单调时钟。表示精度不等于线路级测量准确度；Windows 调度、驱动和 API 开销均包含在测量值中。累计丢包、均值、极值和 Jitter 全程计算；P95 使用最近 4096 个成功样本的 nearest-rank。Jitter 为按完成顺序相邻成功样本的绝对差均值。
- 持续 Ping 仅保留最近 10000 个明细点；累计统计继续增长。桌面内存最多保留约 16 个会话，已持久化历史仍可加载；每次扫描点数/包数都有上限。路由变更最多保留最近 1000 条。
- ICMP 中间跳未响应可能是路由器限速；不能仅凭某一跳丢包认定转发故障。重复地址只是疑似环路，也可能是设备接口/负载均衡行为。
- UDP 必须收到响应才标为成功，静默结果不证明端口关闭。批量“未回应”不证明 IP 空闲，不可据此直接分配地址；ARP 只是本地 IPv4 缓存，可能过期或缺少跨网段设备。
- Path MTU 当前通过 IPv4 DF 实现；超时保留无法判定，不当成需要分片。结果包含 IPv4+ICMP 共 28 字节头；达到设定上限只证明该上限可用。Size Sweep 输入是载荷字节。
- Windows 文档说明 TOS 字段可能被系统忽略；程序提供入参，不承诺线上 DSCP 生效。IPv6 提供 Hop Limit，不使用 IPv4 DF/TOS。
- HTTP 不跟随重定向；完整保留状态码，503 等响应表示传输可达，服务状态需另看。关键词最多读取 1MiB，超出范围找不到关键词不代表完整页面无此词。证书遵守系统信任验证，不绕过验证。
- OUI 是 53 条经过来源核对的常见厂商**示例前缀**，不是完整 IEEE 厂商库；本地管理 MAC 不强行归属厂商。数据可独立维护，当前内嵌数据更新需重新编译。
- 未来的额外协议可通过工具注册表和数据接口扩展。

## 质量验证

```powershell
cd frontend
npm ci
npm run build
cd ..
go vet ./...
# race 检查本身需要受 Go 支持的 Windows x64 GCC/MinGW；普通产品构建不需要。
$env:CGO_ENABLED='1'
go test -race ./...
```

完整入口为 `scripts/check.ps1`。覆盖 Step 1 回归及新版监控、统计、报表、网卡模拟验证。各版本实机验证范围见 [docs/VALIDATION.md](docs/VALIDATION.md)。

## 目录

```text
VERSION / go.mod / go.sum / wails.json / main.go / app.go
cmd/netpulse-cli/           无界面入口
internal/envcheck/          Windows 环境、网关/速率、ARP
internal/ping/              原生 ICMP + TCP/HTTP/UDP/DNS、统计、并发调度
internal/mtr/               TTL 路由追踪、变化、疑似环路
internal/ai/                预设、DPAPI、流式协议、脱敏与工具审批
internal/monitor/           独立监控、事件流、MOS、打点与证据
internal/netcard/           Windows 网卡与跃点数、备份、哨兵和系统告警
internal/probeops/          MTU、Size Sweep、IP Sweep
internal/session/           任务生命周期、快照、持久化整合
internal/probeclock/        Windows QPC / 其他平台单调计时
internal/diag/              白话原因、厂商、CSV/JSON/HTML
internal/storage/           纯 Go SQLite，Schema v1
data/                      离线词典与厂商示例
frontend/                  前端源码、锁文件、离线 dist
scripts/ / docs/ / .github/workflows/
```

详见 [本版更新](docs/UPDATE_V0.2.0.md)、[V0.1.0 版本日志](docs/UPDATE_V0.1.0.md)、[架构说明](docs/ARCHITECTURE.md)、[第三方来源](docs/THIRD_PARTY.md)。

