# 社区排障剧本

在「运维工具箱 → 排障剧本」选择一个症状，选好现场网卡后点击「开始自动排查」。节点会根据实测结果往下走。看到手机提示或设备指示灯这类需要到场看的问题时，点一下对应选项。点已走过的节点可以重新检查，后面的记录会按新路线重建。导出记录包含实际走过的步骤、时间和测到的结果。

复制一份同目录的 `.netpulse-playbook.json` 示例，给新剧本起名后，可以从界面导入到当前现场。相同名字不能覆盖。剧本只包含声明式数据，卡片可保存目标和检查参数；没有填写目标时使用现场输入。网卡在运行时选择。

| 字段 | 填法 |
| --- | --- |
| schema | 编辑器保存为 `netpulse.playbook/2`，也可导入 `netpulse.playbook/1` |
| name / start | 剧本名、起点编号 |
| nodes | 1–48 个节点；编号唯一、所有节点可达、无环 |
| probe | action 填白名单动作。routes 从上往下匹配，status 可填 green / yellow / red，match 为 Go RE2 表达式。填两者时需同时匹配。最后一条仅填 next 兜底。 |
| choice | 现场观察问题，choices 填 2–6 个 { label, next }。电脑能查到的状态应由 probe 判断。 |
| ending | title 写结论，steps 写 1–8 条现场操作。 |

## 在界面搭剧本

点「新建排障树」，选择蓝色自动检查、紫色现场观察、维修结论或 AI 会诊。每张卡可以上移、下移、选择后继卡片。上移下移改变卡片显示顺序，实际执行顺序跟随分支。试跑只执行当前检查，保存时校验整张路线图。

自动检查可用工具按用途分为以下六组。

| 用途 | 动作 |
| --- | --- |
| 基础网络 | `health`、`ping_check`、`port_check`、`http_check`、`dns_race`、`ssl_check` |
| 局域网 | `dhcp_rogue`、`radar`、`arp_guard`、`scan`、`discover` |
| 路由与丢包 | `ghost_sample`、`mtr` |
| 交换机 | `snmp`、`snmp_ddm`、`mactrace` |
| 监控与办公 | `cloud_check`、`cctv_check`、`nvr_check`、`printer_check`、`office_check` |
| 无线 | `wifi_check` |

`probe.params` 支持 `target`、`port`、`url`、`dns`、`expectStatus`、`size`、`timeoutSec`、`note`。网页正文匹配可填 `params.match`，使用 RE2，在前 256 KiB 内查找。DoH 网址应提供 DNS JSON 接口。网段扫描使用内网 IPv4 /24 至 /32，开始前会显示网段并要求确认。手输设备网址不应包含登录信息。

`choice.instructions` 可写现场观察方法，`ending.ai_handoff` 设为 true 后，操作者可将已走过的步骤与证据带到 AI 指挥台。
