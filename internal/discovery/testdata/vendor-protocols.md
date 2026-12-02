# 摄像机发现样本

三个响应文件均由测试生成。IP、MAC、序列号均为示例值。UDP 回环测试核对请求的操作、目的端口、响应字段、重复响应以及损坏报文。

| 协议 | 请求和字段依据 | 适用范围 |
|---|---|---|
| TP-LINK TDP v2 | [python-kasa 0.5.4 的只读广播字节](https://github.com/python-kasa/python-kasa/blob/0.5.4/kasa/discover.py)，[C100 固件响应中的公开字段](https://github.com/python-kasa/python-kasa/blob/master/tests/fixtures/smartcam/C100_4.0_1.3.14.json) | 识别返回 TDP v2 JSON 的摄像机和录像机。水星 MIPC、MNVR 系列按回包型号区分；具体固件的 TDP 兼容性仍需实机验证。 |
| 宇视 | [NetDEVSDK Linux V2.3 示例与发现组件](https://github.com/unvsdksupport/NETDEVSDK_Linux64/tree/378cc7b1b352b6ae16c820cd70c2b4997fd4d47d)，[一次实机公布的 WS-Discovery 扩展字段](https://brownfinesecurity.com/blog/uniview-camera-network-services) | UDP 3702 广播发送 UniviewProbe，标准 ONVIF 仍走组播。读取设备公布的型号、版本、序列号、MAC 和管理端点。 |
| 雄迈 DVRIP/Sofia | [IPSEARCH 请求和响应编号](https://github.com/KostasEreksonas/DVRIP_Sofia_reference_codes)，[UDP 34569 实测发现报文](https://forum.videon.spb.ru/viewtopic.php?p=82618) | 读取 NetWork.NetCommon 字段，包括小端十六进制 IPv4 地址。缺失的型号、固件及序列号在表内留空。 |
