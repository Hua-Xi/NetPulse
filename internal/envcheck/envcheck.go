// Package envcheck performs read-only environment discovery. Optional drivers
// never gate the basic probe engines and no installation or elevation occurs.
package envcheck

import (
	"fmt"
	"net"
	"os"

	"runtime"
	"sort"
	"time"
)

type Adapter struct {
	DNS              []string `json:"dns,omitempty"`
	Wireless         bool     `json:"wireless,omitempty"`
	guid             string
	Name             string   `json:"name"`
	Index            int      `json:"index"`
	Addresses        []string `json:"addresses"`
	MAC              string   `json:"mac"`
	MTU              int      `json:"mtu"`
	Up               bool     `json:"up"`
	Gateways         []string `json:"gateways"`
	LinkSpeedMbps    float64  `json:"linkSpeedMbps"`
	ReceiveSpeedMbps float64  `json:"receiveSpeedMbps"`
}

type CheckResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type Capabilities struct {
	ICMP bool `json:"icmp"`
	Ping bool `json:"ping"`
	TCP  bool `json:"tcp"`
	HTTP bool `json:"http"`
	MTR  bool `json:"mtr"`
}

type Report struct {
	WiFi         *WiFi         `json:"wifi"`
	Proxy        *ProxyState   `json:"proxy"`
	OS           string        `json:"os"`
	Arch         string        `json:"arch"`
	Admin        bool          `json:"admin"`
	Hostname     string        `json:"hostname"`
	GoVersion    string        `json:"goVersion"`
	CheckedAt    string        `json:"checkedAt"`
	Interfaces   []Adapter     `json:"interfaces"`
	Checks       []CheckResult `json:"checks"`
	Capabilities Capabilities  `json:"capabilities"`
	DataDir      string        `json:"dataDir"`
}

type platformInfo struct {
	admin, icmp bool
	checks      []CheckResult
}

// Check reads the running process and OS state, without modifying network
// adapters or using external network services. A capability means the required
// local API exists, not that a remote target is guaranteed to answer.
func Check(dataDir string) Report {
	p := inspectPlatform()
	host, _ := os.Hostname()
	r := Report{OS: runtime.GOOS, Arch: runtime.GOARCH, Admin: p.admin,
		Hostname: host, GoVersion: runtime.Version(), CheckedAt: time.Now().Format(time.RFC3339Nano),
		Interfaces: []Adapter{}, Checks: p.checks, DataDir: dataDir,
		Capabilities: Capabilities{ICMP: p.icmp, Ping: true, TCP: true, HTTP: true, MTR: p.icmp}}
	interfaces, err := net.Interfaces()
	if err != nil {
		r.Checks = append(r.Checks, CheckResult{"网卡枚举", "warn", "无法读取本机网卡：" + err.Error()})
	} else {
		sort.Slice(interfaces, func(i, j int) bool { return interfaces[i].Index < interfaces[j].Index })
		for _, n := range interfaces {
			item := Adapter{Name: n.Name, Index: n.Index, Addresses: []string{}, Gateways: []string{}, MAC: n.HardwareAddr.String(), MTU: n.MTU, Up: n.Flags&net.FlagUp != 0}
			addresses, e := n.Addrs()
			if e != nil {
				r.Checks = append(r.Checks, CheckResult{"网卡地址", "warn", n.Name + "：" + e.Error()})
			}
			for _, a := range addresses {
				item.Addresses = append(item.Addresses, a.String())
			}
			r.Interfaces = append(r.Interfaces, item)
		}
		if err := enrichInterfaces(r.Interfaces); err != nil {
			r.Checks = append(r.Checks, CheckResult{"网关与链路速率", "warn", "无法读取部分扩展信息：" + err.Error() + "；0 表示未知速率"})
		}
		r.Checks = append(r.Checks, CheckResult{"网卡枚举", "ok", fmt.Sprintf("发现 %d 张网卡；包含虚拟网卡与回环接口", len(r.Interfaces))})
	}
	if path, e := NmapPath(); e == nil {
		r.Checks = append(r.Checks, CheckResult{"Nmap（可选）", "info", "发现可执行文件：" + path + ""})
	} else {
		r.Checks = append(r.Checks, CheckResult{"Nmap（可选）", "info", "未发现 Nmap；不影响 Ping、MTR、TCP 或 HTTP 探测"})
	}
	if dataDir == "" {
		r.Checks = append(r.Checks, CheckResult{"数据目录", "warn", "尚未配置持久化目录"})
	} else if info, e := os.Stat(dataDir); e != nil {
		r.Checks = append(r.Checks, CheckResult{"数据目录", "warn", "目录尚不存在或无法访问；存储初始化时创建：" + dataDir})
	} else if !info.IsDir() {
		r.Checks = append(r.Checks, CheckResult{"数据目录", "warn", "配置路径不是目录：" + dataDir})
	} else {
		r.Checks = append(r.Checks, CheckResult{"数据目录", "ok", dataDir + "（写入权限由 SQLite 初始化结果确认）"})
	}
	if link, e := ActiveLink(); e == nil {
		r.WiFi = link.WiFi
	}
	if p, e := ReadProxy(); e == nil {
		r.Proxy = &p
	}
	return r
}

// Gateways reads only interface properties. A zero index includes all local adapters.
func Gateways(index int) map[string]bool {
	out := map[string]bool{}
	ifs, err := net.Interfaces()
	if err != nil {
		return out
	}
	var adapters []Adapter
	for _, n := range ifs {
		if index == 0 || n.Index == index {
			adapters = append(adapters, Adapter{Name: n.Name, Index: n.Index})
		}
	}
	_ = enrichInterfaces(adapters)
	for _, n := range adapters {
		for _, ip := range n.Gateways {
			out[ip] = true
		}
	}
	return out
}
