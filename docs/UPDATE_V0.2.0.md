# NetPulse 0.2.0 正式版

## 正式版使用说明

- 再次打开桌面版时，启动互斥保护覆盖 Wails 消息窗口就绪前的并发启动时段，单实例锁通知已有窗口恢复并取焦点。CLI 仍可独立运行。
- 工程宝发现每批默认三轮，最多五轮，每轮接收缓冲区请求 2 MiB，轮间留有错峰间隔。每轮完成后，在同一 SQLite 事务内保存原始出席快照及网卡累计结果。重新打开应用也可继续补扫。命中分母包括在此网卡累计的全部完整轮次；较晚接入的设备也可能得到较低比例。开启插线哨兵后，新接通的有线网口会在原有体检后使用该接口发现设备。
- 「多轮出席矩阵」按时间排列所选 2–8 条记录，可以加载较早记录。首末快照决定新增和消失，部分缺席可与这两类重叠。设备优先按 MAC 匹配，地址移动与同 IP 换 MAC 都显示在格内。端口只在有端口证据的记录之间比较。可导出带 BOM 的 CSV、自包含 HTML，或发送所选矩阵给已配置的 AI。
- 「现场网络拓扑」按网关、邻居 MAC 与 LLDP/CDP 端口汇总已观察到的设备，虚线表示推测关系。灰色节点给出待核实的接入区域；在现场确认后选择设备与父节点进行挂载。MTR 路径按跳数单独标示。现场底图接受本地 PNG、JPEG（最多 4 MiB），点击图片绑定 IP，打开底图时按轮测量标点并显示结果。
- 「网络健康基线」保存网关 MAC、路由与 Metric、最多 8 个核心目标的三次 ICMP 中位延迟和响应数、资产台账和最近端口扫描证据。基准与故障时使用同一组核心目标。端口证据取自已有报告，现场发生变化后应先复扫相同范围。
- 「运维工具箱」可查看 Windows TCP 监听及 UDP 绑定进程、查看 Hosts 生效映射、拆分 IPv4/IPv6 前缀、转换四种 MAC 格式、选定资产发送单个 WOL 报文。AI 唤醒必须逐次人工批准，批准只读工具不会批准唤醒。
- CLI 使用 `netpulse-cli toolbox ports`、`toolbox hosts`、`toolbox cidr 192.168.1.0/24 -bits 26`、`toolbox mac 0011-2233-4455`。`netpulse-cli baseline` 只读查看，`baseline -compare` 在原基准上实测比较；不替换已保存基准。`discover -interface 7 -seconds 2 -rounds 3` 会保存已完成的发现轮次。

 
## alpha.2 新增功能

**原生 Nmap**。纯 Go 仍为默认引擎。本机可执行文件来自安装目录或 PATH，界面只提交结构化选项。后端固定命令、将目标解析成 IP、用标准输入传入地址，通过参数数组执行并从标准输出解析 XML。支持 TCP Connect、UDP、轻量服务版本、OS 指纹和 Nmap 支持的路由追踪组合。部分功能取决于权限及 Npcap。允许的 NSE 脚本为 http-title、ssl-cert、snmp-info 和 smb-os-discovery。界面提供固定脚本组合。本版未提供 SYN、ACK、防火墙绕行型分片 / MTU、指定源端口、default / safe 整类 NSE 或用户自定义脚本。原生扫描保留服务版本、路由、OS 及已选脚本的简短证据，可导出到 XML、CSV、JSON、HTML。

**工程宝发现**。网卡下拉列出启用且支持组播的 IPv4 接口；有 Npcap 时也可在无 IPv4 地址的接口上只监听链路元数据。每次向固定组发一轮 ONVIF、海康 SADP、大华 DHIP、mDNS 及 SSDP 请求。DHIP 同时覆盖请求指定的 .252 和设备实现常用的 .251；有效应答按 IP / MAC 汇总。管理 URL 作为文本展示，程序不会自动请求设备管理页。设备是否同网段根据所选网卡的实际前缀计算。只有设备公布掩码时才预填该前缀。本机 ARP 只能补充同一链路的 MAC，未公布型号的设备保留空值。

**Npcap 与网卡联动**。从 Windows 系统 Npcap 目录动态装载 DLL，按网卡索引转换 GUID。固定以太网过滤器、非混杂模式、非阻塞限时读取；只保留设备与链路元数据。LLDP / CDP 可提供对端名称、端口和管理地址。陌生 IPv4 观察值按 /24 展示，不能据此确定设备掩码。未安装驱动时仍可使用 UDP。选择跨网段设备会打开网卡管家，预填索引、IP 和已知前缀；原有普通用户只读、静态网卡限制、/24–/30 临时配置、冲突探测、确认、备份与还原继续生效。

**台账、差异与巡检**。归档保存在原 SQLite 数据库的增量表中。可信基线只在明确设置信任或点击更新时改变。设备移动通过 MAC 辅助识别。相同目标及探测范围的连续扫描自动比较，也可手选历史记录。过滤、未测或缺少地址均保留不确定性；只有明确拒绝的端口才标为关闭。巡检周期支持 15/30/60 分钟。每个计划固定最多 64 个内网地址、100 个端口、4 个并发，桌面关闭时取消并等待在途任务。告警记录计划名、时间、报告 ID 和变更摘要，Windows 小弹窗针对新增陌生设备、IP/MAC 变更及首次观察到的高风险开放端口。

**AI 与 CLI**。新增三项 read_only 工具 run_l2_discovery、get_asset_inventory、diff_latest_scan。助手发现只可使用操作者选定一次的网卡，使用三秒 UDP 窗口。CLI 新增 discover 和 inventory；台账查看使用 SQLite 只读模式。Npcap、Nmap 和数据包抓取库均未作为编译依赖。

协议与格式参考 [ONVIF 开发指南](https://www.onvif.org/wp-content/uploads/2016/12/ONVIF_WG-APG-Application_Programmers_Guide-1.pdf)、[SADP 字段](https://hiktools.readthedocs.io/en/latest/sadp.html)、[DHIP 发现帧实测](https://github.com/rroller/dahua/blob/main/custom_components/dahua/discovery.py)、[Npcap 非阻塞读取](https://npcap.com/guide/wpcap/pcap_setnonblock.html) 与 [Nmap XML](https://nmap.org/book/nmap-dtd.html)。

## alpha.1 保留功能


基线为已验收的 V0.1.0 源码包。原会话、工作区、网卡备份及 AI 预设继续使用原 SQLite 数据库。新资产记录存放在独立表中。

## 曲线与监控

- 单目标折线、烟雾图、多目标对齐时间轴全宽展示，高度至少 320px。点「放大全屏」进入大图，Esc 或「退出全屏」返回。
- 采样间隔小于一秒时按秒聚合，每秒及以上按连续 5–10 个包自适应聚合。中位线与四层分位带展示时延分布，丢包比例决定颜色。缺包组断线，原始峰值可在提示和样本表中查看。防毛刺开关使用成功样本的 P95 调整显示范围。
- 空白监控工作区可从启用网卡的 IPv4 默认路由带入一个网关示例，优先选择路由与接口 Metric 之和较小的出口。没有网关时显示添加目标提示。带入示例后仍由用户启动监控。

## AI 抽屉

支持离线 Markdown 标题、加粗、列表、引用、行内代码、围栏代码与复制。文本由 React 节点展示。预设新增口语和报告话风、自定义系统提示词。自定义文本随同本轮脱敏设置处理。HTTP 错误显示状态码和经过脱敏的短原因，服务返回的非结构化正文不会直接进入错误消息。

## 资产核验中心

- 手动指定一个已知服务，可核验 TCP、HTTP、HTTPS、DNS。TCP 明确拒绝记为 closed，握手成功记为 open，连接超时显示可能过滤或丢包，其他失败保留为未知。HTTP 仅读取根路径，有界解析标题，HTTPS 保留证书验证结果。普通权限可运行。
- 离线导入 Nmap XML，支持多网段、地址范围、报告中的域名、包含和排除端口。单次上限 6 MiB、4096 台主机、20000 条端口记录。保留来源与观测依据，设备判断结合报告的厂商、产品、标题、服务或操作系统信息。OUI 增补了常见网络设备和打印机厂商前缀。
- 支持 SQLite 历史、Nmap 兼容 XML、CSV、JSON 及离线 HTML。CLI 新增 scan，界面预览与实际单服务核验或 XML 导入一致的 NetPulse 命令。导入不连接报告内的地址。
- 新的默认标签「实时网段/端口扫描」与原有单服务和离线导入标签共用历史、导出及当前页 AI 分析。支持 hosts、top100、top1000、camera、no_ping 与自定义端口。排除条件同时用于 ICMP/TCP 主机发现目标和端口核验。域名先解析并固定，单次最多 4096 台主机。原 CLI 默认 tcp 模式保留单端口行为，扫描地址范围时需明确指定批量预设。
- T1 至 T4 默认并发为 2、8、24、48；所有工作线程共享发包节拍。取消会等待在途工作退出，Windows 同步 ICMP 调用最迟在单探针超时后返回。ARP 缓存、ICMP 答复、TCP 握手或明确拒绝提供不同可达证据。跨路由的 MAC 无法从本机 ARP 得知。
- UDP 53 查询根 NS，123 发送 NTP 客户端请求，161 使用无凭据 SNMPv3 引擎发现，500 只核验 UDP 端口，不建立 VPN 会话。无答复记为 open|filtered。厂商和设备类别显示为证据线索；握手成功本身不足以确定设备型号。
- 大于两万次端口核验时，关闭或过滤端口按相同状态和原因归并，并保留具体端口集合。SQLite 按主机在同一事务中保存，旧版本的整份报告仍可读取。CLI 批量扫描和桌面版均会保存历史。
- run_port_scan 使用已选定的一次性范围，每张 high_load 卡片均须点击批准。批量上限 16 台，支持安防预设和 53、123、445 等常用 TCP 端口。get_recent_scans 为只读。
- 底部 Nmap 对照命令可复制，目标、包含和排除条件随表单更新。两种工具的探活方式、重试和超时算法有差异。外部 Nmap 的 UDP 模式可能需要提升权限；NetPulse 自带 UDP 核验使用普通套接字。

Top 100/1000 采用 Nmap 服务频率的 TCP 端口排名，仅内置端口号，同频按端口号排序。[Nmap 端口选择说明](https://nmap.org/book/man-port-specification.html) · [原始数据](https://github.com/nmap/nmap/blob/master/nmap-services)

Nmap XML 格式参考 [Nmap 官方 DTD](https://nmap.org/book/nmap-dtd.html)。离线 OUI 样本来自 [IEEE MA-L 注册表](https://standards-oui.ieee.org/oui/oui.csv)。

