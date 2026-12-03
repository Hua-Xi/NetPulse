// SPDX-License-Identifier: GPL-3.0-only
package p2pdrop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type offer struct {
	Sender, Identity, Name, Kind, SHA256 string
	Size                                 int64
	Platform                             string `json:",omitempty"`
	Port                                 int    `json:",omitempty"`
}
type grant struct{ ID, Ticket string }

func response(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Service) handle(w http.ResponseWriter, r *http.Request) {
	ap, e := netip.ParseAddrPort(r.RemoteAddr)
	if e != nil || !localIP(ap.Addr().Unmap()) || r.Header.Get("X-NetPulse-Drop") != protocol || r.Method != "POST" || r.Header.Get("Origin") != "" {
		http.Error(w, "请求无效", 403)
		return
	}
	ip := ap.Addr().String()
	switch r.URL.Path {
	case rootPath + "hello":
		s.mu.Lock()
		me := s.self
		s.mu.Unlock()
		response(w, me)
	case rootPath + "offer":
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(5 * time.Second))
		var o offer
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		if dec.Decode(&o) != nil || !validID(o.Identity) || o.Sender == "" || len(o.Sender) > 160 || !validName(o.Name) || o.Size < 0 || o.Size > maxSize || !(o.Kind == "file" || o.Kind == "text" && o.Size <= maxText) {
			http.Error(w, "无效的文件申请", 400)
			return
		}
		if hash, e := hex.DecodeString(o.SHA256); e != nil || len(hash) != sha256.Size {
			http.Error(w, "无效的校验值", 400)
			return
		}
		s.mu.Lock()
		t, e := s.newLocked(Item{Direction: "in", Peer: o.Sender + " · " + ip, Name: o.Name, Kind: o.Kind, Size: o.Size, Status: "pending"})
		if e != nil {
			s.mu.Unlock()
			http.Error(w, e.Error(), 429)
			return
		}
		t.sender, t.ip, t.digest, t.ticket = o.Identity, ip, o.SHA256, token()
		if o.Port > 0 && o.Port < 65536 && (o.Platform == "windows" || o.Platform == "android") {
			t.senderPeer = RecentPeer{o.Sender, o.Platform, net.JoinHostPort(ip, strconv.Itoa(o.Port))}
		}
		if s.trusted[ip+"/"+o.Identity].After(time.Now()) {
			t.Status = "approved"
			t.decision <- true
		}
		s.mu.Unlock()
		select {
		case yes := <-t.decision:
			if !yes {
				t.cancel()
				http.Error(w, "接收方已拒绝", 403)
				return
			}
		case <-r.Context().Done():
			s.finish(t, errors.New("发送方已断开"))
			return
		case <-t.ctx.Done():
			http.Error(w, "接收方取消", 409)
			return
		case <-time.After(90 * time.Second):
			s.finish(t, errors.New("收件确认超时"))
			http.Error(w, "收件确认超时", 408)
			return
		}
		response(w, grant{ID: t.ID, Ticket: t.ticket})
		time.AfterFunc(30*time.Second, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if t.Status == "approved" {
				t.Status = "failed"
				t.Detail = "等待上传超时"
				t.cancel()
			}
		})
	case rootPath + "upload":
		s.mu.Lock()
		t := s.transfers[r.Header.Get("X-Transfer-ID")]
		if t == nil || t.Status != "approved" || t.Direction != "in" || t.ip != ip || t.ticket != r.Header.Get("X-Transfer-Ticket") || r.ContentLength != t.Size {
			s.mu.Unlock()
			http.Error(w, "申请已失效或大小不符", 403)
			return
		}
		t.Status = "transferring"
		t.started = time.Now()
		dir := filepath.Join(s.dir, "inbox", t.ID)
		generation := s.ctx
		s.mu.Unlock()
		ctrl := http.NewResponseController(w)
		_ = ctrl.SetReadDeadline(time.Now().Add(30 * time.Minute))
		stop := context.AfterFunc(t.ctx, func() { _ = ctrl.SetReadDeadline(time.Now()) })
		err := s.receive(r.Body, t, dir)
		stop()
		s.finish(t, err)
		if err != nil {
			http.Error(w, "接收失败："+transferError(err), 422)
			return
		}
		if peer := t.senderPeer; peer.Address != "" {
			s.remember(generation, Peer{Name: peer.Name, OS: peer.OS}, peer.Address)
		}
		response(w, true)
	default:
		http.NotFound(w, r)
	}
}
func transferError(err error) string {
	var netErr net.Error
	var fileErr *os.PathError
	switch {
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return "传输连接提前关闭"
	case errors.As(err, &fileErr):
		return "本机文件读写失败，请检查目录权限和剩余空间"
	case errors.As(err, &netErr):
		if netErr.Timeout() {
			return "传输连接超时"
		}
		return "传输连接中断，请检查两端网络"
	default:
		return err.Error()
	}
}

func removePartial(path string) string {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "cleanupFailed"
	}
	return "removed"
}

func (s *Service) receive(r io.Reader, t *transfer, dir string) (err error) {
	h := sha256.New()
	var buf bytes.Buffer
	var dst io.Writer = &buf
	var tmp *os.File
	if t.Kind == "file" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		var e error
		tmp, e = os.CreateTemp(dir, ".part-")
		if e != nil {
			return e
		}
		defer func() {
			tmp.Close()
			if err != nil {
				state := removePartial(tmp.Name())
				os.Remove(dir)
				s.mu.Lock()
				t.PartialFile = state
				s.mu.Unlock()
			}
		}()
		dst = tmp
	}
	n, e := io.Copy(io.MultiWriter(dst, h, meter{s, t}), io.LimitReader(r, t.Size+1))
	if e != nil {
		return e
	}
	if n != t.Size || hex.EncodeToString(h.Sum(nil)) != t.digest {
		return errors.New("SHA-256 或文件大小不符")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := t.ctx.Err(); err != nil {
		return err
	}
	if tmp != nil {
		if e = tmp.Close(); e != nil {
			return e
		}
		path := filepath.Join(dir, t.Name)
		if e = os.Rename(tmp.Name(), path); e != nil {
			return e
		}
		t.path = path
	} else {
		if !utf8.Valid(buf.Bytes()) {
			return errors.New("文字不是有效 UTF-8")
		}
		t.Text = buf.String()
	}
	t.Status = "done"
	t.cancel()
	return nil
}
func endpoint(address string) (string, error) {
	v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(address), "http://"))
	ap, err := netip.ParseAddrPort(v)
	if err != nil || !localIP(ap.Addr()) || ap.Port() == 0 {
		return "", errors.New("请输入局域网 IPv4 地址和端口，例如 192.168.1.10:37921")
	}
	return "http://" + ap.String() + rootPath, nil
}
func do(ctx context.Context, client *http.Client, url string, reader io.Reader, n int64, auth grant, v any) error {
	req, e := http.NewRequestWithContext(ctx, "POST", url, reader)
	if e != nil {
		return e
	}
	req.ContentLength = n
	req.Header.Set("X-NetPulse-Drop", protocol)
	if auth.ID != "" {
		req.Header.Set("X-Transfer-ID", auth.ID)
		req.Header.Set("X-Transfer-Ticket", auth.Ticket)
	}
	res, e := client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return fmt.Errorf("对端返回 %d：%s", res.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(v)
}
func client() *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 4 * time.Second}).DialContext, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func verify(ctx context.Context, c *http.Client, base string) (Peer, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var peer Peer
	e := do(ctx, c, base+"hello", nil, 0, grant{}, &peer)
	var ne net.Error
	if errors.As(e, &ne) && ne.Timeout() {
		return peer, errors.New("直连超时，可能存在 AP 客户端隔离。请核对接收端地址、防火墙，或改用同一交换机或手机热点。")
	}
	if e != nil {
		return peer, e
	}
	if peer.Proto != protocol {
		return peer, errors.New("对端未开启 NetPulse 局域网快传")
	}
	return peer, nil
}
func (s *Service) Connect(address string) (Peer, error) {
	base, e := endpoint(address)
	if e != nil {
		return Peer{}, e
	}
	s.mu.Lock()
	ctx := s.ctx
	running := s.server != nil
	s.mu.Unlock()
	if !running {
		return Peer{}, errors.New("请先开启局域网快传")
	}
	peer, err := verify(ctx, client(), base)
	if err == nil {
		s.remember(ctx, peer, address)
	}
	return peer, err
}
func (s *Service) Send(address, name, path, text string, removeSource bool) (string, error) {
	id, _, err := s.sendWithCompletion(nil, address, name, path, text, removeSource)
	return id, err
}

func (s *Service) sendWithCompletion(generation context.Context, address, name, path, text string, removeSource bool) (string, <-chan struct{}, error) {
	base, e := endpoint(address)
	if e != nil {
		return "", nil, e
	}
	kind := "text"
	var size int64
	var f *os.File
	if path != "" {
		kind = "file"
		if !validName(name) {
			return "", nil, errors.New("文件名无效")
		}
		f, e = os.Open(path)
		if e != nil {
			return "", nil, e
		}
		st, e := f.Stat()
		if e != nil || !st.Mode().IsRegular() || st.Size() > maxSize {
			f.Close()
			return "", nil, errors.New("请选择不超过 1 GiB 的普通文件")
		}
		size = st.Size()
	} else {
		name = "文字"
		size = int64(len(text))
		if size == 0 || size > maxText || !utf8.ValidString(text) {
			return "", nil, errors.New("文字须为 1 至 65536 字节 UTF-8")
		}
	}
	s.mu.Lock()
	if generation != nil && (s.ctx != generation || generation.Err() != nil) {
		s.mu.Unlock()
		if f != nil {
			f.Close()
		}
		return "", nil, context.Canceled
	}
	t, e := s.newLocked(Item{Direction: "out", Peer: address, Name: name, Kind: kind, Size: size, Status: "preparing"})
	me, identity, generation := s.self, s.identity, s.ctx
	s.mu.Unlock()
	if e != nil {
		if f != nil {
			f.Close()
		}
		return "", nil, e
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if f != nil {
			defer f.Close()
		}
		err := s.send(t, base, f, text, me, identity, generation)
		s.finish(t, err)
		if removeSource && f != nil {
			f.Close()
			os.Remove(path)
			os.Remove(filepath.Dir(path))
		}
	}()
	return t.ID, done, nil
}

type contextual struct {
	ctx context.Context
	r   io.Reader
}

func (c contextual) Read(p []byte) (int, error) {
	if e := c.ctx.Err(); e != nil {
		return 0, e
	}
	return c.r.Read(p)
}
func (s *Service) send(t *transfer, base string, f *os.File, text string, me Peer, identity string, generation context.Context) error {
	c := client()
	ctx, cancel := context.WithTimeout(t.ctx, 30*time.Minute)
	defer cancel()
	peer, e := verify(ctx, c, base)
	if e != nil {
		return e
	}
	var source io.ReadSeeker = strings.NewReader(text)
	if f != nil {
		source = f
	}
	h := sha256.New()
	n, e := io.Copy(h, contextual{ctx, io.LimitReader(source, t.Size+1)})
	if e != nil {
		return e
	}
	if n != t.Size {
		return errors.New("所选文件大小已变化")
	}
	if _, e = source.Seek(0, io.SeekStart); e != nil {
		return e
	}
	b, _ := json.Marshal(offer{Sender: me.Name, Platform: me.OS, Port: me.Port, Identity: identity, Name: t.Name, Kind: t.Kind, Size: t.Size, SHA256: hex.EncodeToString(h.Sum(nil))})
	s.mu.Lock()
	if e = ctx.Err(); e == nil {
		t.Status = "pending"
	}
	s.mu.Unlock()
	if e != nil {
		return e
	}
	var g grant
	offerCtx, release := context.WithTimeout(ctx, 95*time.Second)
	e = do(offerCtx, c, base+"offer", bytes.NewReader(b), int64(len(b)), grant{}, &g)
	release()
	if e != nil {
		return e
	}
	if !validID(g.ID) || !validID(g.Ticket) {
		return errors.New("对端未授予本次传输")
	}
	s.mu.Lock()
	if e = ctx.Err(); e == nil {
		t.Status = "transferring"
		t.started = time.Now()
	}
	s.mu.Unlock()
	if e != nil {
		return e
	}
	var ok bool
	var payload io.Reader = io.TeeReader(source, meter{s, t})
	if t.Size == 0 {
		payload = http.NoBody
	}
	if e = do(ctx, c, base+"upload", payload, t.Size, g, &ok); e != nil {
		return e
	}
	if !ok {
		return errors.New("对端未确认校验通过")
	}
	s.remember(generation, peer, t.Peer)
	return nil
}
