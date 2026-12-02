# 现场试玩 · 12 套

| 剧本 | 首次自动检查 |
| --- | --- |
| [Wi-Fi 连着，网页全打不开](01-wifi-no-internet.netpulse-playbook.json) | 记录当前网关邻居状态 |
| [IP 能通，域名却打不开](02-domain-only.netpulse-playbook.json) | 先测实际服务地址与 TCP 端口 |
| [打印机在线，作业一直排队](03-printer-silent.netpulse-playbook.json) | 测打印机常用端口 |
| [同一排工位，有人分到怪地址](04-dhcp-roulette.netpulse-playbook.json) | 记录网关邻居作为接入参考 |
| [同一个 IP，有时是 A 有时是 B](05-duplicate-ip.netpulse-playbook.json) | 记录当前网关邻居作为对照 |
| [Ping 全绿，业务就是连不上](06-ping-lie.netpulse-playbook.json) | 测业务实际使用的 TCP 端口 |
| [监控白天好好的，入夜就掉线](07-camera-night.netpulse-playbook.json) | 记录手机侧网关状态 |
| [走到拐角，语音通话就断](08-roam-call.netpulse-playbook.json) | 读取当前 Wi-Fi 信号与频段 |
| [一开机所有 HTTPS 都报证书错](09-clock-tls.netpulse-playbook.json) | 读故障域名的 TLS 证书证据 |
| [小包没事，大文件上传卡死](10-mtu-blackhole.netpulse-playbook.json) | 先确认业务 TCP 端口能连 |
| [同一网页，有些设备秒开有些转圈](11-ipv6-half-broken.netpulse-playbook.json) | 查看受影响域名的 DNS 对照 |
| [下雨或午后高温才开始丢包](12-rain-fiber.netpulse-playbook.json) | 记录观测端网关邻居状态 |
