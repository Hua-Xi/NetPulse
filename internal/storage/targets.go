package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TargetBookmark is kept in the same database as this installation's probe history.
type TargetBookmark struct {
	Target string `json:"target"`
	Note   string `json:"note"`
}

func bookmarkKey(target string) string {
	digest := sha256.Sum256([]byte(target))
	return hex.EncodeToString(digest[:])
}

func (s *Store) SetTargetBookmark(ctx context.Context, target, note string, starred bool) error {
	target, note = strings.TrimSpace(target), strings.TrimSpace(note)
	if len(target) == 0 || len(target) > 2048 || utf8.RuneCountInString(note) > 80 || strings.IndexFunc(target, unicode.IsControl) >= 0 || strings.IndexFunc(note, unicode.IsControl) >= 0 {
		return errors.New("请填写有效目标，并将星标备注限制在 80 个字以内")
	}
	if strings.Contains(target, "://") {
		u, err := url.Parse(target)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("星标 URL 仅保存 HTTP(S) 地址和路径，请移除账号、密码、查询串及片段")
		}
	}
	key := bookmarkKey(target)
	if !starred {
		return s.DeleteDocument(ctx, "target-star", key)
	}
	return s.PutDocument(ctx, "target-star", key, TargetBookmark{Target: target, Note: note})
}

func (s *Store) TargetBookmarks(ctx context.Context) ([]TargetBookmark, error) {
	if s == nil {
		return nil, errors.New("SQLite 不可用")
	}
	rows, err := s.reader().QueryContext(ctx, "SELECT body FROM documents WHERE kind='target-star' ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []TargetBookmark{}
	for rows.Next() {
		var raw sql.RawBytes
		var v TargetBookmark
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
