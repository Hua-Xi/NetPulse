// Package cameradesk connects the project IP address table and encrypted vault to camera jobs.
package cameradesk

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"netpulse/internal/auditlog"
	"netpulse/internal/cctvprov"
	"netpulse/internal/ipam"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
)

type Login struct {
	ConfirmReboot bool   `json:"confirmReboot,omitempty"`
	User          string `json:"user"`
	Password      string `json:"password"`
	NewPassword   string `json:"newPassword"`
	Remember      bool   `json:"remember"`
}
type Preview struct {
	Ticket string         `json:"ticket"`
	Rows   []cctvprov.Row `json:"rows"`
}
type pending struct {
	id         string
	expires    time.Time
	devices    []cctvprov.Device
	change     cctvprov.Change
	plan       cctvprov.Plan
	retiredMAC string
}
type Desk struct {
	CheckDevice func(cctvprov.Device) error // Optional last-discovery check, set once at startup.
	mu          sync.Mutex
	current     *pending
	applying    bool
}

func validDevice(d cctvprov.Device) error {
	if d.IP == "255.255.255.255" {
		return errors.New("不能把广播地址当作摄像头")
	}
	_, err := d.Endpoint()
	return err
}
func occupied(ctx context.Context, db *storage.Store, devices []cctvprov.Device, c cctvprov.Change, retiredMAC string) (map[string]bool, error) {
	occupied := map[string]bool{}
	if c.StartIP == "" {
		return occupied, nil
	}
	if db == nil {
		return nil, errors.New("现场 IPAM 未打开，无法核对新地址")
	}
	start, err := netip.ParseAddr(c.StartIP)
	if err != nil || !start.Is4() {
		return nil, errors.New("起始 IP 格式不对")
	}
	scanned := map[string]bool{}
	for i, addr := 0, start; i < len(devices); i, addr = i+1, addr.Next() {
		if !addr.IsValid() {
			return nil, errors.New("地址超出 IPv4 范围")
		}
		key := netip.PrefixFrom(addr, 24).Masked().String()
		if scanned[key] {
			continue
		}
		scanned[key] = true
		m, err := ipam.Read(ctx, db, key)
		if err != nil {
			return nil, err
		}
		for _, cell := range m.Cells {
			if cell.IP == c.StartIP && len(devices) == 1 && cell.Status == "historical" && !cell.Reserved && sameMAC(cell.MAC, retiredMAC) {
				continue
			}
			if cell.Status != "free" {
				occupied[cell.IP] = true
			}
		}
	}
	return occupied, nil
}
func (d *Desk) deviceCredentials(ctx context.Context, db *storage.Store, dev cctvprov.Device, login Login) (cctvprov.Credentials, error) {
	if d.CheckDevice != nil {
		if err := d.CheckDevice(dev); err != nil {
			return cctvprov.Credentials{}, err
		}
	}
	return Credentials(ctx, db, dev, login)
}

func (d *Desk) Prepare(ctx context.Context, db *storage.Store, devices []cctvprov.Device, c cctvprov.Change, login Login) (Preview, error) {
	return d.prepare(ctx, db, devices, c, login, "")
}
func (d *Desk) prepare(ctx context.Context, db *storage.Store, devices []cctvprov.Device, c cctvprov.Change, login Login, retiredMAC string) (Preview, error) {
	if len(devices) < 1 || len(devices) > 128 {
		return Preview{}, errors.New("一次请选择 1–128 台摄像头")
	}
	for _, dev := range devices {
		if err := validDevice(dev); err != nil {
			return Preview{}, err
		}
	}
	used, err := occupied(ctx, db, devices, c, retiredMAC)
	if err != nil {
		return Preview{}, err
	}
	plan, err := cctvprov.Preview(devices, c, used)
	if err != nil {
		return Preview{}, err
	}
	plan = cctvprov.ReadBefore(ctx, plan, func(dev cctvprov.Device) (cctvprov.Credentials, error) {
		return d.deviceCredentials(ctx, db, dev, login)
	})
	if err = ctx.Err(); err != nil {
		return Preview{}, err
	}
	var token [24]byte
	if _, err = rand.Read(token[:]); err != nil {
		return Preview{}, err
	}
	p := &pending{id: hex.EncodeToString(token[:]), expires: time.Now().Add(5 * time.Minute), devices: append([]cctvprov.Device(nil), devices...), change: c, plan: plan, retiredMAC: retiredMAC}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.applying {
		return Preview{}, errors.New("上一批还在执行，请等结果出来")
	}
	d.current = p
	return Preview{p.id, plan.Rows}, nil
}

func slot(dev cctvprov.Device, ip string) vault.Slot {
	u, _ := dev.Endpoint() // All callers have validated the selected device.
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	authority := u.Scheme + "://" + net.JoinHostPort(ip, port)
	sum := sha256.Sum256([]byte("camera-management/" + authority))
	return vault.Slot{Namespace: "cctv", Name: hex.EncodeToString(sum[:])}
}
func Credentials(ctx context.Context, db *storage.Store, dev cctvprov.Device, login Login) (cctvprov.Credentials, error) {
	if err := validDevice(dev); err != nil {
		return cctvprov.Credentials{}, err
	}
	if len(login.User) > 256 || len(login.Password) > 1024 || len(login.NewPassword) > 1024 || strings.ContainsAny(login.User+login.Password+login.NewPassword, "\r\n\x00") {
		return cctvprov.Credentials{}, errors.New("登录信息过长或含换行")
	}
	cred := cctvprov.Credentials{User: login.User, Password: login.Password, NewPassword: login.NewPassword}
	if cred.Password != "" && cred.User == "" {
		return cred, errors.New("输入密码时请同时填写账号")
	}
	if cred.Password != "" && cred.User != "" {
		return cred, nil
	}
	if db == nil {
		return cred, errors.New("当前现场没有可用的凭据库")
	}
	b, err := slot(dev, dev.IP).Get(ctx, db)
	defer clear(b)
	if err != nil {
		return cred, errors.New("读取这台设备的凭据失败")
	}
	var saved struct{ User, Password string }
	if len(b) == 0 || json.Unmarshal(b, &saved) != nil || saved.Password == "" || (cred.User != "" && cred.User != saved.User) {
		return cred, errors.New("请填入这台设备的账号和原密码")
	}
	cred.User = saved.User
	cred.Password = saved.Password
	return cred, nil
}
func Remember(ctx context.Context, db *storage.Store, dev cctvprov.Device, ip, user, password string) error {
	b, err := json.Marshal(struct{ User, Password string }{user, password})
	if err != nil {
		return err
	}
	defer clear(b)
	return slot(dev, ip).Put(ctx, db, b)
}
func (d *Desk) Apply(ctx context.Context, db *storage.Store, ticket string, login Login) ([]cctvprov.Result, error) {
	if db == nil {
		return nil, errors.New("请先打开现场数据库")
	}
	d.mu.Lock()
	p := d.current
	if p == nil || p.id != ticket || !time.Now().Before(p.expires) || d.applying {
		d.mu.Unlock()
		return nil, errors.New("预览已过期或已执行，请重新核对变更")
	}
	if p.change.Reboot && !login.ConfirmReboot {
		d.mu.Unlock()
		return nil, errors.New("请先确认本批设备的录像和监看可以短暂中断")
	}
	d.current = nil
	d.applying = true
	d.mu.Unlock()
	defer func() { d.mu.Lock(); d.applying = false; d.mu.Unlock() }()
	if p.change.RotatePassword && login.NewPassword == "" {
		return nil, errors.New("请填写新密码")
	}
	used, err := occupied(ctx, db, p.devices, p.change, p.retiredMAC)
	if err != nil {
		return nil, err
	}
	if _, err = cctvprov.Preview(p.devices, p.change, used); err != nil {
		return nil, err
	}
	type target struct {
		dev  cctvprov.Device
		next string
		row  cctvprov.Row
	}
	byIP := map[string]target{}
	addr, _ := netip.ParseAddr(p.change.StartIP)
	diffs := map[string]cctvprov.Row{}
	for _, r := range p.plan.Rows {
		diffs[r.IP] = r
	}
	for _, dev := range p.devices {
		next := dev.IP
		if addr.IsValid() {
			next = addr.String()
			addr = addr.Next()
		}
		byIP[dev.IP] = target{dev, next, diffs[dev.IP]}
	}
	load := func(dev cctvprov.Device) (cctvprov.Credentials, error) {
		return d.deviceCredentials(ctx, db, dev, login)
	}
	record := func(r cctvprov.Result) error {
		// A cancellation must still leave a receipt for a write that reached a device.
		receiptCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		when := time.Now().UTC()
		key := when.Format("20060102T150405.000000000") + "-" + p.id + "-" + r.IP
		if err := db.PutDocument(receiptCtx, "camera-receipts", key, Receipt{At: when.Format(time.RFC3339), Result: r}); err != nil {
			return err
		}
		if err := auditlog.Record(receiptCtx, db, "camera", r.OK); err != nil {
			return err
		}
		target := byIP[r.IP]
		if !r.OK || r.RebootNeeded {
			target.next = r.IP
		}
		if r.OK && !r.RebootNeeded {
			if err := updateTemplate(receiptCtx, db, target.dev, target.next, p.change, target.row); err != nil {
				return err
			}
		}
		if r.PasswordChanged || (r.OK && (login.Remember || login.Password == "")) {
			cred, err := Credentials(receiptCtx, db, target.dev, login)
			if err != nil {
				return err
			}
			pw := cred.Password
			if r.PasswordChanged {
				pw = login.NewPassword
			}
			if err = Remember(receiptCtx, db, target.dev, target.next, cred.User, pw); err != nil {
				return errors.New("设备已更新，本机凭据保存失败")
			}
			if target.next != r.IP {
				return slot(target.dev, r.IP).Commit(receiptCtx, db, nil)
			}
		}
		return nil
	}
	return cctvprov.Apply(ctx, p.plan, load, record)
}

type Receipt struct {
	At     string          `json:"at"`
	Result cctvprov.Result `json:"result"`
}

func Receipts(ctx context.Context, db *storage.Store) ([]Receipt, error) {
	keys, err := db.DocumentNames(ctx, "camera-receipts")
	if err != nil {
		return nil, err
	}
	out := make([]Receipt, 0, min(len(keys), 100))
	for i := len(keys) - 1; i >= 0 && len(out) < 100; i-- {
		var row Receipt
		if err := db.Document(ctx, "camera-receipts", keys[i], &row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

func (d *Desk) SoloTicket(ticket, ip string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.current
	return p != nil && p.id == ticket && time.Now().Before(p.expires) && len(p.devices) == 1 && p.devices[0].IP == ip
}
