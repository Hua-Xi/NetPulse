# NetPulse 社区排障树

这里共享 [NetPulse](https://github.com/Hua-Xi/NetPulse) 电脑版和 Android 版都能导入的现场排障剧本。首次发布收录 **36 套**，每套从自动检查开始，再按现场证据选分支。

| 分类 | 内容 |
| --- | --- |
| [现场试玩 · 12 套](playbooks/starter/README.md) | Wi-Fi 连着却打不开网页、DNS、打印机、地址冲突、夜间监控掉线等 |
| [疑难与间歇故障 · 24 套](playbooks/advanced/README.md) | 电梯一启动就丢包、云台一转就重启、5 GHz 偶发断线、双网卡抢路由等 |
| 内置示例参考 | [摄像头](playbooks/01-camera.netpulse-playbook.json)、[办公室](playbooks/02-office.netpulse-playbook.json)、[机柜](playbooks/03-cabinet.netpulse-playbook.json) |

[下载 36 套合集 ZIP](https://github.com/Hua-Xi/NetPulse/raw/main/community-playbooks/downloads/NetPulse-Playbooks-36.zip)

## 导入与使用

- **Android 1.2.4** · 打开「工具与交接 → 传文件与 SOP → 分支排障树」，点「批量导入 JSON / ZIP」，直接选择合集。
- **Windows 1.0.3** · 解压后，进入「运维工具箱 → 排障剧本 → 导入社区剧本」，选择单个 `.netpulse-playbook.json` 文件。
- **只试一套** · 打开上方分类，点击剧本，再在 GitHub 文件页点下载。现场运行时按提示选择网卡，填写实际 IP、服务域名和端口。格式已经过两端解析校验，诊断结论仍需用现场数据核对。

## 共同编辑

1. Fork 仓库。可以用 NetPulse 的排障树编辑器修改剧本，再导出 `.netpulse-playbook.json`。
2. 将 JSON 放进相应目录，提交 Pull Request，写明故障现象、适用条件和实际验证过的分支。
3. 用示例替换客户地址、设备序列号和其他现场信息。剧本使用 `netpulse.playbook/2`，新节点要有从起点出发的路径。

剧本采用 [GPL-3.0-only](LICENSE)。
