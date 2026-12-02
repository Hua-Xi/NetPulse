package auditlog

// RescueKind accepts only fixed action names. Host mappings and IP addresses never enter the log.
func RescueKind(action string) (string, bool) {
	kind := "netcard-" + action
	_, ok := kinds[kind]
	return kind, ok
}

func init() {
	for action, label := range map[string]string{
		"release": "释放 DHCP 租约", "renew": "更新 DHCP 租约", "flushDNS": "刷新本机 DNS 缓存", "clearARP": "清空网卡动态 ARP", "netbios": "刷新 NetBIOS 名称缓存",
		"disable": "禁用网卡", "enable": "启用网卡", "winsock": "重置 Winsock", "tcpip": "重置 TCP/IP 栈",
		"aliasAdd": "添加临时辅助 IP", "aliasRemove": "移除临时辅助 IP", "aliasClear": "清理临时辅助 IP", "routeAdd": "添加 IPv4 静态路由", "routeRemove": "删除 IPv4 静态路由",
		"hostsAdd": "添加 hosts 条目", "hostsRemove": "删除 hosts 条目", "hostsToggle": "切换 hosts 条目", "hostsRestore": "还原 hosts 备份",
		"private": "切换专用网络", "public": "切换公用网络", "firewallAdd": "放行本地排障端口", "firewallRemove": "撤销排障放行规则", "powerOff": "关闭网卡省电",
	} {
		kinds["netcard-"+action] = label
	}
}
