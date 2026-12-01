package lanlink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type Capabilities struct {
	Probe   bool     `json:"probe"`
	Actions []string `json:"actions"`
}
type Source struct {
	MAC    string `json:"mac"`
	Vendor string `json:"vendor"`
	Frames int    `json:"frames"`
}
type Bridge struct {
	MAC      string `json:"mac"`
	Vendor   string `json:"vendor"`
	Root     string `json:"root"`
	Previous string `json:"previous"`
	Event    string `json:"event"`
	VLAN     int    `json:"vlan"`
}
type Offer struct {
	Server  string `json:"server"`
	MAC     string `json:"mac"`
	Vendor  string `json:"vendor"`
	Address string `json:"address"`
	Subnet  string `json:"subnet"`
	Gateway string `json:"gateway"`
	Relay   string `json:"relay"`
}
type ProbeReport struct {
	State              string   `json:"state"`
	Detail             string   `json:"detail"`
	Seconds            float64  `json:"seconds"`
	Frames             int      `json:"frames"`
	BroadcastPPS       float64  `json:"broadcastPps"`
	MulticastPPS       float64  `json:"multicastPps"`
	ARPPPS             float64  `json:"arpPps"`
	DuplicatePPS       float64  `json:"duplicatePps"`
	VideoMbps          float64  `json:"videoMbps"`
	MulticastVideoMbps float64  `json:"multicastVideoMbps"`
	Top                []Source `json:"top"`
	Bridges            []Bridge `json:"bridges"`
	Offers             []Offer  `json:"offers"`
	Alerts             []string `json:"alerts"`
}

func (c *Client) requestJSON(ctx context.Context, method, path string, body []byte, out any) error {
	resp, e := c.call(ctx, method, path, body)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403:
		return errors.New("电脑配对已失效，请重新配对")
	case 501:
		return errors.New("电脑尚未开放委托探针")
	case 200:
	default:
		return fmt.Errorf("电脑返回 HTTP %d，请检查配对与抓包驱动状态", resp.StatusCode)
	}
	const limit = 256 << 10
	raw, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil || len(raw) > limit || json.Unmarshal(raw, out) != nil {
		return errors.New("电脑返回的探针数据无效或过大")
	}
	return nil
}
func (c *Client) Capabilities(ctx context.Context) (Capabilities, error) {
	var result Capabilities
	e := c.requestJSON(ctx, "GET", "capabilities", nil, &result)
	return result, e
}

type ProbeResult struct {
	Action      string      `json:"action"`
	Report      ProbeReport `json:"report"`
	Observation struct {
		Status   string `json:"status"`
		Evidence string `json:"evidence"`
	} `json:"observation"`
}

func (c *Client) Probe(ctx context.Context, action string, seconds int) (ProbeResult, error) {
	if (action != "radar" && action != "dhcp_rogue") || seconds < 1 || seconds > 10 {
		return ProbeResult{}, errors.New("请选择 1–10 秒的雷达或 DHCP 观测")
	}
	data, _ := json.Marshal(struct {
		Action  string `json:"action"`
		Seconds int    `json:"seconds"`
	}{action, seconds})
	var result ProbeResult
	e := c.requestJSON(ctx, "POST", "probe", data, &result)
	if e == nil && (result.Action != action || (result.Report.State != "complete" && result.Report.State != "unavailable") || result.Report.Frames < 0) {
		e = errors.New("电脑返回的探针种类或状态不符")
	}
	if e == nil && (result.Observation.Status != "red" && result.Observation.Status != "yellow" && result.Observation.Status != "green" || result.Observation.Evidence == "" || len(result.Observation.Evidence) > 8192) {
		e = errors.New("电脑返回的排障观测无效")
	}
	return result, e
}
