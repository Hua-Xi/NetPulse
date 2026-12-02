package switchcli

import (
	"errors"
	"regexp"
	"strings"
)

// Detect uses device banners or version output. Generic prompts alone do not identify a vendor.
func Detect(sample string) string {
	t := strings.ToLower(sample)
	switch {
	case strings.Contains(t, "comware") || strings.Contains(t, "h3c"):
		if strings.Contains(t, "version 7.") {
			return "h3c-v7"
		}
		if strings.Contains(t, "version 5.") {
			return "h3c-v5"
		}
		return "h3c"
	case strings.Contains(t, "huawei") || strings.Contains(t, "versatile routing platform"):
		return "huawei"
	case strings.Contains(t, "cisco ios") || strings.Contains(t, "cisco nexus"):
		return "cisco"
	case strings.Contains(t, "ruijie") || strings.Contains(t, "rgos"):
		return "ruijie"
	case strings.Contains(t, "tp-link") || strings.Contains(t, "tp-link technologies"):
		return "tplink"
	case strings.Contains(t, "zxr10") || strings.Contains(t, "zte corporation"):
		return "zte"
	}
	return ""
}

var ethernetName = regexp.MustCompile(`(?i)^(?:gi(?:gabit)?e?(?:thernet)?|ge|fa(?:stethernet)?|eth(?:ernet)?|te(?:ngigabitethernet)?|xge)[ ]?[0-9]{1,3}(?:/[0-9]{1,3}){0,3}$`)

func planTDR(vendor, port, sample string) (response, error) {
	port = strings.TrimSpace(port)
	if !ethernetName.MatchString(port) {
		return response{}, errors.New("请填写单个电口名称，例如 GigabitEthernet1/0/1")
	}
	switch vendor {
	case "cisco":
		return response{Command: "test cable-diagnostics tdr interface " + port, Result: "show cable-diagnostics tdr interface " + port}, nil
	case "huawei", "h3c", "h3c-v5", "h3c-v7":
		// virtual-cable-test acts on the current port. Refuse a stale or different view.
		lines := strings.Split(strings.TrimSpace(sample), "\n")
		prompt := strings.ToLower(strings.TrimSpace(lines[len(lines)-1]))
		short := strings.ToLower(strings.ReplaceAll(port, " ", ""))
		if !strings.HasPrefix(prompt, "[") || !strings.HasSuffix(prompt, "-"+short+"]") {
			return response{}, errors.New("请先进入目标电口的 interface 视图，按提示符填写完整端口名后再测距")
		}
		return response{Command: "virtual-cable-test"}, nil
	default:
		return response{}, errors.New("此系列的 TDR 命令因机型而异，请按离线手册和设备帮助核对")
	}
}
