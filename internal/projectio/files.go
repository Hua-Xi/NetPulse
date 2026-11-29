package projectio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"os"
	"path/filepath"
)

// Reject copies of a managed credential pasted into otherwise transferable notes.
func CheckVault(ctx context.Context, db *storage.Store, data []byte) error {
	check := func(key []byte, e error) error {
		if e != nil {
			return errors.New("无法在当前用户下校验交接包凭据")
		}
		defer clear(key)
		if len(key) == 0 {
			return nil
		}
		encoded, err := json.Marshal(string(key))
		if err != nil {
			return err
		}
		if bytes.Contains(data, key) || bytes.Contains(data, encoded[1:len(encoded)-1]) {
			return errors.New("交接内容命中已保存凭据，已阻止导出")
		}
		return nil
	}
	for _, ns := range []string{"ai", "ssh", "snmp", "cctv"} {
		names, e := db.DocumentNames(ctx, "vault-"+ns)
		if e != nil {
			return e
		}
		for _, name := range names {
			slot := vault.Slot{Namespace: ns, Name: name}
			if ns == "cctv" {
				b, err := slot.Get(ctx, db)
				var cred struct{ User, Password string }
				if err != nil || json.Unmarshal(b, &cred) != nil {
					clear(b)
					return errors.New("无法校验摄像头凭据")
				}
				clear(b)
				if err = check([]byte(cred.Password), nil); err != nil {
					return err
				}
				continue
			}
			if e = check(slot.Get(ctx, db)); e != nil {
				return e
			}
		}
	}
	// A CLI export can precede the first desktop startup after an upgrade.
	names, e := db.DocumentNames(ctx, "ai-preset")
	if e != nil {
		return e
	}
	for _, name := range names {
		var old struct{ Cipher []byte }
		if e = db.Document(ctx, "ai-preset", name, &old); e != nil {
			return e
		}
		if len(old.Cipher) > 0 {
			if e = check(vault.Open(old.Cipher)); e != nil {
				return e
			}
		}
	}
	return nil
}
func Write(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".netpulse-site-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
