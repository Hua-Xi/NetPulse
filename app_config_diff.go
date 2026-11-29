package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"netpulse/internal/storage"
	"netpulse/internal/switchcli"
	"netpulse/internal/vault"
)

type ConfigBackup struct {
	ID     string `json:"id"`
	Device string `json:"device"`
	Vendor string `json:"vendor"`
	At     string `json:"at"`
}

const configBackups = "switch-snapshot-v1"

func retainConfig(ctx context.Context, db *storage.Store, peer, vendor string, cipher []byte) error {
	if db == nil || peer == "" {
		return errors.New("缺少现场或设备编号，无法登记快照")
	}
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	id := hex.EncodeToString(nonce[:])
	meta := ConfigBackup{id, peer, vendor, time.Now().UTC().Format(time.RFC3339Nano)}
	// The vault payload has already been sealed for this Windows user by the export path.
	if err := db.PutDocument(ctx, "switch-snapshot-cipher", id, cipher); err != nil {
		return err
	}
	if err := db.PutDocument(ctx, configBackups, id, meta); err != nil {
		_ = db.DeleteDocument(ctx, "switch-snapshot-cipher", id)
		return err
	}
	return nil
}
func (a *App) ConfigBackups() ([]ConfigBackup, error) {
	if a.store == nil {
		return nil, errors.New("未打开现场数据库")
	}
	keys, err := a.store.DocumentNames(a.ctx, configBackups)
	if err != nil {
		return nil, err
	}
	out := make([]ConfigBackup, 0, len(keys))
	for _, id := range keys {
		var v ConfigBackup
		if err = a.store.Document(a.ctx, configBackups, id, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out, nil
}
func (a *App) CompareConfigs(first, second string) (switchcli.ConfigDiff, error) {
	var zero switchcli.ConfigDiff
	if a.store == nil || first == second {
		return zero, errors.New("请选择同一交换机的两份不同快照")
	}
	var old, new ConfigBackup
	if err := a.store.Document(a.ctx, configBackups, first, &old); err != nil {
		return zero, err
	}
	if err := a.store.Document(a.ctx, configBackups, second, &new); err != nil {
		return zero, err
	}
	if old.Device == "" || old.Device != new.Device || old.Vendor != new.Vendor {
		return zero, errors.New("请选择同一台交换机的快照")
	}
	open := func(id string) ([]byte, error) {
		var cipher []byte
		if err := a.store.Document(a.ctx, "switch-snapshot-cipher", id, &cipher); err != nil {
			return nil, err
		}
		return vault.Open(cipher)
	}
	left, err := open(first)
	if err != nil {
		return zero, err
	}
	defer clear(left)
	right, err := open(second)
	if err != nil {
		return zero, err
	}
	defer clear(right)
	return switchcli.Diff(string(left), string(right))
}

// A serial port can serve many switches. A hostname extracted from the backup
// distinguishes them; a COM number alone cannot identify a device.
func snapshotPeer(peer, config string) string {
	value := strings.TrimPrefix(strings.ToUpper(peer), "COM")
	if len(value) == len(peer) || value == "" || strings.Trim(value, "0123456789") != "" {
		return peer
	}
	host := configHostname(config)
	if host == "" {
		return ""
	}
	return peer + " / " + host
}
func configHostname(config string) string {
	for _, line := range strings.Split(config, "\n") {
		parts := strings.Fields(line)
		if len(parts) == 2 && (strings.EqualFold(parts[0], "hostname") || strings.EqualFold(parts[0], "sysname")) && len(parts[1]) <= 128 {
			return parts[1]
		}
	}
	return ""
}
func importConfig(ctx context.Context, db *storage.Store, vendor string, input io.Reader) error {
	if _, err := switchcli.Plan(vendor, "backup", ""); err != nil {
		return err
	}
	const limit = (2 << 20) + (64 << 10)
	sealed, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil {
		return err
	}
	if len(sealed) == 0 || len(sealed) > limit {
		return errors.New("请选择不超过 2 MiB 的加密配置备份")
	}
	plain, err := vault.Open(sealed)
	if err != nil {
		return errors.New("当前 Windows 用户无法打开这份加密配置")
	}
	defer clear(plain)
	if len(plain) > 2<<20 || !utf8.Valid(plain) {
		return errors.New("配置不是可对比的文本")
	}
	hostname := configHostname(string(plain))
	if hostname == "" {
		return errors.New("备份中找不到 hostname 或 sysname，无法确认是哪台交换机")
	}
	return retainConfig(ctx, db, "导入备份 / "+hostname, vendor, sealed)
}

func (a *App) ImportSwitchBackup(vendor string) (bool, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择此用户导出的交换机配置", Filters: []runtime.FileFilter{{DisplayName: "加密交换机配置", Pattern: "*.dpapi"}}})
	if err != nil || path == "" {
		return false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	err = importConfig(a.ctx, a.store, vendor, f)
	return err == nil, err
}
