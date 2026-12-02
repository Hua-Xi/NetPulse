// SPDX-License-Identifier: GPL-3.0-only
package playbook

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// Library lives beside the site database, independent of the current WebView origin.
type Library struct{ Dir string }

type libraryFile struct {
	Trees  []Tree          `json:"trees"`
	Legacy map[string]bool `json:"legacy,omitempty"`
}
type LibraryResult struct {
	Names      []string `json:"names"`
	Matches    []string `json:"matches"`
	Issues     []string `json:"issues"`
	Duplicates int      `json:"duplicates"`
}

func Digest(t Tree) string {
	raw, _ := json.Marshal(t)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (l Library) read() (libraryFile, error) {
	v := libraryFile{Trees: []Tree{}, Legacy: map[string]bool{}}
	raw, err := os.ReadFile(filepath.Join(l.Dir, "playbook-library.json"))
	if errors.Is(err, os.ErrNotExist) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	if err = json.Unmarshal(raw, &v); err != nil || v.Trees == nil {
		return v, errors.New("剧本库读取失败，已保留原文件")
	}
	if v.Legacy == nil {
		v.Legacy = map[string]bool{}
	}
	for _, t := range v.Trees {
		if err = t.Validate(); err != nil {
			return v, fmt.Errorf("剧本库校验失败：%w", err)
		}
	}
	return v, nil
}

func (l Library) List() ([]Tree, error) {
	v, err := l.read()
	return v.Trees, err
}

func (l Library) write(v libraryFile) error {
	f, err := os.CreateTemp(l.Dir, ".playbook-library-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = json.NewEncoder(f).Encode(v); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, filepath.Join(l.Dir, "playbook-library.json"))
}

func copyName(name string, i int) string {
	suffix := fmt.Sprintf("（副本 %d）", i)
	for len(name+suffix) > 128 || utf8.RuneCountInString(name+suffix) > 64 {
		_, n := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-n]
	}
	return name + suffix
}

// A native migration receipt is saved in the same atomic write as its contents.
// A retry after an interrupted Android acknowledgement cannot resurrect an edited copy.
func (l Library) Merge(raw []json.RawMessage, legacy bool, base string) (LibraryResult, error) {
	out := LibraryResult{Names: []string{}, Matches: []string{}, Issues: []string{}}
	if base != "" && len(raw) != 1 {
		return out, errors.New("一次只能更新一份已打开的剧本")
	}
	release, err := lockLibrary(filepath.Join(l.Dir, ".playbook-library.lock"))
	if err != nil {
		return out, err
	}
	defer release()
	file, err := l.read()
	if err != nil {
		return out, err
	}
	builtin, err := BuiltinTrees()
	if err != nil {
		return out, err
	}
	byName := make(map[string]Tree, len(builtin)+len(file.Trees))
	for _, t := range builtin {
		byName[t.Name] = t
	}
	indices := make(map[string]int, len(file.Trees))
	for i, t := range file.Trees {
		indices[t.Name] = i
		byName[t.Name] = t
	}
	changed := false
	for i, body := range raw {
		t, e := ParseTree(body)
		if e != nil {
			out.Issues = append(out.Issues, fmt.Sprintf("第 %d 份：%v", i+1, e))
			continue
		}
		hash := Digest(t)
		if base != "" {
			pos, ok := indices[t.Name]
			if !ok || Digest(file.Trees[pos]) != base {
				return LibraryResult{}, errors.New("剧本版本已变化，请重新打开或改名另存")
			}
			file.Trees[pos] = t
			out.Names = append(out.Names, t.Name)
			changed = true
			continue
		}
		if legacy && file.Legacy[hash] {
			out.Duplicates++
			continue
		}
		original := t.Name
		for j := 2; ; j++ {
			existing, taken := byName[t.Name]
			if !taken {
				indices[t.Name] = len(file.Trees)
				file.Trees = append(file.Trees, t)
				byName[t.Name] = t
				changed = true
				out.Names = append(out.Names, t.Name)
				break
			}
			if Digest(existing) == Digest(t) {
				out.Matches = append(out.Matches, t.Name)
				out.Duplicates++
				break
			}
			t.Name = copyName(original, j)
		}
		if legacy {
			file.Legacy[hash] = true
			changed = true
		}
	}
	if changed {
		if err = l.write(file); err != nil {
			return LibraryResult{}, err
		}
	}
	return out, nil
}
