package selfcheck

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

//go:embed check.ps1
var Script []byte

const Limit = 65536

type Probe struct {
	State string `json:"state"`
	MS    int    `json:"ms"`
}
type Report struct {
	Schema    string `json:"schema"`
	CheckedAt string `json:"checkedAt"`
	Adapters  int    `json:"adapters"`
	Signal    int    `json:"wifiSignal"`
	Proxy     string `json:"proxy"`
	Routes    int    `json:"routes"`
	Default   int    `json:"defaultRoutes"`
	Gateway   Probe  `json:"gateway"`
	DNS       Probe  `json:"dns"`
	Internet  Probe  `json:"internet"`
}

func Parse(b []byte) (Report, error) {
	var r Report
	bad := errors.New("这不是完整的网脉自检报告，或报告超过 64 KB")
	if len(b) > Limit {
		return r, bad
	}
	b = bytes.TrimPrefix(b, []byte{239, 187, 191})
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF {
		return r, bad
	}
	var fields map[string]json.RawMessage
	json.Unmarshal(b, &fields)
	if len(fields) != 10 {
		return r, bad
	}
	for _, v := range fields {
		if string(v) == "null" {
			return r, bad
		}
	}
	for _, k := range []string{"gateway", "dns", "internet"} {
		var probe map[string]json.RawMessage
		if json.Unmarshal(fields[k], &probe) != nil || len(probe) != 2 || len(probe["ms"]) == 0 || string(probe["ms"]) == "null" {
			return r, bad
		}
	}
	_, e := time.Parse(time.RFC3339Nano, r.CheckedAt)
	if e != nil || r.Schema != "netpulse.selfcheck/1" || r.Adapters < -1 || r.Adapters > 4096 || r.Signal < -1 || r.Signal > 100 || r.Routes < -1 || r.Routes > 1000000 || r.Default < -1 || r.Default > r.Routes || (r.Proxy != "on" && r.Proxy != "off" && r.Proxy != "unknown") {
		return r, bad
	}
	for _, p := range []Probe{r.Gateway, r.DNS, r.Internet} {
		if !((p.State == "ok" && p.MS >= 0 && p.MS <= 10000) || ((p.State == "fail" || p.State == "unknown") && p.MS == -1)) {
			return r, bad
		}
	}
	return r, nil
}
func (p Probe) Text() string {
	if p.State == "ok" {
		return fmt.Sprintf("在线 %d ms", p.MS)
	}
	if p.State == "fail" {
		return "无响应"
	}
	return "未测到"
}
func (r Report) Brief() string {
	return fmt.Sprintf("远端网络自检 · %s\n网关 %s\nDNS %s\n公网 %s", r.CheckedAt, r.Gateway.Text(), r.DNS.Text(), r.Internet.Text())
}
