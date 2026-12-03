package discovery

import (
	"regexp"
	"strings"
)

// Classify only explicit hardware/device-type fields. An ONVIF response, a
// vendor, a user-assigned name or a common open port does not establish a role.
var recorderModel = regexp.MustCompile(`^(?:(?:DHI-|DH-)?NVR(?:[-_ ]|[0-9]|$)|(?:DS-[789]|IDS-7)[0-9]{3})`)
var cameraModel = regexp.MustCompile(`^(?:(?:DHI-|DH-)?IPC(?:[-_ ]|[0-9]|$)|DS-2CD[0-9])`)

var hikvisionKinds = []struct {
	prefixes []string
	label    string
}{
	{[]string{"DS-K1T", "DS-K1A"}, "人脸/门禁一体机"},
	{[]string{"DS-K2"}, "门禁控制器"},
	{[]string{"DS-KV", "DS-KH", "DS-KD"}, "可视对讲"},
	{[]string{"DS-2DE", "DS-2DF", "DS-2DC"}, "球机"},
	{[]string{"DS-2TD"}, "热成像"},
	{[]string{"DS-2XE", "DS-2XC"}, "防爆摄像机"},
}

func advertisedKind(model string) string {
	s := strings.ToUpper(strings.TrimSpace(model))
	switch s {
	case "SWITCH", "ETHERNET SWITCH", "MANAGED SWITCH", "交换机":
		return "交换机"
	case "NETWORK VIDEO RECORDER", "录像机", "硬盘录像机", "网络录像机":
		return "录像机"
	case "IP CAMERA", "NETWORK CAMERA", "摄像头", "摄像机":
		return "摄像机"
	}
	for _, kind := range hikvisionKinds {
		for _, prefix := range kind.prefixes {
			if strings.HasPrefix(s, prefix) {
				return kind.label
			}
		}
	}
	switch {
	case recorderModel.MatchString(s):
		return "录像机"
	case cameraModel.MatchString(s):
		return "摄像机"
	}
	return ""
}
