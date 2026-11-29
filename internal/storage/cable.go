package storage

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"unicode/utf8"
)

func SaveCableNote(ctx context.Context, s *Store, ip, note string) error {
	a, e := netip.ParseAddr(ip)
	note = strings.TrimSpace(note)
	if s == nil || e != nil || !a.Is4() || a.As4()[3] == 0 || a.As4()[3] == 255 || note == "" || utf8.RuneCountInString(note) > 128 || len(note) > 512 {
		return errors.New("请为有效的 IPAM IPv4 地址填写 1–128 字备注")
	}
	// Preserve an existing reservation bit while replacing only the note.
	_, e = s.db.ExecContext(ctx, `INSERT INTO documents(kind,name,body) VALUES('ipam',?,json_object('ip',?,'reserved',json('false'),'note',?)) ON CONFLICT(kind,name) DO UPDATE SET body=json_set(CAST(documents.body AS TEXT),'$.note',?)`, ip, ip, note, note)
	return e
}
