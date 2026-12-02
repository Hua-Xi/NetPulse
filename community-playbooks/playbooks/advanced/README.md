# 疑难与间歇故障 · 24 套

| 剧本 | 首次自动检查 |
| --- | --- |
| [电梯一启动，隔壁机柜就丢包](01-elevator-door.netpulse-playbook.json) | 同步采样网关与业务端 |
| [闲几分钟后第一包总丢](02-idle-ethernet.netpulse-playbook.json) | 测单播目标的连通性 |
| [双链路聚合，只有部分业务随机慢](03-lacp-flow.netpulse-playbook.json) | 并行采样不同业务端点 |
| [平均带宽不高，会议却每隔几分钟卡](04-microburst.netpulse-playbook.json) | 对齐网关和业务的丢包窗口 |
| [下行标称百兆，上传一忙就特别慢](05-duplex-hidden.netpulse-playbook.json) | 先确认业务端口能建立连接 |
| [千兆口老是掉到百兆，拔插能好一阵](06-copper-one-gig-falls.netpulse-playbook.json) | 记录降速时目标能否应答 |
| [5 GHz 偶尔全员断十几秒，2.4 GHz 没事](07-dfs-radar.netpulse-playbook.json) | 记录当前 BSSID 的信号与频段 |
| [就在 AP 下满格，可打语音还是卡](08-wifi-full-bars.netpulse-playbook.json) | 读取当前无线信号和频段 |
| [每天进门都得重新认证，同一个 Wi-Fi](09-mac-captive.netpulse-playbook.json) | 记录当前无线连接 |
| [每隔整整一小时，企业网掉几秒](10-eap-reauth.netpulse-playbook.json) | 读取现场网关邻居作为基线 |
| [投屏设备手输地址能连，列表却搜不到](11-mdns-vlan.netpulse-playbook.json) | 核对已知服务端口能否连接 |
| [视频组播刚打开有画面，过会儿黑屏](12-one-way-multicast.netpulse-playbook.json) | 先核对已知控制连接 |
| [RTSP 端口开着，播放器只在 TCP 模式有画面](13-rtsp-udp-tcp.netpulse-playbook.json) | 确认摄像头的 RTSP TCP 端口 |
| [实时画面正常，录像回放永远差八小时](14-nvr-playback-clock.netpulse-playbook.json) | 核对录像机管理服务连接 |
| [摄像头平时稳定，一转云台就重启](15-ptz-poe.netpulse-playbook.json) | 测云台静止时的连通性 |
| [晚上报警不断，录像里像有白影飘](16-ir-spiders.netpulse-playbook.json) | 确认录像机管理端口可达 |
| [监控墙单开流畅，九宫格总冻两格](17-nvr-tile-freeze.netpulse-playbook.json) | 确认录像机媒体端口可达 |
| [扫描总能找到摄像头，却加不进录像机](18-camera-detect-only.netpulse-playbook.json) | 验证 NVR 所使用的摄像头服务端口 |
| [公司官网外网能开，公司 Wi-Fi 反而打不开](19-hairpin-nat.netpulse-playbook.json) | 测试外部公布的业务 TCP 端口 |
| [去程看着正常，连接建立时就是没有回包](20-asymmetric-route.netpulse-playbook.json) | 测目标业务的实际 TCP 端口 |
| [插网线后 Wi-Fi 上的工控设备反而失联](21-dual-nic-vpn.netpulse-playbook.json) | 对现场设备做端口基线 |
| [浏览器第一次打开网站巨慢，第二次秒开](22-quic-fallback.netpulse-playbook.json) | 记录 HTTPS 基线响应码 |
| [登录一直在，实时消息每次闲一会儿就停](23-idle-websocket.netpulse-playbook.json) | 检查同站点普通 HTTPS 基线 |
| [共享盘能进，但某个目录一打开就转圈](24-smb-enumeration.netpulse-playbook.json) | 检查文件服务器 SMB 连接 |
