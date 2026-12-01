// Package switchcli provides a human-operated line console. Only catalogued inspections are exposed by the CLI.
package switchcli

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Protocol    string `json:"protocol"`
	Address     string `json:"address"`
	User        string `json:"user"`
	Baud        int    `json:"baud"`
	Fingerprint string `json:"fingerprint"`
	Remember    bool   `json:"remember"`
}
type KeyCheck struct{ Fingerprint string }

func (e KeyCheck) Error() string { return "请核对交换机 SSH 主机指纹 " + e.Fingerprint }

type sshPipe struct {
	io.Reader
	io.Writer
	client *ssh.Client
}

func (p sshPipe) Close() error { return p.client.Close() }
func keyName(s string) string  { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func dial(ctx context.Context, c Config, password string, db *storage.Store) (io.ReadWriteCloser, error) {
	if c.Protocol == "serial" {
		return serial(c.Address, c.Baud)
	}
	if c.Protocol != "ssh" && c.Protocol != "telnet" {
		return nil, errors.New("请选择 SSH、Telnet 或串口")
	}
	host, port, e := net.SplitHostPort(c.Address)
	n, err := strconv.Atoi(port)
	if e != nil || host == "" || err != nil || n < 1 || n > 65535 {
		return nil, errors.New("请输入主机:端口，IPv6 地址请加方括号")
	}
	if c.Protocol == "ssh" && (db == nil || c.User == "") {
		return nil, errors.New("SSH 需要本地凭据库及用户名")
	}
	addr := net.JoinHostPort(strings.ToLower(host), strconv.Itoa(n))
	conn, e := (&net.Dialer{Timeout: 6 * time.Second}).DialContext(ctx, "tcp", addr)
	if e != nil {
		return nil, e
	}
	if c.Protocol == "telnet" {
		return &telnet{Conn: conn, r: bufio.NewReader(conn)}, nil
	}
	success := false
	defer func() {
		if !success {
			conn.Close()
		}
	}()
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { conn.Close(); close(done) })
	defer func() {
		if !stop() {
			<-done
		}
	}()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	pinName := keyName(addr)
	var pinned string
	if e = db.Document(ctx, "switch-host-key", pinName, &pinned); e != nil && !errors.Is(e, sql.ErrNoRows) {
		return nil, e
	}
	slot := vault.Slot{Namespace: "ssh", Name: keyName(addr + "\x00" + c.User)}
	// Bind saved passwords to the authenticated host key. A replacement host must get a fresh password.
	if password == "" && pinned != "" {
		b, e := slot.Get(ctx, db)
		if e != nil {
			return nil, e
		}
		password = string(b)
		clear(b)
	}
	var seen string
	cfg := &ssh.ClientConfig{User: c.User, Auth: []ssh.AuthMethod{ssh.Password(password)}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		seen = ssh.FingerprintSHA256(key)
		if pinned != "" && pinned != seen {
			return errors.New("SSH 主机指纹与先前记录不同，已停止登录，请现场复核设备身份")
		}
		if seen != pinned && seen != c.Fingerprint {
			return KeyCheck{seen}
		}
		return nil
	}}
	cc, ch, r, e := ssh.NewClientConn(conn, addr, cfg)
	if e != nil {
		return nil, e
	}
	client := ssh.NewClient(cc, ch, r)
	ss, e := client.NewSession()
	if e != nil {
		client.Close()
		return nil, e
	}
	in, e := ss.StdinPipe()
	if e != nil {
		return nil, e
	}
	out, e := ss.StdoutPipe()
	if e != nil {
		return nil, e
	}
	ss.Stderr = io.Discard
	if e = ss.RequestPty("vt100", 48, 140, ssh.TerminalModes{ssh.ECHO: 0}); e != nil {
		return nil, e
	}
	if e = ss.Shell(); e != nil {
		return nil, e
	}
	changes := []storage.DocumentChange{{Kind: "switch-host-key", Name: pinName, Value: seen}}
	if c.Remember && password != "" {
		b, e := vault.Seal([]byte(password))
		if e != nil {
			return nil, e
		}
		e = slot.Commit(ctx, db, b, changes...)
		if e != nil {
			return nil, e
		}
	} else if e = db.UpdateDocuments(ctx, changes...); e != nil {
		return nil, e
	}
	if e = conn.SetDeadline(time.Time{}); e != nil {
		return nil, e
	}
	success = true
	return sshPipe{out, in, client}, nil
}

const journalLimit = 512 << 10

type Session struct {
	ConnectionID string
	Protocol     string
	identity     Identity
	wire         io.ReadWriteCloser
	mu           sync.Mutex
	command      sync.Mutex
	log          []byte
	offset       int64
	done         chan struct{}
	closed       bool
	once         sync.Once
}

func Connect(ctx context.Context, c Config, password string, db *storage.Store) (*Session, error) {
	wire, e := dial(ctx, c, password, db)
	if e != nil {
		return nil, e
	}
	var token [16]byte
	if _, e = rand.Read(token[:]); e != nil {
		wire.Close()
		return nil, e
	}
	s := &Session{ConnectionID: hex.EncodeToString(token[:]), Protocol: c.Protocol, wire: wire, done: make(chan struct{})}
	go s.pump()
	return s, nil
}
func (s *Session) pump() {
	defer close(s.done)
	buf := make([]byte, 4096)
	for {
		n, e := s.wire.Read(buf)
		s.mu.Lock()
		if n > 0 {
			s.log = append(s.log, buf[:n]...)
			if extra := len(s.log) - journalLimit; extra > 0 {
				s.offset += int64(extra)
				s.log = append([]byte(nil), s.log[extra:]...)
			}
		}
		closed := s.closed
		if e != nil {
			s.closed = true
		}
		s.mu.Unlock()
		if closed || e != nil {
			return
		}
	}
}
func (s *Session) Close() {
	s.once.Do(func() { s.mu.Lock(); s.closed = true; s.mu.Unlock(); s.wire.Close(); <-s.done })
}

type View struct {
	Text      string `json:"text"`
	Closed    bool   `json:"closed"`
	Cursor    int64  `json:"cursor"`
	Truncated bool   `json:"truncated"`
}

func (s *Session) View(after int64) View {
	s.mu.Lock()
	defer s.mu.Unlock()
	end := s.offset + int64(len(s.log))
	start := min(end, max(after, s.offset))
	return View{string(s.log[start-s.offset:]), s.closed, end, after < s.offset}
}
func (s *Session) send(line string, approved bool) error {
	risk, e := NeedsApproval(line)
	if e != nil {
		return e
	}
	if risk && !approved {
		return errors.New("命令需要人工确认")
	}
	_, e = io.WriteString(s.wire, line+"\r\n")
	return e
}
func (s *Session) Send(line string, approved bool) error {
	s.command.Lock()
	defer s.command.Unlock()
	timer := time.AfterFunc(5*time.Second, s.Close)
	defer timer.Stop()
	return s.send(line, approved)
}

var prompt = regexp.MustCompile(`(?:[>#\]]|\[Y/N\][:?]?|\[yes/no\][:?]?)\s*$`)
var pager = regexp.MustCompile(`(?i)(?:--+\s*more\s*--+|---- more ----)\s*$`)
var deviceConfirmation = regexp.MustCompile(`(?i)\[(?:y/n|yes/no)\]\s*[:?]?\s*$`)
var badCommand = regexp.MustCompile(`(?im)^\s*(?:%\s*(?:invalid|unknown|error|incomplete|ambiguous)|error:|unrecognized command|permission denied)`)

func (s *Session) wait(ctx context.Context, start int64) (string, error) {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	var pageAt int64 = -1
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
			v := s.View(start)
			if v.Truncated {
				return "", errors.New("输出超出缓冲上限")
			}
			if badCommand.MatchString(v.Text) {
				return "", errors.New("设备拒绝此命令，请查看终端回显")
			}
			if v.Cursor != pageAt && pager.MatchString(v.Text) {
				if _, e := io.WriteString(s.wire, " "); e != nil {
					return "", e
				}
				pageAt = v.Cursor
				continue
			}
			if prompt.MatchString(strings.TrimSpace(v.Text)) {
				return v.Text, nil
			}
			if v.Closed {
				return "", io.EOF
			}
		}
	}
}
func (s *Session) Ready(ctx context.Context) error { _, e := s.wait(ctx, 0); return e }
func (s *Session) Execute(ctx context.Context, lines []string, approved bool) (string, error) {
	s.command.Lock()
	defer s.command.Unlock()
	return s.executeLocked(ctx, lines, approved)
}
func (s *Session) executeLocked(ctx context.Context, lines []string, approved bool) (string, error) {
	halt := context.AfterFunc(ctx, s.Close)
	defer halt()
	var out strings.Builder
	for _, line := range lines {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		start := s.View(1 << 62).Cursor
		if err := s.send(line, approved); err != nil {
			return "", err
		}
		v, e := s.wait(ctx, start)
		if e != nil {
			return "", fmt.Errorf("等待设备提示符: %w", e)
		}
		out.WriteString(v)
	}
	return out.String(), nil
}
