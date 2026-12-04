// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"net/netip"
	"slices"
	"sort"
	"strings"
)

type Sight struct {
	Device ObservedDevice `json:"device"`
	At     string         `json:"at"`
}
type Mount struct {
	NVR     string `json:"nvr"`
	Channel string `json:"channel"`
}
type Repeated struct {
	IP     string  `json:"ip"`
	Mounts []Mount `json:"mounts"`
}
type Reconciliation struct {
	Repeated []Repeated       `json:"repeated"`
	Unlisted []ObservedDevice `json:"unlisted"`
	Missing  []Sight          `json:"missing"`
	Covered  bool             `json:"covered"`
}

func cameraKind(raw string) bool {
	kind := strings.ToLower(strings.TrimSpace(raw))
	for _, excluded := range []string{"录像", "nvr", "dvr", "windows", "电脑", "主机", "手机", "打印", "交换", "路由", "网关", "nas", "未识别"} {
		if strings.Contains(kind, excluded) {
			return false
		}
	}
	for _, camera := range []string{"摄像", "ipc", "枪机", "球机", "门禁", "人脸", "camera", "可视对讲"} {
		if strings.Contains(kind, camera) {
			return true
		}
	}
	return false
}

func cameraEvidence(d ObservedDevice) bool {
	return PrivateIP(d.IP) && !d.Conflict && cameraKind(d.Kind) &&
		!slices.Contains(d.Open, 445) && !slices.Contains(d.Open, 3389) && !slices.Contains(d.Open, 9100)
}

func reconcile(scope netip.Prefix, observed []ObservedDevice, recorders []Recorder, previous []Sight) Reconciliation {
	out := Reconciliation{Repeated: []Repeated{}, Unlisted: []ObservedDevice{}, Missing: []Sight{}}
	mounts := map[string][]Mount{}
	online := map[string]bool{}
	for _, r := range recorders {
		if r.Error != "" {
			continue
		}
		for _, channel := range r.Streams.Streams {
			if !PrivateIP(channel.IP) || channel.ID == "" || channel.IP == r.IP {
				continue
			}
			pos := Mount{r.IP, channel.ID}
			if !slices.Contains(mounts[channel.IP], pos) {
				mounts[channel.IP] = append(mounts[channel.IP], pos)
			}
			if slices.Contains(r.OnlineChannels, channel.ID) {
				online[channel.IP] = true
			}
		}
	}
	out.Covered = len(mounts) > 0
	for ip, refs := range mounts {
		if len(refs) > 1 {
			out.Repeated = append(out.Repeated, Repeated{ip, refs})
		}
	}
	sort.Slice(out.Repeated, func(i, j int) bool { return out.Repeated[i].IP < out.Repeated[j].IP })
	seen := map[string]bool{}
	for _, d := range observed {
		if !seen[d.IP] && out.Covered && cameraEvidence(d) && len(mounts[d.IP]) == 0 {
			out.Unlisted = append(out.Unlisted, d)
		}
		seen[d.IP] = true
	}
	for _, old := range previous {
		d := old.Device
		ip, err := netip.ParseAddr(d.IP)
		if err == nil && scope.Contains(ip) && cameraEvidence(d) && !seen[d.IP] && !online[d.IP] {
			out.Missing = append(out.Missing, old)
			seen[d.IP] = true
		}
	}
	return out
}
