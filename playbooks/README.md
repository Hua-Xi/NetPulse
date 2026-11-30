# 社区排障剧本

在「运维工具箱 → 排障剧本」选择一个症状，选好现场网卡后点击「开始自动排查」。节点会根据实测结果往下走。看到手机提示或设备指示灯这类需要到场看的问题时，点一下对应选项。点已走过的节点可以重新检查，后面的记录会按新路线重建。导出记录包含实际走过的步骤、时间和测到的结果。

复制一份同目录的 `.netpulse-playbook.json` 示例，给新剧本起名后，可以从界面导入到当前现场。相同名字不能覆盖。剧本只包含声明式数据，检查对象与网卡由操作员在页面指定。

| 字段 | 填法 |
| --- | --- |
| schema | 固定为 `netpulse.playbook/1` |
| name / start | 剧本名、起点编号 |
| nodes | 1–48 个节点；编号唯一、所有节点可达、无环 |
| probe | action 填白名单动作。routes 从上往下匹配，status 可填 green / yellow / red，match 为 Go RE2 表达式。填两者时需同时匹配。最后一条仅填 next 兜底。 |
| choice | 现场观察问题，choices 填 2–3 个 { label, next }。电脑能查到的状态应由 probe 判断。 |
| ending | title 写结论，steps 写 1–8 条现场操作。 |

可用动作包括五步体检（health）、局域网 DHCP 应答（dhcp_rogue）、摄像头云平台握手（cloud_check）、DNS 对比（dns_race）、本机网卡发现（discover）、单 IP 的 80 / 443 / 554 端口扫描（scan）、二层雷达（radar）、只读交换机体检（snmp）、单 IP 的 TCP 443（port_check）和 HTTPS 证书（ssl_check）。每步最长 25 秒。剧本文件上限 128 KiB，正则上限 256 字节。

云平台检查从**本机**验证各平台入口的 DNS 和 TLS 握手；设备实际绑定、平台接入状态和码流兼容性需结合设备或手机显示核对。[萤石开放平台](https://open.ys7.com/) · [乐橙开放平台](https://open.imou.com/) · [宇视 EZCloud](https://global.ezcloud.uniview.com/)
