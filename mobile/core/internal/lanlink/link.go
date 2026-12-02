// Package lanlink exchanges NetPulse documents with an explicitly paired LAN peer.
package lanlink

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"netpulse.mobile/internal/playbook"
	"netpulse.mobile/internal/site"
)

const Limit = 16 << 20

var names = map[string]string{"site": "现场.netpulse.json", "playbook": "排障.netpulse-playbook.json", "dxf": "平面图.dxf"}

func Validate(kind string, data []byte) error {
	if len(data) == 0 || len(data) > Limit {
		return errors.New("文档为空或超过 16 MiB")
	}
	switch kind {
	case "site":
		_, err := site.Decode(bytes.NewReader(data))
		return err
	case "playbook":
		_, err := playbook.ParseTree(data)
		return err
	case "dxf":
		return validateDXF(data)
	default:
		return errors.New("不支持此文档类型")
	}
}

// Validate the textual container without altering the drawing's original encoding.
func validateDXF(data []byte) error {
	invalid := errors.New("请选择包含 SECTION 和 EOF 的文本 DXF")
	if bytes.IndexByte(data, 0) >= 0 {
		return invalid
	}
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	section := false
	for scanner.Scan() {
		raw := bytes.TrimSpace(scanner.Bytes())
		if len(raw) == 0 {
			continue
		}
		groupZero := bytes.Equal(raw, []byte("0"))
		if !scanner.Scan() {
			break
		}
		if !groupZero {
			continue
		}
		switch string(bytes.TrimSpace(scanner.Bytes())) {
		case "SECTION":
			section = true
		case "EOF":
			if !section {
				return invalid
			}
			for scanner.Scan() {
				if len(bytes.TrimSpace(scanner.Bytes())) != 0 {
					return invalid
				}
			}
			return scanner.Err()
		}
	}
	return invalid
}

type Receiver struct {
	host, code, token string
	dir               string
	scope             netip.Prefix
	until             time.Time
	mu                sync.Mutex
	tries             int
	peer              netip.Addr
}

func New(host, dir string, scope netip.Prefix) (*Receiver, error) {
	if !scope.IsValid() {
		return nil, errors.New("需要本机网段")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return nil, err
	}
	var token [32]byte
	if _, err = rand.Read(token[:]); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Receiver{host: host, code: fmt.Sprintf("%06d", n.Int64()), token: hex.EncodeToString(token[:]), scope: scope, until: time.Now().Add(15 * time.Minute), dir: dir}, nil
}
func (h *Receiver) Code() string { return h.code }

func (h *Receiver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !h.scope.Contains(addr.Addr()) || r.Host != h.host || r.Header.Get("Origin") != "" || r.URL.RawQuery != "" || time.Now().After(h.until) {
		http.Error(w, "联动地址或配对已失效", 403)
		return
	}
	h.mu.Lock()
	if r.URL.EscapedPath() == "/netpulse-link/pair" && r.Method == "POST" {
		if h.tries >= 6 || (h.peer.IsValid() && h.peer != addr.Addr()) || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-NetPulse-PIN")), []byte(h.code)) != 1 {
			h.tries++
			h.mu.Unlock()
			http.Error(w, "配对失败", 403)
			return
		}
		h.peer = addr.Addr()
		h.mu.Unlock()
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, h.token)
		return
	}
	allowed := h.peer == addr.Addr() && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-NetPulse-Link")), []byte(h.token)) == 1
	h.mu.Unlock()
	if !allowed {
		http.Error(w, "请先配对", 401)
		return
	}
	switch r.URL.EscapedPath() {
	case "/netpulse-link/capabilities":
		if r.Method != http.MethodGet {
			w.WriteHeader(405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"documents": []string{"site", "playbook", "dxf"}, "probe": false})
		return
	case "/netpulse-link/probe":
		http.Error(w, "当前接收程序未启用代跑探针", http.StatusNotImplemented)
		return
	}
	for kind, name := range names {
		if r.URL.EscapedPath() != "/netpulse-link/"+kind {
			continue
		}
		switch r.Method {
		case "GET":
			f, err := os.Open(filepath.Join(h.dir, name))
			if err != nil {
				http.Error(w, "电脑端尚无此文档", 404)
				return
			}
			defer f.Close()
			data, err := io.ReadAll(io.LimitReader(f, Limit+1))
			if err != nil || Validate(kind, data) != nil {
				http.Error(w, "电脑端文档不可读或格式不正确", 400)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(data)
		case "PUT":
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, Limit))
			if err != nil || Validate(kind, data) != nil {
				http.Error(w, "文档格式不正确或过大", 400)
				return
			}
			temp, err := os.CreateTemp(h.dir, ".incoming-")
			if err != nil {
				http.Error(w, "无法写入现场目录", 500)
				return
			}
			defer os.Remove(temp.Name())
			_, err = temp.Write(data)
			if closeErr := temp.Close(); err == nil {
				err = closeErr
			}
			if err == nil {
				err = os.Rename(temp.Name(), filepath.Join(h.dir, name))
			}
			if err != nil {
				http.Error(w, "无法保存文档", 500)
				return
			}
			w.WriteHeader(204)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
		return
	}
	http.NotFound(w, r)
}

type Client struct {
	endpoint string
	token    string
	http     *http.Client
}

func (c *Client) Close() { c.http.CloseIdleConnections() }

func Pair(ctx context.Context, origin, pin string, scope netip.Prefix) (*Client, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Port() == "" {
		return nil, errors.New("请输入电脑端显示的局域网 HTTP 地址")
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil || !ip.Is4() || !scope.Contains(ip) || ip == scope.Addr() || len(pin) != 6 || strings.Trim(pin, "0123456789") != "" {
		return nil, errors.New("电脑须与手机在同一网段，并使用六位配对码")
	}
	client := &http.Client{Timeout: 25 * time.Second, Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: 3 * time.Second, LocalAddr: &net.TCPAddr{IP: scope.Addr().AsSlice()}}).DialContext,
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	endpoint := "http://" + u.Host + "/netpulse-link/"
	pair, err := http.NewRequestWithContext(ctx, "POST", endpoint+"pair", nil)
	if err != nil {
		return nil, err
	}
	pair.Header.Set("X-NetPulse-PIN", pin)
	response, err := client.Do(pair)
	if err != nil {
		return nil, err
	}
	token, err := io.ReadAll(io.LimitReader(response.Body, 65))
	response.Body.Close()
	if err != nil || response.StatusCode != 200 || len(token) != 64 {
		client.CloseIdleConnections()
		return nil, errors.New("配对失败，请检查配对码或电脑端接收程序")
	}
	if _, err = hex.DecodeString(string(token)); err != nil {
		client.CloseIdleConnections()
		return nil, errors.New("电脑返回了无效配对令牌")
	}
	return &Client{endpoint: endpoint, token: string(token), http: client}, nil
}

func Exchange(ctx context.Context, origin, pin, kind string, data []byte, scope netip.Prefix) ([]byte, error) {
	if names[kind] == "" {
		return nil, errors.New("未知文档类型")
	}
	if data != nil {
		if err := Validate(kind, data); err != nil {
			return nil, err
		}
	}
	c, err := Pair(ctx, origin, pin, scope)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return c.Document(ctx, kind, data)
}

func (c *Client) Document(ctx context.Context, kind string, data []byte) ([]byte, error) {
	if names[kind] == "" {
		return nil, errors.New("未知文档类型")
	}
	if data != nil {
		if err := Validate(kind, data); err != nil {
			return nil, err
		}
	}
	method := "GET"
	if data != nil {
		method = "PUT"
	}
	response, err := c.call(ctx, method, kind, data)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == 204 && method == "PUT" {
		return nil, nil
	}
	if response.StatusCode != 200 || method != "GET" {
		return nil, fmt.Errorf("电脑未接受文档（HTTP %d）", response.StatusCode)
	}
	got, err := io.ReadAll(io.LimitReader(response.Body, Limit+1))
	if err != nil {
		return nil, err
	}
	return got, Validate(kind, got)
}

func (c *Client) call(ctx context.Context, method, path string, data []byte) (*http.Response, error) {
	return c.callIfMatch(ctx, method, path, data, "")
}

func (c *Client) callIfMatch(ctx context.Context, method, path string, data []byte, etag string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-NetPulse-Link", c.token)
	if etag != "" {
		req.Header.Set("If-Match", etag)
	}
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}
