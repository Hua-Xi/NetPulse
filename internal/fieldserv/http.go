package fieldserv

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"html"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var shareCode = regexp.MustCompile(`^[A-Za-z0-9_-]{1,16}$`)

func shortCode(value string) (string, error) {
	if value != "" {
		value = strings.TrimPrefix(value, "/")
		if !shareCode.MatchString(value) || value == "files" {
			return "", errors.New("短路径请用 1–16 位字母、数字、短横线或下划线，files 为保留路径")
		}
		return value, nil
	}
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%04d", n), nil
}
func (s *Service) http(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/files/") {
		s.mu.Lock()
		use := r.Method == "GET" && (!s.singleClient || !s.claimed) && subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(r.URL.EscapedPath(), "/")), []byte(s.token)) == 1
		if use && s.singleClient {
			s.claimed = true
			s.state.URL = ""
		}
		s.mu.Unlock()
		if !use {
			http.NotFound(w, r)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "np_share", Value: s.cookie, Path: "/files/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/files/", http.StatusSeeOther)
		return
	}
	cookie, e := r.Cookie("np_share")
	if e != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.cookie)) != 1 || !strings.HasPrefix(r.URL.Path, "/files/") {
		http.NotFound(w, r)
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.WriteHeader(429)
		return
	}
	name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/files/"), "/")
	file, e := s.root.open(name)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, e := file.Stat()
	if e != nil {
		http.NotFound(w, r)
		return
	}
	if info.IsDir() {
		entries, e := file.ReadDir(4097)
		if e != nil && e != io.EOF || len(entries) > 4096 {
			http.Error(w, "目录项目过多或无法读取", 400)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == "HEAD" {
			return
		}
		fmt.Fprint(w, "<!doctype html><meta charset=utf-8><title>NetPulse 文件共享</title><h1>共享文件</h1><ul>")
		for _, entry := range entries {
			href := (&url.URL{Path: "/files/" + path.Join(name, entry.Name())}).EscapedPath()
			fmt.Fprintf(w, "<li><a href=\"%s\">%s</a></li>", html.EscapeString(href), html.EscapeString(entry.Name()))
		}
		fmt.Fprint(w, "</ul>")
		return
	}
	if !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(path.Base(name)))
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	if r.Method == "GET" {
		n, e := io.CopyN(w, file, info.Size())
		if e == nil && n == info.Size() {
			s.log("Info", r.RemoteAddr, "HTTP 下载 "+name, true)
		}
	}
}
