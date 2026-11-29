# 本地离线知识库

所有文件随源码与程序目录一起发布，程序运行时不访问 CDN、IEEE 或第三方接口。

- `glossary_zh.json`：参数、指标与常见协议的中文解释。
- `ports_zh.json`：常见端口的惯常用途；端口用途不是设备身份或漏洞结论。
- `oui.csv`：53 条 IEEE MA-L 前缀样本，覆盖华为、华三、思科、锐捷、海康、大华、宇视、TP-Link、Dell、Intel 与 VMware。**这是样本库，不是完整厂商数据库。** 未命中的前缀显示未知，本地管理/随机 MAC 不推断厂商。
- `mibs/README.md`：后续 SNMP 模块的离线模板位置。

OUI 原始来源：IEEE Registration Authority 的 [MA-L CSV](https://standards-oui.ieee.org/oui/oui.csv)，获取日期 2026-11-28。CSV 保留登记机构的原始英文名称。数据不保证反映设备实际品牌、型号、所有权或真伪。

更新 OUI 时使用 UTF-8 CSV，表头固定为 `prefix,vendor`，前缀为六位十六进制；例如 `005056,"VMware, Inc."`。后端 `diag.LoadOUI` 验证成功后才替换当前表，损坏文件不会使内置样本失效。
