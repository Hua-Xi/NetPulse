// SPDX-License-Identifier: GPL-3.0-only
package site

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Local-only metadata. Previous and current site data never cross the link
// together. A fingerprint prevents restoring a different backup than reviewed.
type Previous struct {
	Revision  string `json:"revision"`
	Available bool   `json:"available"`
	Name      string `json:"name,omitempty"`
	Assets    int    `json:"assets"`
	Snapshots int    `json:"snapshots"`
}

func stagePrivate(dir string, blocks ...[]byte) (string, error) {
	f, e := os.CreateTemp(dir, ".site-")
	if e != nil {
		return "", e
	}
	for _, data := range blocks {
		if _, e = f.Write(data); e != nil {
			break
		}
	}
	if e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(f.Name())
		return "", e
	}
	return f.Name(), nil
}
func stageSite(dir, scope string, raw []byte) (string, error) {
	return stagePrivate(dir, []byte(localScopeHeader+scope+scopeSeparator), raw[1:])
}
func (s *Store) previousPath() string { return filepath.Join(s.Directory(), "site.previous.json") }

// Stage both documents in the same app-private directory. The old site is
// recoverable even if the process is killed between the two atomic renames.
func (s *Store) installReplacement(next string) error {
	path := s.previousPath()
	if st, e := os.Lstat(s.path); e != nil || !st.Mode().IsRegular() {
		return errors.New("当前现场文件无法核实，未替换")
	}
	old, e := readPrevious(path)
	if e != nil {
		return errors.New("无法保护上一份现场备份，已取消替换")
	}
	rollback := ""
	if old != nil {
		rollback, e = stagePrivate(s.Directory(), old)
		if e != nil {
			return errors.New("备份空间不足，已取消替换")
		}
		defer os.Remove(rollback)
	}
	prev, e := stageSite(s.Directory(), s.scope, s.raw)
	if e != nil {
		return errors.New("无法备份当前现场，请检查手机存储空间")
	}
	defer os.Remove(prev)
	if e = os.Rename(prev, path); e != nil {
		return errors.New("无法保存原现场，已取消替换")
	}
	if e = os.Rename(next, s.path); e != nil {
		var undo error
		if rollback != "" {
			undo = os.Rename(rollback, path)
		} else {
			undo = os.Remove(path)
		}
		if undo != nil {
			return errors.New("现场未替换，原现场仍在，上一份备份需核对")
		}
		return errors.New("现场替换失败，已保留原现场和上次备份")
	}
	return nil
}
func readPrevious(path string) ([]byte, error) {
	f, e := os.Open(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, Limit+257))
	if e != nil || len(b) > Limit+256 {
		return nil, errors.New("本机备份无法完整读取")
	}
	return b, nil
}
func (s *Store) previousLocked() (Previous, Package, string, error) {
	var p Package
	var v Previous
	b, e := readPrevious(s.previousPath())
	if e != nil {
		return v, p, "", errors.New("本机备份读取失败，已保留当前现场")
	}
	h := sha256.New()
	h.Write([]byte(s.boardScope()))
	h.Write(s.raw)
	h.Write([]byte{0})
	h.Write(b)
	v.Revision = hex.EncodeToString(h.Sum(nil))
	if b == nil {
		return v, p, "", nil
	}
	p, scope, e := readCurrent(bytes.NewReader(b))
	if e != nil || scope == "" {
		return v, p, "", errors.New("上次备份格式异常，未替换当前现场")
	}
	v.Available = true
	v.Name, v.Assets, v.Snapshots = p.Project.Name, len(p.Assets), len(p.Scans)
	return v, p, scope, nil
}
func (s *Store) Previous() (Previous, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, _, _, e := s.previousLocked()
	return v, e
}
func (s *Store) SwitchProject(revision, action, name string) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, p, scope, e := s.previousLocked()
	if e != nil {
		return Project{}, e
	}
	if revision == "" || revision != v.Revision {
		return Project{}, errors.New("现场或备份已更新，请刷新后重试")
	}
	switch action {
	case "restore":
		if !v.Available {
			return Project{}, errors.New("还没有上一个现场可恢复")
		}
	case "new":
		var unique [12]byte
		if _, e = rand.Read(unique[:]); e != nil {
			return Project{}, e
		}
		now := stamp()
		p = Package{Schema: Schema, Project: Project{ID: hex.EncodeToString(unique[:]), Name: strings.TrimSpace(name), CreatedAt: now, UpdatedAt: now}}
		scope = ""
	default:
		return Project{}, errors.New("请选择新建或恢复现场")
	}
	if e = s.replaceLocked(p, scope); e != nil {
		return Project{}, e
	}
	return p.Project, nil
}
func (s *Store) replaceLocked(p Package, scope string) error {
	if e := s.persistWithScope(p, scope, true); e != nil {
		return e
	}
	s.generation++
	s.maps.live = nil
	return nil
}
