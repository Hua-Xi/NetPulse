package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type Project struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SiteNote  string `json:"siteNote"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

var siteID = regexp.MustCompile("^[0-9a-f]{32}$")

func validID(id string) bool { return id == "default" || siteID.MatchString(id) }
func SiteDirectory(root, id string) (string, error) {
	if !validID(id) {
		return "", errors.New("无效现场编号")
	}
	if id == "default" {
		return root, nil
	}
	return filepath.Join(root, "projects", id), nil
}
func ActiveID(root string) string {
	b, e := os.ReadFile(filepath.Join(root, "active-project"))
	if e == nil && validID(strings.TrimSpace(string(b))) {
		return strings.TrimSpace(string(b))
	}
	return "default"
}
func ActiveDir(root string) string { p, _ := SiteDirectory(root, ActiveID(root)); return p }
func PathID(path string) string {
	d := filepath.Dir(path)
	if filepath.Base(filepath.Dir(d)) == "projects" && siteID.MatchString(filepath.Base(d)) {
		return filepath.Base(d)
	}
	return "default"
}
func (c *Store) Project(ctx context.Context, id string) (p Project, e error) {
	if c == nil {
		return p, errors.New("现场数据库不可用")
	}
	e = c.db.QueryRowContext(ctx, "SELECT id,name,site_note,created_at,updated_at FROM projects WHERE id=?", id).Scan(&p.ID, &p.Name, &p.SiteNote, &p.CreatedAt, &p.UpdatedAt)
	return
}
func (c *Store) Projects(ctx context.Context) ([]Project, error) {
	if c == nil {
		return nil, errors.New("现场数据库不可用")
	}
	rows, e := c.db.QueryContext(ctx, "SELECT id,name,site_note,created_at,updated_at FROM projects ORDER BY created_at,id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		if e = rows.Scan(&p.ID, &p.Name, &p.SiteNote, &p.CreatedAt, &p.UpdatedAt); e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func projectMeta(name, note string) error {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 80 || utf8.RuneCountInString(note) > 512 {
		return errors.New("现场名称须为 1–80 字，备注最多 512 字")
	}
	return nil
}
func (c *Store) RenameProject(ctx context.Context, id, name, note string) error {
	if e := projectMeta(name, note); e != nil {
		return e
	}
	r, e := c.db.ExecContext(ctx, "UPDATE projects SET name=?,site_note=?,updated_at=? WHERE id=?", strings.TrimSpace(name), note, time.Now().UTC().Format(time.RFC3339Nano), id)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return e
}
func (c *Store) CreateProject(ctx context.Context, root, name, note string, fill func(*Store) error) (Project, error) {
	if c == nil {
		return Project{}, errors.New("现场数据库不可用")
	}
	if e := projectMeta(name, note); e != nil {
		return Project{}, e
	}
	nonce := make([]byte, 16)
	if _, e := rand.Read(nonce); e != nil {
		return Project{}, e
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	p := Project{hex.EncodeToString(nonce), strings.TrimSpace(name), note, now, now}
	dir, _ := SiteDirectory(root, p.ID)
	if e := os.MkdirAll(filepath.Dir(dir), 0700); e != nil {
		return Project{}, e
	}
	if e := os.Mkdir(dir, 0700); e != nil {
		return Project{}, e
	}
	published := false
	defer func() {
		if !published {
			os.RemoveAll(dir)
		}
	}()
	db, e := Open(filepath.Join(dir, "history.db"))
	if e != nil {
		return Project{}, e
	}
	if fill != nil {
		e = fill(db)
	}
	ce := db.Close()
	if e != nil {
		return Project{}, e
	}
	if ce != nil {
		return Project{}, ce
	}
	_, e = c.db.ExecContext(ctx, "INSERT INTO projects(id,name,site_note,created_at,updated_at) VALUES(?,?,?,?,?)", p.ID, p.Name, p.SiteNote, now, now)
	published = e == nil
	return p, e
}
func SelectProject(root, id string) error {
	if !validID(id) {
		return errors.New("现场编号无效")
	}
	tmp, e := os.CreateTemp(root, ".active-site-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.WriteString(id)
	ce := tmp.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(tmp.Name(), filepath.Join(root, "active-project"))
}
