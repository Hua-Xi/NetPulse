// Package playbook runs a fixed vocabulary of read-only site checks, in order.
package playbook

import (
	"context"
	"errors"
	"netpulse/internal/storage"
	"strings"
	"time"
	"unicode"
)

type Book struct {
	Name  string   `json:"name"`
	Steps []string `json:"steps"`
}
type Row struct {
	Step   string `json:"step"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}
type Report struct {
	Name  string `json:"name"`
	Rows  []Row  `json:"rows"`
	Brief string `json:"brief"`
}

func Builtins() []Book {
	return []Book{{"办公网打不开网页排查", []string{"health", "blame"}}, {"监控跳帧/卡顿排查", []string{"blame", "radar", "snmp"}}, {"新机柜上线快速验收", []string{"health", "discover", "radar", "snmp"}}}
}

var titles = map[string]string{"health": "五步体检", "discover": "直连网段找设备", "blame": "分层诊断", "radar": "二层雷达", "snmp": "交换机端口体检"}

func (b Book) Validate() error {
	if b.Name != strings.TrimSpace(b.Name) || len([]rune(b.Name)) < 1 || len([]rune(b.Name)) > 48 || strings.IndexFunc(b.Name, unicode.IsControl) >= 0 || len(b.Steps) < 1 || len(b.Steps) > 12 {
		return errors.New("请填写剧本名和 1–12 个检查步骤")
	}
	for _, s := range b.Steps {
		if titles[s] == "" {
			return errors.New("剧本含有不支持的检查步骤")
		}
	}
	return nil
}
func Save(ctx context.Context, db *storage.Store, b Book) error {
	if e := b.Validate(); e != nil {
		return e
	}
	for _, v := range Builtins() {
		if v.Name == b.Name {
			return errors.New("请换个名字保存自定义剧本")
		}
	}
	if db == nil {
		return errors.New("现场数据库不可用")
	}
	return db.PutDocument(ctx, "playbook", b.Name, b)
}
func Custom(ctx context.Context, db *storage.Store) ([]Book, error) {
	if db == nil {
		return nil, errors.New("现场数据库不可用")
	}
	names, e := db.DocumentNames(ctx, "playbook")
	if e != nil {
		return nil, e
	}
	var all []Book
	for _, n := range names {
		var b Book
		if e = db.Document(ctx, "playbook", n, &b); e != nil {
			return nil, e
		}
		if e = b.Validate(); e != nil {
			return nil, e
		}
		all = append(all, b)
	}
	return all, nil
}
func List(ctx context.Context, db *storage.Store) ([]Book, error) {
	c, e := Custom(ctx, db)
	return append(Builtins(), c...), e
}
func Run(ctx context.Context, b Book, do func(context.Context, string) (string, string), notify func(Row)) (Report, error) {
	r := Report{Name: b.Name}
	if e := b.Validate(); e != nil {
		return r, e
	}
	lines := []string{b.Name}
	for _, s := range b.Steps {
		if e := ctx.Err(); e != nil {
			return r, e
		}
		c, stop := context.WithTimeout(ctx, 25*time.Second)
		level, msg := do(c, s)
		if c.Err() != nil {
			level = "yellow"
			msg = "本步已停止或超时"
		}
		stop()
		row := Row{titles[s], level, msg}
		r.Rows = append(r.Rows, row)
		if notify != nil {
			notify(row)
		}
		lines = append(lines, map[string]string{"green": "🟢", "yellow": "🟡", "red": "🔴"}[level]+" "+row.Step+" · "+msg)
		r.Brief = strings.Join(lines, "\n")
	}
	return r, ctx.Err()
}
