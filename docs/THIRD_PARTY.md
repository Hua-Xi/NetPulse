# 第三方依赖与官方参考

本源码的直接依赖均在 `go.mod/go.sum` 和 `frontend/package-lock.json` 锁定。源码包不包含 Go/Node 工具链或 node_modules。首次还原依赖需要网络；运行时静态资源已经内嵌。依赖仍受其各自许可证约束。

| 依赖 | 版本/来源 | 许可证 |
| --- | --- | --- |
| Wails | v2.10.2 — https://github.com/wailsapp/wails | MIT |
| modernc.org/sqlite | v1.34.5 — https://pkg.go.dev/modernc.org/sqlite | BSD-3-Clause；SQLite 公共领域 |
| golang.org/x/sys | go.mod 锁定 — https://pkg.go.dev/golang.org/x/sys | BSD-3-Clause |
| React / React DOM | package-lock.json — https://github.com/facebook/react | MIT |
| Vite / TypeScript | package-lock.json — https://vite.dev / https://www.typescriptlang.org | MIT / Apache-2.0 |
| @mlightcad/libredwg-web | 0.9.5 · [项目源码](https://github.com/mlightcad/libredwg-web) | GPL-3.0 |

实现核对资料：

- Wails v2：https://v2.wails.io/docs/reference/options/ 、https://v2.wails.io/docs/reference/cli/
- ICMPv4：https://learn.microsoft.com/en-us/windows/win32/api/icmpapi/nf-icmpapi-icmpsendecho2ex
- ICMPv6：https://learn.microsoft.com/en-us/windows/win32/api/icmpapi/nf-icmpapi-icmp6sendecho2
- 64 位选项：https://learn.microsoft.com/en-us/windows/win32/api/ipexport/ns-ipexport-ip_option_information32
- 网卡与网关：https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getadaptersaddresses
- ARP 缓存：https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getipnettable
- 高精度计时：https://learn.microsoft.com/en-us/windows/win32/api/profileapi/nf-profileapi-queryperformancecounter
- OUI 来源：https://standards-oui.ieee.org/oui/oui.csv （仅摘取常见前缀，不声称完整覆盖）

以上链接只用于开发参考，软件运行时不访问这些页面。

手机遥控的二维码由 qrcode-generator 1.4.4 在本机生成，使用 MIT 许可证，见 frontend/licenses/qrcode-generator.txt。

原厂找回材料工作台采用 gozxing v0.1.1 在本机验证截图的二维码，Go 移植采用 MIT，上游 ZXing 采用 Apache-2.0，两份许可证随源码分发。[项目](https://github.com/makiuchi-d/gozxing) · [许可证全文](../frontend/licenses/gozxing.txt)
