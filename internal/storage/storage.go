// Package storage keeps completed session snapshots in a local SQLite file.
// Invalid or newer databases are reported without deleting or replacing them.
package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const MaxPayloadBytes = 10 * 1024 * 1024
const schemaVersion = 2

var ErrCorruptPayload = errors.New("历史记录 JSON 已损坏，原始数据库已保留")

type Record struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Target     string `json:"target"`
	State      string `json:"state"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	Payload    string `json:"payload,omitempty"`
}

type Store struct {
	snapshot  *sql.Tx
	db        *sql.DB
	projectID string
	readonly  bool
}

// Open creates a database parent directory when needed. The path is a literal
// local filename, not a caller-supplied SQLite URI. An empty path is rejected.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("数据库路径不能为空")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("解析数据库路径：%w", err)
	}
	if err = os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, fmt.Errorf("创建数据目录：%w", err)
	}
	uriPath := filepath.ToSlash(abs)
	// A drive-letter path needs a leading slash in a file URI; file://C:/...
	// is interpreted as an authority and fails in SQLite on Windows.
	if filepath.VolumeName(abs) != "" && !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("打开历史数据库：%w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{db: db, projectID: PathID(abs)}
	if err = s.initialize(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) initialize() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, query := range []string{"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON"} {
		if _, err := s.db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("初始化 SQLite（未覆盖原文件）：%w", err)
		}
	}
	var version int
	if err := s.reader().QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("读取数据库版本：%w", err)
	}
	if version > schemaVersion {
		return fmt.Errorf("数据库版本 %d 高于当前支持版本 %d，请使用新版软件打开", version, schemaVersion)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY, kind TEXT NOT NULL, target TEXT NOT NULL,
		state TEXT NOT NULL, started_at TEXT NOT NULL, finished_at TEXT NOT NULL,
		payload TEXT NOT NULL CHECK(length(payload)<=10485760)
	)`); err != nil {
		return fmt.Errorf("创建会话表：%w", err)
	}
	if _, err = tx.ExecContext(ctx, "CREATE INDEX IF NOT EXISTS sessions_started ON sessions(started_at DESC)"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS documents (kind TEXT NOT NULL, name TEXT NOT NULL, body BLOB NOT NULL, PRIMARY KEY (kind,name))"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS scan_reports(id TEXT PRIMARY KEY,observed TEXT NOT NULL,source TEXT NOT NULL,hosts INTEGER NOT NULL,services INTEGER NOT NULL,body BLOB NOT NULL)"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS scan_hosts(report TEXT NOT NULL, seq INTEGER NOT NULL, body BLOB NOT NULL, PRIMARY KEY(report,seq))"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "CREATE INDEX IF NOT EXISTS scan_reports_time ON scan_reports(observed DESC,id DESC)"); err != nil {
		return err
	}
	for _, q := range []string{
		"CREATE TABLE IF NOT EXISTS inventory_assets(k TEXT PRIMARY KEY,ip TEXT,body BLOB NOT NULL)",
		"CREATE INDEX IF NOT EXISTS inventory_ip ON inventory_assets(ip)",
		"CREATE TABLE IF NOT EXISTS inventory_heads(scope TEXT PRIMARY KEY,id TEXT NOT NULL)",
		"CREATE TABLE IF NOT EXISTS inventory_diffs(seq INTEGER PRIMARY KEY,report TEXT UNIQUE NOT NULL,body BLOB NOT NULL)",
		"CREATE TABLE IF NOT EXISTS inspection_log(seq INTEGER PRIMARY KEY,created TEXT NOT NULL,plan TEXT NOT NULL,report TEXT NOT NULL,message TEXT NOT NULL)",
	} {
		if _, err = tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS projects(id TEXT PRIMARY KEY,name TEXT NOT NULL,site_note TEXT NOT NULL,created_at TEXT NOT NULL,updated_at TEXT NOT NULL)"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO projects VALUES('default','默认现场','',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)"); err != nil {
		return err
	}
	{
		id := s.projectID
		if !validID(id) {
			return errors.New("无效项目路径")
		}
		for _, table := range []string{"sessions", "documents", "scan_reports", "scan_hosts", "inventory_assets", "inventory_heads", "inventory_diffs", "inspection_log"} {
			var exists int
			if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM pragma_table_info(?) WHERE name='project_id'", table).Scan(&exists); err != nil {
				return err
			}
			if exists > 0 {
				continue
			}
			if _, err = tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN project_id TEXT NOT NULL DEFAULT '"+id+"' CHECK(project_id='"+id+"')"); err != nil {
				return err
			}
		}
	}
	if _, err = tx.ExecContext(ctx, "PRAGMA user_version=2"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func validate(r Record) error {
	if strings.TrimSpace(r.ID) == "" || len(r.ID) > 128 {
		return errors.New("会话 ID 为空或过长")
	}
	switch r.Kind {
	case "ping", "mtr", "mtu", "size", "sweep":
	default:
		return errors.New("未知会话类型")
	}
	if strings.TrimSpace(r.Target) == "" || len(r.Target) > 2048 {
		return errors.New("会话目标为空或过长")
	}
	switch r.State {
	case "running", "completed", "cancelled", "failed":
	default:
		return errors.New("未知会话状态")
	}
	for _, value := range []string{r.StartedAt, r.FinishedAt} {
		if value == "" {
			continue
		}
		if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
			return errors.New("会话时间格式无效")
		}
	}
	if r.StartedAt == "" {
		return errors.New("会话开始时间不能为空")
	}
	return validatePayload(r.Payload)
}

func validatePayload(payload string) error {
	if len(payload) > MaxPayloadBytes {
		return errors.New("会话快照超过 10 MiB 上限")
	}
	data := bytes.TrimSpace([]byte(payload))
	if len(data) == 0 || data[0] != '{' || !json.Valid(data) {
		return ErrCorruptPayload
	}
	return nil
}

func (s *Store) SaveSession(r Record) error {
	if err := validate(r); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions
		(id,kind,target,state,started_at,finished_at,payload) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET kind=excluded.kind,target=excluded.target,
		state=excluded.state,started_at=excluded.started_at,finished_at=excluded.finished_at,payload=excluded.payload`,
		r.ID, r.Kind, r.Target, r.State, r.StartedAt, r.FinishedAt, r.Payload)
	if err != nil {
		return fmt.Errorf("保存历史记录：%w", err)
	}
	return nil
}

// ListSessions returns only metadata; payloads are loaded explicitly through
// GetSession to avoid reading large chart histories on every list refresh.
func (s *Store) ListSessions(limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := s.reader().QueryContext(ctx, `SELECT id,kind,target,state,started_at,finished_at
		FROM sessions ORDER BY started_at DESC,id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("读取历史列表：%w", err)
	}
	defer rows.Close()
	result := []Record{}
	for rows.Next() {
		var r Record
		if err = rows.Scan(&r.ID, &r.Kind, &r.Target, &r.State, &r.StartedAt, &r.FinishedAt); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (s *Store) GetSession(id string) (Record, error) {
	var r Record
	if id == "" || len(id) > 128 {
		return r, errors.New("会话 ID 无效")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := s.reader().QueryRowContext(ctx, `SELECT id,kind,target,state,started_at,finished_at,payload FROM sessions WHERE id=?`, id).
		Scan(&r.ID, &r.Kind, &r.Target, &r.State, &r.StartedAt, &r.FinishedAt, &r.Payload)
	if err != nil {
		return r, err
	}
	if err = validatePayload(r.Payload); err != nil {
		return Record{}, err
	}
	return r, nil
}

func OpenReadOnly(path string) (*Store, error) {
	abs, e := filepath.Abs(path)
	if e != nil {
		return nil, e
	}
	if _, e = os.Stat(abs); e != nil {
		return nil, e
	}
	p := filepath.ToSlash(abs)
	if filepath.VolumeName(abs) != "" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	if e = db.Ping(); e != nil {
		db.Close()
		return nil, e
	}
	return &Store{db: db, readonly: true}, nil
}
