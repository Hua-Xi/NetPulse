package envcheck

import (
	"bytes"
	"encoding/binary"
	"errors"

	"net"
	"strings"
)

// Link describes the adapter Windows would use for the public DNS check.
type Link struct {
	Name     string   `json:"name"`
	Index    int      `json:"index"`
	Gateway  string   `json:"gateway"`
	DNS      []string `json:"dns"`
	Speed    float64  `json:"speed"`
	Wireless bool     `json:"wireless"`
	WiFi     *WiFi    `json:"wifi,omitempty"`
	Note     string   `json:"note,omitempty"`
}
type WiFi struct {
	SSID   string `json:"ssid"`
	Band   string `json:"band"`
	Signal uint32 `json:"signal"`
}

func (w WiFi) Advice(jitter float64) string {
	switch {
	case w.Signal < 50:
		return "无线信号不到一半，先靠近 AP 或换个位置复测。"
	case w.Band == "2.4 GHz" && jitter >= 20:
		return "2.4 GHz 无线的网关抖动较大，可换到 5 GHz 或用网线再测。"
	}
	return ""
}
func ActiveLink() (Link, error) {
	nics, err := net.Interfaces()
	if err != nil {
		return Link{}, err
	}
	adapters := make([]Adapter, 0, len(nics))
	for _, n := range nics {
		if n.Flags&net.FlagUp != 0 && n.Flags&net.FlagLoopback == 0 {
			adapters = append(adapters, Adapter{Name: n.Name, Index: n.Index, Up: true})
		}
	}
	if err = enrichInterfaces(adapters); err != nil {
		return Link{}, err
	}
	preferred := bestInterface()
	for _, a := range adapters {
		if preferred > 0 && preferred != a.Index {
			continue
		}
		gateway := ""
		for _, g := range a.Gateways {
			if net.ParseIP(g).To4() != nil {
				gateway = g
				break
			}
		}
		if gateway == "" && preferred == 0 {
			continue
		}
		l := Link{Name: a.Name, Index: a.Index, Gateway: gateway, DNS: a.DNS, Speed: a.LinkSpeedMbps, Wireless: a.Wireless}
		if a.Wireless {
			w, e := readWiFi(a.guid)
			if e == nil {
				l.WiFi = &w
			} else {
				l.Note = "未能读取 WLAN 连接信息，请检查 Windows 位置权限或无线服务。"
			}
		}
		return l, nil
	}
	return Link{}, errors.New("没有找到启用的出口网卡，请检查网线、Wi-Fi 或默认路由")
}

var le = binary.LittleEndian

// wlanapi.h WLAN_CONNECTION_ATTRIBUTES, DWORD-aligned, no pointer members.
func connectionInfo(raw []byte) (WiFi, []byte, error) {
	const association = 520
	if len(raw) < 580 || le.Uint32(raw[:4]) != 1 {
		return WiFi{}, nil, errors.New("无线接口未连接")
	}
	length := le.Uint32(raw[association:])
	quality := le.Uint32(raw[576:])
	if length > 32 || quality > 100 {
		return WiFi{}, nil, errors.New("无线驱动返回的数据无效")
	}
	return WiFi{SSID: strings.ToValidUTF8(string(raw[association+4:association+4+int(length)]), "�"), Signal: quality}, append([]byte(nil), raw[560:566]...), nil
}

// WLAN_BSS_LIST uses fixed 360-byte entries, followed by variable-length IEs.
// Match the associated BSSID: identical SSIDs can advertise on different bands.
func bandFromBSS(raw, bssid []byte) string {
	const entry = 360
	if len(raw) < 8 || len(bssid) != 6 {
		return ""
	}
	size := uint64(le.Uint32(raw))
	count := uint64(le.Uint32(raw[4:]))
	if size > uint64(len(raw)) || size < 8+entry*count {
		return ""
	}
	for i := uint64(0); i < count; i++ {
		v := raw[8+i*entry:]
		if !bytes.Equal(v[40:46], bssid) {
			continue
		}
		f := le.Uint32(v[92:])
		switch {
		case f >= 2400000 && f <= 2500000:
			return "2.4 GHz"
		case f >= 4900000 && f < 5925000:
			return "5 GHz"
		case f >= 5925000 && f <= 7125000:
			return "6 GHz"
		}
	}
	return ""
}

type ProxyState struct {
	Manual, PAC, AutoDetect, SavedDisabled bool
	Address                                string `json:"address,omitempty"`
}

func proxyState(flags uint32, saved bool) ProxyState {
	return ProxyState{Manual: flags&2 != 0, PAC: flags&4 != 0, AutoDetect: flags&8 != 0, SavedDisabled: flags&2 == 0 && saved}
}
func (p ProxyState) Summary() string {
	var items []string
	if p.Manual {
		items = append(items, "已开启系统代理（若正在使用代理软件属正常）")
	} else if p.SavedDisabled {
		items = append(items, "留有已停用的手动代理配置")
	}
	if p.Manual && p.Address != "" {
		items = append(items, "代理地址 "+p.Address)
	}
	if p.PAC {
		items = append(items, "PAC 自动配置已启用")
	}
	if p.AutoDetect {
		items = append(items, "自动检测已启用")
	}
	if len(items) == 0 {
		return "系统代理未开启"
	}
	return strings.Join(items, "；")
}
