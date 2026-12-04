// Package scanner verifies a selected service and analyzes existing inventory reports.
package scanner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"netpulse/data"
	"netpulse/internal/diag"
	"netpulse/internal/discovery"
	"strconv"
	"strings"
	"time"
)

const MaxBytes = 6 << 20

type Endpoint struct {
	Target    string `json:"target"`
	Port      int    `json:"port"`
	Protocol  string `json:"protocol"`
	TimeoutMS int    `json:"timeoutMs"`
}
type Engine interface {
	Check(context.Context, Endpoint) (Report, error)
}
type Evidence struct {
	ID     string `json:"id" xml:"id,attr"`
	Output string `json:"output" xml:"output,attr"`
}
type Hop struct {
	TTL int    `json:"ttl" xml:"ttl,attr"`
	IP  string `json:"ip" xml:"ipaddr,attr"`
	RTT string `json:"rtt" xml:"rtt,attr,omitempty"`
}
type Service struct {
	Version  string     `json:"version,omitempty"`
	Evidence []Evidence `json:"evidence,omitempty"`
	Port     int        `json:"port"`
	Protocol string     `json:"protocol"`
	State    string     `json:"state"`
	Reason   string     `json:"reason"`
	Name     string     `json:"name"`
	Product  string     `json:"product,omitempty"`
	Title    string     `json:"title,omitempty"`
	Issuer   string     `json:"issuer,omitempty"`
	CertDays *int       `json:"certDays,omitempty"`
	Note     string     `json:"note"`
	Risk     string     `json:"risk,omitempty"`
}
type PortGroup struct {
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Protocol string `json:"protocol"`
	Ports    string `json:"ports"`
	Count    int    `json:"count"`
}
type Host struct {
	Model            string             `json:"model"`
	Serial           string             `json:"serial"`
	CameraIdentities []discovery.Device `json:"cameraIdentities,omitempty"`
	CameraConflict   bool               `json:"cameraConflict,omitempty"`
	Camera           *discovery.Device  `json:"camera,omitempty"`
	Evidence         []Evidence         `json:"evidence,omitempty"`
	Route            []Hop              `json:"route,omitempty"`
	Groups           []PortGroup        `json:"groups,omitempty"`
	Discovery        string             `json:"discovery,omitempty"`
	Address          string             `json:"address"`
	Name             string             `json:"name,omitempty"`
	MAC              string             `json:"mac"`
	Vendor           string             `json:"vendor"`
	OS               string             `json:"os,omitempty"`
	Kind             string             `json:"kind"`
	State            string             `json:"state"`
	Services         []Service          `json:"services"`
}
type Report struct {
	ArrivalScope   string               `json:"arrivalScope,omitempty"`
	ArrivalRows    []discovery.Identity `json:"arrivalRows,omitempty"`
	NetworkKey     string               `json:"networkKey,omitempty"`
	Scope          string               `json:"scope,omitempty"`
	ElapsedSeconds float64              `json:"elapsedSeconds"`
	ObservedAt     string               `json:"observedAt,omitempty"`
	ID             string               `json:"id"`
	Time           string               `json:"time"`
	Source         string               `json:"source"`
	Hosts          []Host               `json:"hosts"`
}

func newReport(source string) (Report, error) {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Report{}, err
	}
	return Report{ID: hex.EncodeToString(id[:]), Time: time.Now().UTC().Format(time.RFC3339Nano), Source: source, Hosts: []Host{}}, nil
}

type entry struct {
	Port                 int
	Name, Protocol, Risk string
}

var ports = func() map[string]entry {
	var file struct{ Ports []entry }
	if err := json.Unmarshal(data.Ports, &file); err != nil {
		panic(err)
	}
	m := map[string]entry{}
	for _, e := range file.Ports {
		for _, proto := range strings.Split(e.Protocol, "/") {
			m[proto+strconv.Itoa(e.Port)] = e
		}
	}
	return m
}()

func enrich(h *Host) {
	if h.Vendor == "" && h.MAC != "" {
		h.Vendor = diag.LookupVendor(h.MAC)
	}
	evidence := strings.ToLower(h.OS + " " + h.Vendor)
	var videoPort, managementPort, printPort bool
	var observed strings.Builder
	observed.WriteString(strings.ToLower(h.OS))
	for i := range h.Services {
		s := &h.Services[i]
		e := ports[s.Protocol+strconv.Itoa(s.Port)]
		s.Note = e.Name
		s.Risk = e.Risk
		if s.State == "open" {
			videoPort = videoPort || (s.Protocol == "tcp" && s.Port == 554)
			managementPort = managementPort || (s.Protocol == "tcp" && s.Port == 22) || (s.Protocol == "udp" && s.Port == 161 && s.Name == "snmp")
			printPort = printPort || (s.Protocol == "tcp" && (s.Port == 631 || s.Port == 9100 || s.Port == 515))
			observed.WriteByte(32)
			observed.WriteString(strings.ToLower(s.Product + " " + s.Title + " " + s.Name))
		}
	}
	details := observed.String()
	evidence += " " + details
	switch {
	case anyOf(details, "printer", "jetdirect", "打印机", "ipp printing") || printPort && anyOf(evidence, "hewlett", "hp inc", "brother", "epson", "canon", "lexmark", "打印"):
		h.Kind = "打印机"
	case anyOf(evidence, "hikvision", "海康", "dahua", "大华", "uniview", "宇视") && (videoPort || anyOf(details, "camera", "nvr", "dvr", "rtsp", "摄像", "录像")):
		h.Kind = "摄像头 / 录像机"
	case anyOf(evidence, "huawei", "h3c", "cisco", "ruijie", "华为", "华三", "锐捷", "思科") && anyOf(details, "switch", "catalyst", "comware", "交换机"):
		h.Kind = "交换机"
	case managementPort && anyOf(evidence, "huawei", "h3c", "cisco", "ruijie", "华为", "华三", "锐捷", "思科"):
		h.Kind = "网络设备"
	case anyOf(details, "windows", "microsoft-iis"):
		h.Kind = "Windows 主机"
	case anyOf(details, "linux", "ubuntu", "debian"):
		h.Kind = "Linux 主机"
	default:
		h.Kind = ""
	}
}
func anyOf(s string, patterns ...string) bool {
	for _, p := range patterns {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}
func validName(s string) bool {
	if len(s) == 0 || len(s) > 253 {
		return false
	}
	for _, l := range strings.Split(strings.TrimSuffix(s, "."), ".") {
		if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, r := range l {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-') {
				return false
			}
		}
	}
	return true
}
func (c Endpoint) Normalize() (Endpoint, error) {
	c.Target = strings.TrimSpace(c.Target)
	if a, err := netip.ParseAddr(c.Target); err == nil {
		if a.IsUnspecified() || a.IsMulticast() || a == netip.MustParseAddr("255.255.255.255") {
			return c, errors.New("请选择单个服务地址")
		}
	} else if !validName(c.Target) || strings.Trim(c.Target, "0123456789.") == "" || strings.Contains(c.Target, "-") && looksRange(c.Target) {
		return c, errors.New("实时核验请填写单个 IP 或主机名")
	}
	if c.Port < 1 || c.Port > 65535 {
		return c, errors.New("须明确指定一个 1–65535 的服务端口")
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 1500
	}
	if c.TimeoutMS < 100 || c.TimeoutMS > 5000 {
		return c, errors.New("超时范围为 100–5000 毫秒")
	}
	if c.Protocol == "" {
		c.Protocol = "tcp"
	}
	switch c.Protocol {
	case "tcp", "http", "https", "dns":
	default:
		return c, errors.New("未知服务协议")
	}
	return c, nil
}
func looksRange(s string) bool {
	left, right, ok := strings.Cut(s, "-")
	if !ok {
		return false
	}
	_, e := netip.ParseAddr(left)
	if e != nil {
		return false
	}
	_, n := strconv.Atoi(right)
	_, a := netip.ParseAddr(right)
	return n == nil || a == nil
}
