// SPDX-License-Identifier: GPL-3.0-only
package rectify

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Schema  = "netpulse.rectifications/1"
	MaxFile = 3 << 20
)

type File struct {
	Schema string `json:"schema"`
	Site   string `json:"site"`
	Items  []Item `json:"items"`
}
type Conflict struct {
	Local    Item `json:"local"`
	Incoming Item `json:"incoming"`
}
type Preview struct {
	Site      string     `json:"site"`
	Added     []Item     `json:"added"`
	Repeated  int        `json:"repeated"`
	Conflicts []Conflict `json:"conflicts"`
}

func (b Board) Export(site string, revision string) (string, error) {
	if revision == "" || revision != b.Revision {
		return "", errors.New("现场或清单已更新，请先刷新")
	}
	if len(b.Items) == 0 {
		return "", errors.New("还没有可导出的整改记录")
	}
	f := File{Schema: Schema, Site: clean(site), Items: append([]Item{}, b.Items...)}
	if e := f.validate(); e != nil {
		return "", e
	}
	data, e := json.Marshal(f)
	if e != nil || len(data) > MaxFile {
		return "", errors.New("整改单超过 3 MiB，请先整理记录")
	}
	return string(data), nil
}
func (f *File) validate() error {
	if f.Schema != Schema || len(f.Items) == 0 || len(f.Items) > Limit {
		return errors.New("请选择包含 1–500 条记录的网脉整改单")
	}
	f.Site = clean(f.Site)
	if f.Site == "" || utf8.RuneCountInString(f.Site) > 80 || sensitive.MatchString(f.Site) {
		return errors.New("整改单现场名称无效或含敏感信息")
	}
	ids := map[string]bool{}
	for k := range f.Items {
		v := &f.Items[k]
		if e := v.validate(); e != nil {
			return e
		}
		if _, e := hex.DecodeString(v.ID); e != nil || len(v.ID) != 24 || strings.ToLower(v.ID) != v.ID || ids[v.ID] {
			return errors.New("整改记录编号无效或重复，请从原现场重新导出")
		}
		ids[v.ID] = true
		for _, at := range []string{v.CreatedAt, v.UpdatedAt} {
			if _, e := time.Parse(time.RFC3339Nano, at); e != nil || len(at) > 40 {
				return errors.New("整改记录时间无效")
			}
		}
	}
	return nil
}
func ParseFile(raw string) (File, error) {
	var f File
	if len(raw) > MaxFile || !utf8.ValidString(raw) {
		return f, errors.New("请选择不超过 3 MiB 的 UTF-8 整改单")
	}
	d := json.NewDecoder(strings.NewReader(strings.TrimPrefix(raw, "\ufeff")))
	d.DisallowUnknownFields()
	if e := d.Decode(&f); e != nil || d.Decode(new(any)) != io.EOF {
		return File{}, errors.New("无法识别整改单，请使用网脉导出的 .netpulse-issues.json 文件")
	}
	if e := f.validate(); e != nil {
		return File{}, e
	}
	return f, nil
}
func (b Board) Preview(revision, raw string) (Preview, error) {
	if revision == "" || revision != b.Revision {
		return Preview{}, errors.New("现场或整改清单已变化，请刷新后再导入")
	}
	f, e := ParseFile(raw)
	if e != nil {
		return Preview{}, e
	}
	p := Preview{Site: f.Site, Added: []Item{}, Conflicts: []Conflict{}}
	index := make(map[string]Item, len(b.Items))
	for _, i := range b.Items {
		index[i.ID] = i
	}
	for _, v := range f.Items {
		old, exists := index[v.ID]
		if !exists {
			p.Added = append(p.Added, v)
			continue
		}
		if old.CreatedAt != v.CreatedAt {
			return Preview{}, errors.New("同一编号对应不同创建时间，已停止导入")
		}
		// Clock differences must never choose a winner automatically.
		check := v
		check.UpdatedAt = old.UpdatedAt
		if check == old {
			p.Repeated++
			continue
		}
		p.Conflicts = append(p.Conflicts, Conflict{Local: old, Incoming: v})
	}
	if len(b.Items)+len(p.Added) > Limit {
		return Preview{}, errors.New("合并后超过 500 条，请先整理当前现场的记录")
	}
	return p, nil
}
func (b Board) merge(edit Edit) ([]Item, error) {
	p, e := b.Preview(edit.Revision, edit.Transfer)
	if e != nil {
		return nil, e
	}
	if edit.Remove || edit.Item.ID != "" || len(edit.Replace) > len(p.Conflicts) {
		return nil, errors.New("请重新选择需要更新的记录")
	}
	available := make(map[string]Item, len(p.Conflicts))
	for _, v := range p.Conflicts {
		available[v.Incoming.ID] = v.Incoming
	}
	confirmed := make(map[string]Item, len(edit.Replace))
	for _, id := range edit.Replace {
		v, ok := available[id]
		if !ok {
			return nil, errors.New("导入选择已失效，请重新核对")
		}
		confirmed[id] = v
		delete(available, id)
	}
	out := append(make([]Item, 0, len(b.Items)+len(p.Added)), p.Added...)
	for _, v := range b.Items {
		if replacement, ok := confirmed[v.ID]; ok {
			v = replacement
		}
		out = append(out, v)
	}
	return out, nil
}
