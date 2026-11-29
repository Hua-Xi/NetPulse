package cameradesk

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/netip"
	"netpulse/internal/cctvprov"
	"netpulse/internal/storage"
	"sort"
	"strings"
	"time"
)

// Template stores only the settings that can be copied to a replacement.
type Template struct {
	IP      string                    `json:"ip"`
	MAC     string                    `json:"mac"`
	Name    string                    `json:"name"`
	Mask    string                    `json:"mask"`
	Gateway string                    `json:"gateway"`
	Encoder *cctvprov.EncoderSettings `json:"encoder,omitempty"`
	At      string                    `json:"at"`
}

func sameMAC(a, b string) bool {
	x, e := net.ParseMAC(a)
	y, f := net.ParseMAC(b)
	return e == nil && f == nil && len(x) == 6 && x[0]&1 == 0 && x.String() != "00:00:00:00:00:00" && x.String() == y.String()
}
func SaveTemplate(ctx context.Context, db *storage.Store, d cctvprov.Device, c cctvprov.Change) (Template, error) {
	if err := validDevice(d); err != nil {
		return Template{}, err
	}
	v := Template{IP: d.IP, MAC: d.MAC, Name: c.Name, Mask: c.Mask, Gateway: c.Gateway, Encoder: c.Encoder, At: time.Now().Format(time.RFC3339)}
	if v.Name == "" && v.Mask == "" && v.Gateway == "" && v.Encoder == nil {
		return Template{}, errors.New("设备没有返回可保存的配置")
	}
	return v, db.PutDocument(ctx, "camera-template", v.IP, v)
}
func Templates(ctx context.Context, db *storage.Store) ([]Template, error) {
	assets, err := db.Assets(ctx)
	if err != nil {
		return nil, err
	}
	byIP := map[string]Template{}
	for _, a := range assets {
		ip, err := netip.ParseAddr(a.Last.Address)
		if err != nil || !ip.Is4() {
			continue
		}
		byIP[ip.String()] = Template{IP: ip.String(), MAC: a.Last.MAC, Name: a.Name}
	}
	keys, err := db.DocumentNames(ctx, "camera-template")
	if err != nil {
		return nil, err
	}
	for _, ip := range keys {
		var v Template
		if err = db.Document(ctx, "camera-template", ip, &v); err != nil {
			return nil, err
		}
		if v.MAC == "" {
			v.MAC = byIP[ip].MAC
		}
		if v.Name == "" {
			v.Name = byIP[ip].Name
		}
		byIP[ip] = v
	}
	rows := make([]Template, 0, len(byIP))
	for _, r := range byIP {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].IP < rows[j].IP })
	return rows, nil
}
func (d *Desk) PrepareReplacement(ctx context.Context, db *storage.Store, ip string, target cctvprov.Device, login Login, replaceIP bool) (Preview, error) {
	if target.IP == ip {
		return Preview{}, errors.New("旧机和替换机的当前 IP 相同，请先区分两台设备")
	}
	rows, err := Templates(ctx, db)
	if err != nil {
		return Preview{}, err
	}
	for _, v := range rows {
		if v.IP != ip {
			continue
		}
		c := cctvprov.Change{Name: v.Name, Encoder: v.Encoder}
		if replaceIP {
			if v.Mask == "" {
				return Preview{}, errors.New("旧机没有留下掩码，先取消复用 IP，或在网络地址页核对后手动配置")
			}
			c.StartIP, c.Mask, c.Gateway = v.IP, v.Mask, v.Gateway
		}
		if !replaceIP && c.Name == "" && c.Encoder == nil {
			return Preview{}, errors.New("旧机没有可复刻的点位名或编码记录")
		}
		return d.prepare(ctx, db, []cctvprov.Device{target}, c, login, v.MAC)
	}
	return Preview{}, errors.New("当前现场找不到所选旧机")
}
func NVRVendor(ctx context.Context, db *storage.Store, ip string) (string, error) {
	var known string
	if db.Document(ctx, "nvr-vendor", ip, &known) == nil && (known == "hikvision" || known == "dahua") {
		return known, nil
	}
	assets, err := db.Assets(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	for _, a := range assets {
		if a.Last.Address != ip {
			continue
		}
		s := strings.ToLower(a.Last.Vendor + " " + a.Last.Name)
		if strings.Contains(s, "海康") || strings.Contains(s, "hikvision") {
			return "hikvision", nil
		}
		if strings.Contains(s, "大华") || strings.Contains(s, "dahua") {
			return "dahua", nil
		}
	}
	return "", errors.New("现场台账没有这台录像机的厂商，请指定 -vendor hikvision 或 -vendor dahua")
}

func updateTemplate(ctx context.Context, db *storage.Store, d cctvprov.Device, ip string, c cctvprov.Change, row cctvprov.Row) error {
	var v Template
	if err := db.Document(ctx, "camera-template", d.IP, &v); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if d.MAC != "" && v.MAC != "" && !sameMAC(d.MAC, v.MAC) {
		v = Template{}
	}
	v.IP = ip
	if d.MAC != "" {
		v.MAC = d.MAC
	}
	if c.Mask != "" {
		v.Mask = c.Mask
	}
	if c.Gateway != "" {
		v.Gateway = c.Gateway
	}
	if c.Encoder != nil {
		v.Encoder = c.Encoder
	}
	if c.Name != "" {
		v.Name = c.Name
	}
	for _, diff := range row.Changes {
		if diff.Field == "点位名称" || diff.Field == "点位名" {
			v.Name = diff.After
		}
	}
	if v.Name == "" && v.Mask == "" && v.Encoder == nil && v.Gateway == "" {
		return nil
	}
	v.At = time.Now().Format(time.RFC3339)
	if err := db.PutDocument(ctx, "camera-template", ip, v); err != nil {
		return err
	}
	if ip != d.IP {
		return db.DeleteDocument(ctx, "camera-template", d.IP)
	}
	return nil
}
