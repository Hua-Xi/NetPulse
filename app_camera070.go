package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"netpulse/internal/blackbox"
	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/diag"
	"netpulse/internal/handover"
	"netpulse/internal/nvr"
	"strings"
	"time"
)

// CameraSite describes only addresses observed by discovery in this project.
type CameraSite struct {
	Index       int      `json:"index"`
	Mask        string   `json:"mask"`
	CrossSubnet bool     `json:"crossSubnet"`
	Inactive    bool     `json:"inactive"`
	MACs        []string `json:"macs"`
}

func discoveryInactive(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "false", "inactive", "0", "未激活":
		return true
	}
	return false
}

func (a *App) checkCameraForChange(dev cctvprov.Device) error {
	expected := ""
	if dev.MAC != "" {
		m, e := net.ParseMAC(dev.MAC)
		if e != nil {
			return cctvprov.ErrDeviceChanged
		}
		expected = m.String()
	}
	for _, observed := range a.DiscoveryLast().Devices {
		if observed.IP != dev.IP {
			continue
		}
		if discoveryInactive(observed.Activation) {
			return cctvprov.ErrInactiveDevice
		}
		if observed.MAC != "" {
			mac, e := net.ParseMAC(observed.MAC)
			if e != nil || (expected != "" && expected != mac.String()) {
				return cctvprov.ErrDeviceChanged
			}
			expected = mac.String()
		}
	}
	return nil
}

func (a *App) cameraSite(ctx context.Context, ip string) (CameraSite, error) {
	v := CameraSite{MACs: []string{}}
	addr, err := netip.ParseAddr(ip)
	if err != nil || !addr.Is4() {
		return v, errors.New("请选择设备 IPv4 地址")
	}
	if a.store == nil {
		return v, errors.New("现场数据库未打开")
	}
	rows, err := a.store.RecentScans(ctx, 48)
	if err != nil {
		return v, err
	}
	known := map[string]bool{}
	add := func(mac, vendor string) {
		m, e := net.ParseMAC(mac)
		if e != nil || known[m.String()] {
			return
		}
		known[m.String()] = true
		if vendor == "" {
			vendor = diag.LookupOUI(mac)
		}
		v.MACs = append(v.MACs, strings.TrimSpace(m.String()+" "+vendor))
	}
	for _, s := range rows {
		if !strings.HasPrefix(s.ID, "l2-") {
			continue
		}
		r, e := a.store.Scan(ctx, s.ID)
		if e != nil {
			return v, e
		}
		for _, d := range r.Hosts {
			if d.Address == ip {
				add(d.MAC, d.Vendor)
			}
		}
	}
	last := a.DiscoveryLast()
	for _, d := range last.Devices {
		if d.IP == ip {
			v.Index = last.Index
			v.Mask = d.Mask
			v.CrossSubnet = !d.SameSubnet
			if discoveryInactive(d.Activation) {
				v.Inactive = true
			}
			add(d.MAC, d.Vendor)
		}
	}
	return v, nil
}
func (a *App) CameraSiteInfo(ip string) (CameraSite, error) { return a.cameraSite(a.ctx, ip) }
func (a *App) CameraLockedHosts() []string                  { return cctvprov.LockedHosts() }
func (a *App) CameraLoginDetails(dev cctvprov.Device) (cctvprov.LoginReport, error) {
	if !cctvprov.Blocked(dev.IP) {
		return cctvprov.LoginReport{}, errors.New("这台设备当前没有暂停登录")
	}
	if _, err := dev.Endpoint(); err != nil {
		return cctvprov.LoginReport{}, err
	}
	ctx, stop := context.WithTimeout(a.ctx, 5*time.Second)
	defer stop()
	v, err := a.cameraSite(ctx, dev.IP)
	if err != nil {
		return cctvprov.LoginReport{}, err
	}
	return cctvprov.CheckLogin(ctx, dev, v.MACs), nil
}
func (a *App) CameraResumeLogin(ip string, confirmed bool) error {
	return cctvprov.ResetLogin(ip, confirmed)
}
func (a *App) CameraLens(dev cctvprov.Device, login cameradesk.Login, action string) error {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-lens-"+dev.IP)
	if err != nil {
		return err
	}
	defer end()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cr, err := cameradesk.Credentials(ctx, a.store, a.cameraDevice(dev), login)
	if err != nil {
		return err
	}
	return cctvprov.Lens(ctx, dev, cr, action)
}
func (a *App) CameraTemplates() ([]cameradesk.Template, error) {
	return cameradesk.Templates(a.ctx, a.store)
}
func (a *App) SaveCameraTemplate(dev cctvprov.Device, login cameradesk.Login) (cameradesk.Template, error) {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-template")
	if err != nil {
		return cameradesk.Template{}, err
	}
	defer end()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cr, err := cameradesk.Credentials(ctx, a.store, a.cameraDevice(dev), login)
	if err != nil {
		return cameradesk.Template{}, err
	}
	c, err := cctvprov.ReadTemplate(ctx, dev, cr)
	if err != nil {
		return cameradesk.Template{}, err
	}
	return cameradesk.SaveTemplate(ctx, a.store, dev, c)
}
func (a *App) PreviewCameraReplacement(oldIP string, dev cctvprov.Device, login cameradesk.Login, replaceIP bool) (cameradesk.Preview, error) {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-preview")
	if err != nil {
		return cameradesk.Preview{}, err
	}
	defer end()
	return a.cameraDesk.PrepareReplacement(ctx, a.store, oldIP, a.cameraDevice(dev), login, replaceIP)
}

type CameraLink struct {
	Index     int    `json:"index"`
	ID        string `json:"id"`
	Target    string `json:"target"`
	Prefix    int    `json:"prefix"`
	Confirmed bool   `json:"confirmed"`
}

func (a *App) cameraLink(ctx context.Context, l CameraLink, work func(context.Context) error) error {
	if !l.Confirmed {
		return errors.New("请先确认临时网卡变更")
	}
	site, err := a.cameraSite(ctx, l.Target)
	if err != nil {
		return err
	}
	if site.Inactive {
		return errors.New("请先用厂商官方工具激活，再配置设备")
	}
	if !site.CrossSubnet || site.Index != l.Index || len(site.MACs) > 1 {
		return errors.New("请在本次二层发现中核对设备、网口与 MAC，再使用临时地址")
	}
	if site.Mask != "" {
		ones, _ := net.IPMask(net.ParseIP(site.Mask).To4()).Size()
		if ones != l.Prefix {
			return errors.New("网段前缀与设备上报的掩码不一致")
		}
	}
	err = a.netcard.WithTemporary(ctx, l.Index, l.ID, l.Target, l.Prefix, true, work)
	return a.auditAction(ctx, "nic", err)
}
func (a *App) PreviewCameraWithLink(dev cctvprov.Device, c cctvprov.Change, login cameradesk.Login, l CameraLink) (p cameradesk.Preview, err error) {
	if l.Target != dev.IP {
		return p, errors.New("辅助地址和摄像头不匹配")
	}
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-preview")
	if err != nil {
		return p, err
	}
	defer end()
	err = a.cameraLink(ctx, l, func(ctx context.Context) error {
		var e error
		p, e = a.cameraDesk.Prepare(ctx, a.store, []cctvprov.Device{a.cameraDevice(dev)}, c, login)
		return e
	})
	return
}
func (a *App) ApplyCameraWithLink(ticket string, login cameradesk.Login, l CameraLink) (rows []cctvprov.Result, err error) {
	if !a.cameraDesk.SoloTicket(ticket, l.Target) {
		return nil, errors.New("请先为这台摄像头重新预览")
	}
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-config")
	if err != nil {
		return nil, err
	}
	defer end()
	err = a.cameraLink(ctx, l, func(ctx context.Context) error {
		var e error
		rows, e = a.cameraDesk.Apply(ctx, a.store, ticket, login)
		return e
	})
	return
}
func (a *App) ReadNVR(dev cctvprov.Device, login cameradesk.Login) (nvr.Report, error) {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "nvr")
	if err != nil {
		return nvr.Report{}, err
	}
	defer end()
	ctx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	cr, err := cameradesk.Credentials(ctx, a.store, a.cameraDevice(dev), login)
	if err != nil {
		return nvr.Report{}, err
	}
	r, err := nvr.Read(ctx, dev, cr)
	if err == nil {
		err = handover.SaveNVR(ctx, a.store, dev.IP, r)
	}
	if err == nil && (len(r.Channels) > 0 || len(r.Disks) > 0) {
		if login.Remember {
			if err = cameradesk.Remember(ctx, a.store, dev, dev.IP, cr.User, cr.Password); err != nil {
				return r, err
			}
		}
		err = a.store.PutDocument(ctx, "nvr-vendor", dev.IP, dev.Vendor)
	}
	return r, err
}
func (a *App) BlackboxNight(hours int) (blackbox.NightReport, error) {
	if a.box == nil {
		return blackbox.NightReport{}, errors.New("黑匣子数据库未打开")
	}
	return a.box.NightAnalysis(hours)
}
func (a *App) SwitchPoECycle(vendor, port string, confirmed bool) (string, error) {
	if !confirmed {
		return "", errors.New("请先确认端口和断电影响")
	}
	a.console.poe.Lock()
	defer a.console.poe.Unlock()
	s, err := a.currentSwitch()
	if err != nil {
		return "", err
	}
	ctx, end, err := a.fieldJobs.begin(a.ctx, "switch-command")
	if err != nil {
		return "", err
	}
	defer end()
	ctx, stop := context.WithTimeout(ctx, 65*time.Second)
	defer stop()
	v, err := s.CyclePoE(ctx, vendor, port, true)
	return v, a.auditAction(ctx, "poe", err)
}
