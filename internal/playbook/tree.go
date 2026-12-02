package playbook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"netpulse/internal/storage"
	"netpulse/playbooks"
	"regexp"
	"strings"
	"sync"
	"unicode"
)

const TreeSchema = "netpulse.playbook/1"
const MaxTreeBytes = 128 << 10

type Tree struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Start  string `json:"start"`
	Nodes  []Node `json:"nodes"`
}
type Params struct {
	Target       string `json:"target,omitempty"`
	Port         int    `json:"port,omitempty"`
	URL          string `json:"url,omitempty"`
	DNS          string `json:"dns,omitempty"`
	Match        string `json:"match,omitempty"`
	ExpectStatus int    `json:"expectStatus,omitempty"`
	Size         int    `json:"size,omitempty"`
	TimeoutSec   int    `json:"timeoutSec,omitempty"`
	Note         string `json:"note,omitempty"`
}
type Node struct {
	Params       *Params  `json:"params,omitempty"`
	Instructions string   `json:"instructions,omitempty"`
	AIHandoff    bool     `json:"ai_handoff,omitempty"`
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	Title        string   `json:"title"`
	Action       string   `json:"action,omitempty"`
	Routes       []Route  `json:"routes,omitempty"`
	Choices      []Choice `json:"choices,omitempty"`
	Steps        []string `json:"steps,omitempty"`
}
type Route struct {
	Status string `json:"status,omitempty"`
	Match  string `json:"match,omitempty"`
	Next   string `json:"next"`
}
type Choice struct {
	Label string `json:"label"`
	Next  string `json:"next"`
}
type Observation struct {
	Next     string `json:"next"`
	Status   string `json:"status"`
	Evidence string `json:"evidence"`
}

var allowedActions = map[string]bool{"health": true, "dhcp_rogue": true, "cloud_check": true, "dns_race": true, "discover": true, "scan": true, "radar": true, "snmp": true, "port_check": true, "ssl_check": true, "ping_check": true, "http_check": true, "arp_guard": true, "ghost_sample": true, "mtr": true, "snmp_ddm": true, "mactrace": true, "cctv_check": true, "nvr_check": true, "printer_check": true, "office_check": true, "wifi_check": true}
var identifier = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_-]{0,47}$")

func clean(s string, maxRunes int) bool {
	return s != "" && strings.TrimSpace(s) == s && len([]rune(s)) <= maxRunes && strings.IndexFunc(s, unicode.IsControl) < 0
}
func ParseTree(raw []byte) (Tree, error) {
	var t Tree
	if len(raw) > MaxTreeBytes {
		return t, errors.New("剧本超过 128 KiB")
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return t, fmt.Errorf("剧本格式不对：%w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return t, errors.New("剧本末尾还有多余内容")
	}
	return t, t.Validate()
}
func (t Tree) Validate() error {
	if (t.Schema != TreeSchema && t.Schema != "netpulse.playbook/2") || !clean(t.Name, 64) || len(t.Name) > 128 || len(t.Nodes) < 1 || len(t.Nodes) > 48 {
		return errors.New("请使用 netpulse.playbook/1 格式，包含 1–48 个节点")
	}
	edges := map[string][]string{}
	for _, n := range t.Nodes {
		if n.ID == t.Start && n.Type != "probe" {
			return errors.New("请用自动检查作为起点，先让电脑查")
		}
		if _, ok := edges[n.ID]; ok || !identifier.MatchString(n.ID) || !clean(n.Title, 160) {
			return errors.New("节点编号重复、格式错误或缺少标题")
		}
		edges[n.ID] = nil
		if err := n.ValidateCard(); err != nil {
			return err
		}
		switch n.Type {
		case "probe":
			if !allowedActions[n.Action] || len(n.Routes) < 1 || len(n.Routes) > 8 || len(n.Choices)+len(n.Steps) != 0 {
				return errors.New("检查节点只能使用白名单动作和 1–8 条分支")
			}
			for i, r := range n.Routes {
				if r.Status != "" && r.Status != "green" && r.Status != "yellow" && r.Status != "red" {
					return errors.New("不认识这个检查状态")
				}
				if (r.Match == "" && r.Status == "") != (i == len(n.Routes)-1) {
					return errors.New("请把无条件兜底分支放在最后")
				}
				if len(r.Match) > 256 {
					return errors.New("匹配表达式过长")
				}
				if _, err := regexp.Compile(r.Match); err != nil {
					return fmt.Errorf("RE2 表达式无效：%w", err)
				}
				edges[n.ID] = append(edges[n.ID], r.Next)
			}
		case "choice":
			if n.Action != "" || len(n.Steps)+len(n.Routes) != 0 || len(n.Choices) < 2 || len(n.Choices) > 6 {
				return errors.New("现场观察节点需要 2–6 个选项")
			}
			for _, c := range n.Choices {
				if !clean(c.Label, 100) {
					return errors.New("请补全现场选项")
				}
				edges[n.ID] = append(edges[n.ID], c.Next)
			}
		case "ending":
			if n.Action != "" || len(n.Routes)+len(n.Choices) != 0 || len(n.Steps) < 1 || len(n.Steps) > 8 {
				return errors.New("结论节点需要 1–8 条操作建议")
			}
			for _, s := range n.Steps {
				if !clean(s, 240) {
					return errors.New("结论步骤为空或过长")
				}
			}
		default:
			return errors.New("不认识这个节点类型")
		}
	}
	seen := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		next, ok := edges[id]
		if !ok {
			return errors.New("分支指向不存在的节点")
		}
		switch seen[id] {
		case 1:
			return errors.New("剧本里有环路")
		case 2:
			return nil
		}
		seen[id] = 1
		for _, v := range next {
			if e := visit(v); e != nil {
				return e
			}
		}
		seen[id] = 2
		return nil
	}
	if e := visit(t.Start); e != nil {
		return e
	}
	if len(seen) != len(edges) {
		return errors.New("剧本有从起点走不到的节点")
	}
	return nil
}
func (n Node) Follow(status, evidence string) (Observation, error) {
	for _, r := range n.Routes {
		if r.Status != "" && r.Status != status {
			continue
		}
		if r.Match != "" {
			ok, e := regexp.MatchString(r.Match, evidence)
			if e != nil {
				return Observation{}, e
			}
			if !ok {
				continue
			}
		}
		return Observation{r.Next, status, evidence}, nil
	}
	return Observation{}, errors.New("没有匹配的分支")
}
func BuiltinTrees() ([]Tree, error) {
	entries, e := playbooks.Examples.ReadDir(".")
	if e != nil {
		return nil, e
	}
	var trees []Tree
	for _, entry := range entries {
		raw, e := playbooks.Examples.ReadFile(entry.Name())
		if e != nil {
			return nil, e
		}
		t, e := ParseTree(raw)
		if e != nil {
			return nil, e
		}
		trees = append(trees, t)
	}
	return trees, nil
}

const treeKind = "branch-playbook"

var importMu sync.Mutex

func Trees(ctx context.Context, db *storage.Store) ([]Tree, error) {
	all, e := BuiltinTrees()
	if e != nil || db == nil {
		return all, e
	}
	names, e := db.DocumentNames(ctx, treeKind)
	if e != nil {
		return nil, e
	}
	for _, name := range names {
		var t Tree
		if e = db.Document(ctx, treeKind, name, &t); e != nil {
			return nil, e
		}
		if e = t.Validate(); e != nil {
			return nil, e
		}
		all = append(all, t)
	}
	return all, nil
}
func SaveTree(ctx context.Context, db *storage.Store, raw []byte) (Tree, error) {
	return storeTree(ctx, db, raw, false)
}
func UpdateTree(ctx context.Context, db *storage.Store, raw []byte) (Tree, error) {
	return storeTree(ctx, db, raw, true)
}
func storeTree(ctx context.Context, db *storage.Store, raw []byte, replace bool) (Tree, error) {
	t, e := ParseTree(raw)
	if e != nil {
		return t, e
	}
	importMu.Lock()
	defer importMu.Unlock()
	all, e := Trees(ctx, db)
	if e != nil {
		return t, e
	}
	builtins, e := playbooks.Examples.ReadDir(".")
	if e != nil {
		return t, e
	}
	for i, v := range all {
		if v.Name == t.Name {
			if replace && i >= len(builtins) && db != nil {
				return t, db.PutDocument(ctx, treeKind, t.Name, t)
			}
			return t, errors.New("已有同名剧本，请换个名字再导入")
		}
	}
	if db == nil {
		return t, errors.New("现场数据库不可用")
	}
	if len(all)-len(builtins) >= 64 {
		return t, errors.New("每个现场最多保存 64 份社区剧本")
	}
	return t, db.PutDocument(ctx, treeKind, t.Name, t)
}
