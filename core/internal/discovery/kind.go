package discovery

import (
	"regexp"
	"strings"
)

// Classify only explicit hardware/device-type fields. An ONVIF response, a
// vendor, a user-assigned name or a common open port does not establish a role.
var recorderModel = regexp.MustCompile(`^(?:(?:DHI-|DH-)?NVR(?:[-_ ]|[0-9]|$)|DS-(?:7[67]|9[6])[0-9]{2}NI)`)
var cameraModel = regexp.MustCompile(`^(?:(?:DHI-|DH-)?IPC(?:[-_ ]|[0-9]|$)|DS-2CD[0-9])`)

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
	switch {
	case recorderModel.MatchString(s):
		return "录像机"
	case cameraModel.MatchString(s):
		return "摄像机"
	}
	return ""
}
