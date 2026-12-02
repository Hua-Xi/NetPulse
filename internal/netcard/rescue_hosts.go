package netcard

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

const maxHostsBytes = 4 << 20
const hostsBackupSuffix = ".netpulse.bak"

type HostsEntry struct {
	Line    int    `json:"line"`
	IP      string `json:"ip"`
	Names   string `json:"names"`
	Enabled bool   `json:"enabled"`
}
type HostsView struct {
	Revision   string       `json:"revision"`
	Entries    []HostsEntry `json:"entries"`
	CanRestore bool         `json:"canRestore"`
}

func hostsRevision(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func checkedMapping(ip, names string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Zone() != "" || strings.ContainsAny(names, "\r\n\x00") {
		return false
	}
	fields := strings.Fields(names)
	if len(fields) == 0 || len(names) > 4096 {
		return false
	}
	for _, name := range fields {
		name = strings.TrimSuffix(name, ".")
		if len(name) == 0 || len(name) > 253 {
			return false
		}
		for _, label := range strings.Split(name, ".") {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return false
			}
			for _, r := range label {
				if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
					return false
				}
			}
		}
	}
	return true
}
func hostsMapping(raw string, line int) (HostsEntry, bool) {
	value := strings.TrimSpace(raw)
	enabled := !strings.HasPrefix(value, "#")
	if !enabled {
		value = strings.TrimSpace(value[1:])
	}
	value, _, _ = strings.Cut(value, "#")
	parts := strings.Fields(value)
	if len(parts) < 2 {
		return HostsEntry{}, false
	}
	names := strings.Join(parts[1:], " ")
	return HostsEntry{line, parts[0], names, enabled}, checkedMapping(parts[0], names)
}
func loadHostsFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取 hosts 或其备份：%w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxHostsBytes {
		return nil, errors.New("hosts 必须为不超过 4 MiB 的普通文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxHostsBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxHostsBytes || bytes.IndexByte(data, 0) >= 0 {
		return nil, errors.New("hosts 过大或不是兼容的文本编码，请使用 ANSI 或 UTF-8")
	}
	return data, nil
}
func hostsView(path string) (HostsView, error) {
	data, err := loadHostsFile(path)
	if err != nil {
		return HostsView{}, err
	}
	v := HostsView{Revision: hostsRevision(data), Entries: []HostsEntry{}}
	for i, line := range strings.SplitAfter(strings.TrimPrefix(string(data), "\uFEFF"), "\n") {
		if entry, ok := hostsMapping(line, i+1); ok {
			v.Entries = append(v.Entries, entry)
		}
	}
	st, e := os.Lstat(path + hostsBackupSuffix)
	v.CanRestore = e == nil && st.Mode().IsRegular() && st.Size() <= maxHostsBytes
	return v, nil
}
func (s *Service) Hosts() (HostsView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := systemHostsPath()
	if err != nil {
		return HostsView{}, err
	}
	return hostsView(path)
}
func editSystemHosts(r RescueRequest) error {
	path, err := systemHostsPath()
	if err != nil {
		return err
	}
	return editHosts(path, r, replaceHostsFile)
}

func editHosts(path string, r RescueRequest, replace func(string, string, string) error) error {
	original, err := loadHostsFile(path)
	if err != nil {
		return err
	}
	if hostsRevision(original) != r.Revision {
		return errors.New("hosts 已被其他程序或窗口修改，请刷新后再操作")
	}
	var next []byte
	if r.Action == "hostsRestore" {
		next, err = loadHostsFile(path + hostsBackupSuffix)
	} else {
		next, err = changeHosts(original, r)
	}
	if err != nil {
		return err
	}
	if bytes.Equal(next, original) {
		return nil
	}
	if len(next) > maxHostsBytes {
		return errors.New("写入后 hosts 将超过 4 MiB")
	}
	// Stage beside hosts. On Windows ReplaceFileW preserves the destination ACL and backs up
	// the original during replacement, including when restoring the previous backup.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".netpulse-hosts-*")
	if err != nil {
		return fmt.Errorf("无法准备 hosts，请检查管理员权限：%w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(next); err == nil {
		err = tmp.Sync()
	}
	err = errors.Join(err, tmp.Close())
	if err != nil {
		return fmt.Errorf("准备 hosts 更改失败：%w", err)
	}
	current, err := loadHostsFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, original) {
		return errors.New("hosts 在保存期间发生变化，请刷新后重试")
	}
	backup := path + hostsBackupSuffix
	if st, e := os.Lstat(backup); e == nil && !st.Mode().IsRegular() {
		return errors.New("hosts 备份路径不是普通文件")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	if err = replace(path, tmp.Name(), backup); err != nil {
		// ReplaceFileW can report ERROR_UNABLE_TO_MOVE_REPLACEMENT_2 after moving
		// the original to its backup name. Recover the original ACL and bytes.
		// Link is create-only, so a simultaneous external repair is never overwritten.
		if _, statErr := os.Lstat(path); errors.Is(statErr, os.ErrNotExist) {
			saved, readErr := loadHostsFile(backup)
			if readErr == nil && bytes.Equal(saved, original) {
				if recoverErr := os.Link(backup, path); recoverErr != nil {
					return fmt.Errorf("hosts 替换及恢复失败，原文件在 %s：%w", backup, errors.Join(err, recoverErr))
				}
			}
		}
		return fmt.Errorf("Windows 未能完成 hosts 备份和替换，请检查文件权限与安全软件：%w", err)
	}
	return nil
}
func changeHosts(original []byte, r RescueRequest) ([]byte, error) {
	text := string(original)
	body := strings.TrimPrefix(text, "\uFEFF")
	bom := text[:len(text)-len(body)]
	lines := strings.SplitAfter(body, "\n")
	switch r.Action {
	case "hostsAdd":
		if !checkedMapping(r.IP, r.Names) {
			return nil, errors.New("请输入有效 IP 和空格分隔的主机名，国际化域名请使用 Punycode")
		}
		eol := "\r\n"
		if strings.Contains(body, "\n") && !strings.Contains(body, "\r\n") {
			eol = "\n"
		}
		if body != "" && !strings.HasSuffix(body, "\n") {
			body += eol
		}
		if !r.Enabled {
			body += "# "
		}
		body += r.IP + "\t" + strings.Join(strings.Fields(r.Names), " ") + eol
	case "hostsRemove", "hostsToggle":
		if r.Line < 1 || r.Line > len(lines) {
			return nil, errors.New("hosts 条目已变化，请刷新")
		}
		line := lines[r.Line-1]
		entry, ok := hostsMapping(line, r.Line)
		if !ok {
			return nil, errors.New("请选择有效的 hosts 映射条目")
		}
		if r.Action == "hostsRemove" {
			lines[r.Line-1] = ""
		} else if entry.Enabled != r.Enabled {
			stripped := strings.TrimLeft(line, " \t")
			indent := line[:len(line)-len(stripped)]
			if r.Enabled {
				lines[r.Line-1] = indent + strings.TrimPrefix(stripped, "#")
			} else {
				lines[r.Line-1] = indent + "#" + stripped
			}
		}
		body = strings.Join(lines, "")
	default:
		return nil, errors.New("未知 hosts 操作")
	}
	return []byte(bom + body), nil
}
