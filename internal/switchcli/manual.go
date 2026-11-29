package switchcli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"netpulse/data"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type ManualEntry struct {
	ID       string   `json:"id"`
	Vendor   string   `json:"vendor"`
	Title    string   `json:"title"`
	Keywords []string `json:"keywords"`
	Commands []string `json:"commands"`
	Notes    string   `json:"notes"`
}

var catalog = func() []ManualEntry {
	var entries []ManualEntry
	if e := json.Unmarshal(data.SwitchManual, &entries); e != nil {
		panic(e)
	}
	return entries
}()

func SearchManual(vendor, keyword string) []ManualEntry {
	result := []ManualEntry{}
	terms := strings.Fields(strings.ToLower(keyword))
	for _, entry := range catalog {
		if vendor != "" && vendor != entry.Vendor {
			continue
		}
		hay := strings.ToLower(strings.Join([]string{entry.Title, entry.Notes, strings.Join(entry.Keywords, " "), strings.Join(entry.Commands, " ")}, " "))
		ok := true
		for _, q := range terms {
			if !strings.Contains(hay, q) {
				ok = false
				break
			}
		}
		if ok {
			entry.Commands = append([]string(nil), entry.Commands...)
			entry.Keywords = append([]string(nil), entry.Keywords...)
			result = append(result, entry)
		}
	}
	return result
}

type ManualFile struct {
	Root int    `json:"root"`
	Name string `json:"name"`
}

var unsafeManual = errors.New("只能打开 manuals 目录内的本地 PDF、MD 或 TXT 文件")

func localName(name string) bool {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:\x00") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf", ".txt", ".md":
		return true
	}
	return false
}

// Check every ancestor, including the user-supplied portable directory.
func localPath(root string) (string, error) {
	if root == "" || strings.HasPrefix(root, `\\`) {
		return "", unsafeManual
	}
	p, err := filepath.Abs(filepath.Join(root, "manuals"))
	if err != nil {
		return "", err
	}
	for cur := p; ; cur = filepath.Dir(cur) {
		fi, e := os.Lstat(cur)
		if e != nil {
			return "", e
		}
		if !fi.IsDir() || linked(fi) {
			return "", unsafeManual
		}
		if filepath.Dir(cur) == cur {
			break
		}
	}
	return p, nil
}
func modelMatch(name, model string) bool {
	name = strings.ToLower(name)
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "" || strings.Contains(name, model) {
		return true
	}
	for _, token := range strings.FieldsFunc(model, func(r rune) bool { return r == '-' || r == ' ' }) {
		if len(token) >= 4 && strings.ContainsAny(token, "0123456789") && strings.Contains(name, token) {
			return true
		}
	}
	return false
}
func LocalManuals(roots []string, model string) ([]ManualFile, error) {
	out := []ManualFile{}
	seen := map[string]bool{}
	for i, r := range roots {
		p, e := localPath(r)
		if errors.Is(e, fs.ErrNotExist) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if seen[strings.ToLower(p)] {
			continue
		}
		seen[strings.ToLower(p)] = true
		list, e := os.ReadDir(p)
		if e != nil {
			return nil, e
		}
		for _, f := range list {
			if !localName(f.Name()) || !modelMatch(f.Name(), model) {
				continue
			}
			fi, e := f.Info()
			if e == nil && fi.Mode().IsRegular() && !linked(fi) {
				out = append(out, ManualFile{i, f.Name()})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
func OpenManual(roots []string, index int, name string) error {
	if index < 0 || index >= len(roots) || !localName(name) {
		return unsafeManual
	}
	dir, e := localPath(roots[index])
	if e != nil {
		return e
	}
	p := filepath.Join(dir, name)
	fi, e := os.Lstat(p)
	if e != nil {
		return e
	}
	if !fi.Mode().IsRegular() || linked(fi) {
		return unsafeManual
	}
	return launchManual(p)
}
