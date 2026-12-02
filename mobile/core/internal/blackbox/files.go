// Package blackbox keeps field recordings in private app storage until explicitly exported.
package blackbox

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"netpulse.mobile/internal/ghostloss"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const fileLimit = 3 << 20
const maxRecords = 20

type Entry struct {
	ID      string `json:"id"`
	SavedAt int64  `json:"savedAt"`
	Bytes   int64  `json:"bytes"`
}
type Archive struct {
	dir string
	mu  sync.Mutex
}

func NewArchive(dir string) *Archive { return &Archive{dir: filepath.Join(dir, "measure-records")} }

var validID = regexp.MustCompile(`^[0-9]{13}-[0-9a-f]{16}$`)

func (a *Archive) list() ([]Entry, error) {
	ds, err := os.ReadDir(a.dir)
	out := []Entry{}
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		id, ok := strings.CutSuffix(d.Name(), ".json")
		if !ok || !validID.MatchString(id) || !d.Type().IsRegular() {
			continue
		}
		info, e := d.Info()
		if e != nil {
			return nil, e
		}
		out = append(out, Entry{id, info.ModTime().UnixMilli(), info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}
func (a *Archive) List() ([]Entry, error) { a.mu.Lock(); defer a.mu.Unlock(); return a.list() }
func (a *Archive) Save(r ghostloss.Report) (Entry, error) {
	clean, err := ghostloss.Project(r, false)
	if err != nil {
		return Entry{}, err
	}
	data, err := json.Marshal(clean)
	if err != nil || len(data) > fileLimit {
		return Entry{}, errors.New("记录超过大小限制")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err = os.MkdirAll(a.dir, 0700); err != nil {
		return Entry{}, err
	}
	old, err := a.list()
	if err != nil {
		return Entry{}, err
	}
	if len(old) >= maxRecords {
		return Entry{}, errors.New("已存满 20 份记录，请先删除不用的记录")
	}
	nonce := [8]byte{}
	if _, err = rand.Read(nonce[:]); err != nil {
		return Entry{}, err
	}
	now := time.Now().UnixMilli()
	id := fmt.Sprintf("%013d-%s", now, hex.EncodeToString(nonce[:]))
	f, err := os.CreateTemp(a.dir, ".capture-")
	if err != nil {
		return Entry{}, err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return Entry{}, err
	}
	if closeErr != nil {
		return Entry{}, closeErr
	}
	if err = os.Rename(f.Name(), filepath.Join(a.dir, id+".json")); err != nil {
		return Entry{}, err
	}
	return Entry{id, now, int64(len(data))}, nil
}
func (a *Archive) Read(id string) (ghostloss.Report, error) {
	if !validID.MatchString(id) {
		return ghostloss.Report{}, errors.New("请选择已保存的记录")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	f, err := os.Open(filepath.Join(a.dir, id+".json"))
	if err != nil {
		return ghostloss.Report{}, errors.New("找不到记录")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, fileLimit+1))
	if err != nil || len(b) > fileLimit {
		return ghostloss.Report{}, errors.New("记录无法读取")
	}
	var r ghostloss.Report
	if err = json.Unmarshal(b, &r); err != nil {
		return ghostloss.Report{}, errors.New("记录格式错误")
	}
	return ghostloss.Project(r, false)
}
func (a *Archive) Remove(id string) error {
	if !validID.MatchString(id) {
		return errors.New("请选择已保存的记录")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return os.Remove(filepath.Join(a.dir, id+".json"))
}
