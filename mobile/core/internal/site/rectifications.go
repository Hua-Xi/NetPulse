// SPDX-License-Identifier: GPL-3.0-only
package site

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"netpulse.mobile/internal/rectify"
)

// This checklist stays in app-private storage. It is deliberately separate
// from netpulse.site/1, which older desktop clients validate strictly.
func (s *Store) boardPath() string {
	return filepath.Join(s.Directory(), "rectify-"+s.scope+".json")
}
func (s *Store) boardScope() string {
	return s.scope + "." + strconv.FormatUint(s.generation, 10)
}
func (s *Store) readBoard() (rectify.Board, error) {
	f, e := os.Open(s.boardPath())
	if errors.Is(e, os.ErrNotExist) {
		return rectify.New(s.boardScope(), nil), nil
	}
	if e != nil {
		return rectify.Board{}, errors.New("本机整改清单无法打开，请检查存储空间")
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 4<<20+1))
	var items []rectify.Item
	if e != nil || len(data) > 4<<20 || json.Unmarshal(data, &items) != nil || len(items) > rectify.Limit {
		return rectify.Board{}, errors.New("本机整改清单读取失败，已保留原文件")
	}
	return rectify.New(s.boardScope(), items), nil
}
func (s *Store) Rectifications() (rectify.Board, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readBoard()
}
func (s *Store) ChangeRectification(edit rectify.Edit) (rectify.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, e := s.readBoard()
	if e != nil {
		return rectify.Board{}, e
	}
	items, e := old.Apply(edit)
	if e != nil {
		return rectify.Board{}, e
	}
	data, e := json.Marshal(items)
	if e != nil || len(data) > 4<<20 {
		return rectify.Board{}, errors.New("清单超过容量，请整理历史记录后重试")
	}
	if secretText.Match(data) {
		return rectify.Board{}, errors.New("请先移除整改清单中的敏感凭据")
	}
	tmp, e := stagePrivate(s.Directory(), data)
	if e == nil {
		defer os.Remove(tmp)
		e = os.Rename(tmp, s.boardPath())
	}
	if e != nil {
		return rectify.Board{}, errors.New("保存整改清单失败，请检查存储空间后重试")
	}
	return rectify.New(s.boardScope(), items), nil
}

// HandoverSnapshot pins both documents to the same active site. Import or
// restore cannot interleave an old asset list with a new site's follow-ups.
func (s *Store) HandoverSnapshot() (Package, rectify.Board, error) {
	s.mu.RLock()
	data := s.raw
	board, e := s.readBoard()
	s.mu.RUnlock()
	var p Package
	if e == nil {
		e = json.Unmarshal(data, &p)
	}
	return p, board, e
}
