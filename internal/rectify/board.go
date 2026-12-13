// SPDX-License-Identifier: GPL-3.0-only

// Package rectify tracks a technician's manual follow-up notes. The desktop and
// Android source packages are independent; keep the board contract identical.
package rectify

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const Limit = 500

type Item struct {
	ID        string `json:"id"`
	Place     string `json:"place"`
	Issue     string `json:"issue"`
	Owner     string `json:"owner"`
	Stage     string `json:"stage"`
	Proof     string `json:"proof"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Board struct {
	Revision string `json:"revision"`
	Items    []Item `json:"items"`
}
type Edit struct {
	Transfer string   `json:"transfer,omitempty"`
	Replace  []string `json:"replace,omitempty"`
	Revision string   `json:"revision"`
	Item     Item     `json:"item"`
	Remove   bool     `json:"remove"`
}

func (i Item) Label() string {
	switch i.Stage {
	case "done":
		return "已复测通过"
	case "retest":
		return "待复测"
	default:
		return "待处理"
	}
}

var sensitive = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://[^/\s]*@|(?:password|passwd|secret|credential|community|token|api[ _-]?key|密码|口令|密钥)\s*[:=： ]+\S+|Bearer\s+\S+|sk-[a-z0-9_-]{8,}|BEGIN .*PRIVATE KEY)`)

func clean(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text))
}
func (i *Item) validate() error {
	i.Place, i.Issue, i.Owner, i.Proof = clean(i.Place), clean(i.Issue), clean(i.Owner), clean(i.Proof)
	if i.Place == "" || i.Issue == "" {
		return errors.New("请填写点位和问题")
	}
	if i.Stage != "open" && i.Stage != "retest" && i.Stage != "done" {
		return errors.New("请选择有效的处理状态")
	}
	if i.Stage == "done" && i.Proof == "" {
		return errors.New("标为复测通过前，请写明复测结果")
	}
	for _, f := range []struct {
		name, value string
		limit       int
	}{{"点位", i.Place, 80}, {"问题", i.Issue, 240}, {"负责人", i.Owner, 40}, {"处理与复测说明", i.Proof, 320}} {
		if !utf8.ValidString(f.value) || utf8.RuneCountInString(f.value) > f.limit {
			return errors.New(f.name + "过长，请缩短后重试")
		}
		if sensitive.MatchString(f.value) {
			return errors.New("请移除密码、令牌或含凭据的地址，再保存整改记录")
		}
	}
	return nil
}

// New derives a revision from both the site and the content, including for a
// previously empty list. Never put the private scope itself into an export.
func New(scope string, items []Item) Board {
	if items == nil {
		items = []Item{}
	}
	data, _ := json.Marshal(items)
	sum := sha256.Sum256(append([]byte(scope+"\x00"), data...))
	return Board{Revision: hex.EncodeToString(sum[:]), Items: items}
}
func (b Board) Apply(edit Edit) ([]Item, error) {
	if edit.Revision == "" || edit.Revision != b.Revision {
		return nil, errors.New("现场或整改记录已变化，请刷新后核对再保存")
	}
	if edit.Transfer != "" {
		return b.merge(edit)
	}
	if len(edit.Replace) > 0 {
		return nil, errors.New("请选择原整改单后再确认替换")
	}
	i := edit.Item
	pos := -1
	if i.ID != "" {
		for k, v := range b.Items {
			if v.ID == i.ID {
				pos = k
				break
			}
		}
		if pos < 0 {
			return nil, errors.New("该条记录已不存在，请刷新清单")
		}
	}
	out := append([]Item{}, b.Items...)
	if edit.Remove {
		if pos < 0 {
			return nil, errors.New("请选择要删除的记录")
		}
		return append(out[:pos], out[pos+1:]...), nil
	}
	if e := i.validate(); e != nil {
		return nil, e
	}
	i.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if pos >= 0 {
		if i.Stage == "done" && b.Items[pos].Stage != "done" && i.Proof == b.Items[pos].Proof {
			return nil, errors.New("请补充本次复测结果，再标为通过")
		}
		i.CreatedAt = b.Items[pos].CreatedAt
		out[pos] = i
		return out, nil
	}
	if len(out) >= Limit {
		return nil, errors.New("每个现场最多保存 500 条整改记录，请先整理已完成事项")
	}
	var id [12]byte
	if _, e := rand.Read(id[:]); e != nil {
		return nil, e
	}
	i.ID = hex.EncodeToString(id[:])
	i.CreatedAt = i.UpdatedAt
	return append([]Item{i}, out...), nil
}
