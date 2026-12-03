// SPDX-License-Identifier: GPL-3.0-only
package cameradesk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"strings"

	"netpulse/internal/cctvprov"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
)

const (
	ScopeSite   = "site"
	ScopeDevice = "device"
)

var ErrCredentialsMissing = errors.New("请填入这台设备的账号和原密码")

type CredentialStatus struct {
	Site   bool `json:"site"`
	Device bool `json:"device"`
}

type savedLogin struct{ User, Password string }

var siteSlot = vault.Slot{Namespace: "cctv", Name: "site-default"}

func deviceSlot(dev cctvprov.Device) (vault.Slot, error) {
	if err := validDevice(dev); err != nil {
		return vault.Slot{}, err
	}
	if mac, err := net.ParseMAC(strings.TrimSpace(dev.MAC)); err == nil && len(mac) == 6 {
		return vault.Slot{Namespace: "cctv", Name: "device-mac-" + mac.String()}, nil
	}
	ip, err := netip.ParseAddr(dev.IP)
	if err != nil {
		return vault.Slot{}, err
	}
	return vault.Slot{Namespace: "cctv", Name: "device-ip-" + ip.Unmap().String()}, nil
}

// slot is the address and port key used before site-wide and MAC-based credentials.
func slot(dev cctvprov.Device, ip string) vault.Slot {
	u, _ := dev.Endpoint() // All callers have validated the selected device.
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	authority := u.Scheme + "://" + net.JoinHostPort(ip, port)
	sum := sha256.Sum256([]byte("camera-management/" + authority))
	return vault.Slot{Namespace: "cctv", Name: hex.EncodeToString(sum[:])}
}

func credentialInput(login Login) error {
	if len(login.User) > 256 || len(login.Password) > 1024 || len(login.NewPassword) > 1024 ||
		strings.ContainsAny(login.User+login.Password+login.NewPassword, "\r\n\x00") {
		return errors.New("登录信息过长或含换行")
	}
	if login.Password != "" && strings.TrimSpace(login.User) == "" {
		return errors.New("输入密码时请同时填写账号")
	}
	return nil
}

func knownSlots(dev cctvprov.Device) ([]vault.Slot, error) {
	key, err := deviceSlot(dev)
	if err != nil {
		return nil, err
	}
	return []vault.Slot{key, slot(dev, dev.IP), siteSlot}, nil
}

func Credentials(ctx context.Context, db *storage.Store, dev cctvprov.Device, login Login) (cctvprov.Credentials, error) {
	cred, _, err := credentials(ctx, db, dev, login)
	return cred, err
}

func credentials(ctx context.Context, db *storage.Store, dev cctvprov.Device, login Login) (cctvprov.Credentials, vault.Slot, error) {
	cred := cctvprov.Credentials{User: login.User, Password: login.Password, NewPassword: login.NewPassword}
	if err := validDevice(dev); err != nil {
		return cred, vault.Slot{}, err
	}
	if err := credentialInput(login); err != nil {
		return cred, vault.Slot{}, err
	}
	if login.Password != "" {
		return cred, vault.Slot{}, nil
	}
	if db == nil {
		return cred, vault.Slot{}, ErrCredentialsMissing
	}
	keys, err := knownSlots(dev)
	if err != nil {
		return cred, vault.Slot{}, err
	}
	for _, key := range keys {
		b, err := key.Get(ctx, db)
		var saved savedLogin
		if err == nil && len(b) != 0 {
			err = json.Unmarshal(b, &saved)
		}
		clear(b)
		if err != nil {
			return cred, vault.Slot{}, errors.New("无法读取本机加密监控凭据")
		}
		if saved.Password != "" {
			if cred.User != "" && cred.User != saved.User {
				return cred, vault.Slot{}, ErrCredentialsMissing
			}
			cred.User, cred.Password = saved.User, saved.Password
			return cred, key, nil
		}
	}
	return cred, vault.Slot{}, ErrCredentialsMissing
}

func Status(ctx context.Context, db *storage.Store, dev cctvprov.Device) (CredentialStatus, error) {
	var state CredentialStatus
	if db == nil {
		return state, errors.New("请先打开现场数据库")
	}
	b, err := siteSlot.Cipher(ctx, db)
	state.Site = len(b) != 0
	if err != nil || dev.IP == "" {
		return state, err
	}
	keys, err := knownSlots(dev)
	if err != nil {
		return state, err
	}
	for _, key := range keys[:2] {
		b, err = key.Cipher(ctx, db)
		if err != nil {
			return state, err
		}
		if len(b) != 0 {
			state.Device = true
			break
		}
	}
	return state, nil
}

func scopeSlot(dev cctvprov.Device, scope string) (vault.Slot, error) {
	switch scope {
	case ScopeSite:
		return siteSlot, nil
	case ScopeDevice:
		return deviceSlot(dev)
	}
	return vault.Slot{}, errors.New("请选择本现场默认或仅此设备")
}

func SetCredential(ctx context.Context, db *storage.Store, dev cctvprov.Device, scope string, login Login) error {
	if db == nil {
		return errors.New("请先打开现场数据库")
	}
	if err := credentialInput(login); err != nil {
		return err
	}
	if login.Password == "" {
		return ErrCredentialsMissing
	}
	key, err := scopeSlot(dev, scope)
	if err != nil {
		return err
	}
	return putLogin(ctx, db, key, login.User, login.Password)
}

func ClearCredential(ctx context.Context, db *storage.Store, dev cctvprov.Device, scope string) error {
	if db == nil {
		return errors.New("请先打开现场数据库")
	}
	key, err := scopeSlot(dev, scope)
	if err != nil {
		return err
	}
	if scope == ScopeDevice {
		old := slot(dev, dev.IP)
		return key.Commit(ctx, db, nil, storage.DocumentChange{Kind: "vault-cctv", Name: old.Name})
	}
	return key.Commit(ctx, db, nil)
}

func putLogin(ctx context.Context, db *storage.Store, key vault.Slot, user, password string) error {
	b, err := json.Marshal(savedLogin{user, password})
	if err != nil {
		return err
	}
	defer clear(b)
	return key.Put(ctx, db, b)
}

// Remember preserves the legacy opt-in for older clients and integrations.
func Remember(ctx context.Context, db *storage.Store, dev cctvprov.Device, ip, user, password string) error {
	return putLogin(ctx, db, slot(dev, ip), user, password)
}
