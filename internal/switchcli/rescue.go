package switchcli

import "errors"

type RescueGuide struct {
	Vendor        string   `json:"vendor"`
	Warning       string   `json:"warning"`
	Steps         []string `json:"steps"`
	SupportURL    string   `json:"supportUrl"`
	BackupCommand string   `json:"backupCommand"`
}

func Rescue(vendor string) (RescueGuide, error) {
	type access struct{ support, stage string }
	pages := map[string]access{
		"huawei": {"https://support.huawei.com/enterprise/zh/", "按完整型号和 VRP 版本找“密码恢复”维护文档，核对 BootROM 或 BootLoad 菜单版本。"},
		"h3c":    {"https://www.h3c.com/cn/Service/", "按完整型号和 Comware V5/V7 选维护手册，核对设备的 BootWare 版本。"},
		"ruijie": {"https://www.ruijie.com.cn/fw/", "报完整 RG 型号和 RGOS 版本，向官方服务确认本机是否支持保留启动配置的恢复方式。"},
		"cisco":  {"https://www.cisco.com/c/en/us/support/index.html", "按 Catalyst 型号和 IOS/IOS XE 版本确认官方恢复流程。有些设备禁用了密码恢复，继续可能清除配置。"},
	}
	p, ok := pages[vendor]
	if !ok {
		return RescueGuide{}, errors.New("请选择华为、华三、锐捷或 Cisco")
	}
	backup := templates[vendor][5]
	return RescueGuide{vendor, "重启会中断业务。严禁选择清空配置、恢复出厂或格式化；遇到清配置提示立即停手。", []string{
		"记录型号、序列号和系统版本。先找最近一次配置备份，跟现场负责人约好停机时间。",
		p.stage, "通过官方支持核验设备归属，确认当前型号有保留配置的恢复流程后，在厂家指导下操作。",
		"用恢复后的授权账号正常登录。点运行配置备份，核对上联、管理地址和 VLAN，备份文件单独保管。",
		"从另一个终端验证能登录，确认上联和下联业务恢复，再按现场变更流程保存。"}, p.support, backup}, nil
}
