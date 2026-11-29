// Package fieldserv provides manually started, read-only field services.
package fieldserv

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var denied = errors.New("文件不在共享目录或不可读取")

type root struct {
	dir *os.File
}

func openRoot(path string) (*root, error) {
	if path == "" {
		return nil, denied
	}
	p, e := filepath.Abs(path)
	if e != nil {
		return nil, e
	}
	d, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	s, e := d.Stat()
	if e != nil || !s.IsDir() {
		d.Close()
		return nil, denied
	}
	return &root{dir: d}, nil
}
func parts(name string) ([]string, error) {
	if len(name) > 1024 || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") {
		return nil, denied
	}
	if name == "" {
		return nil, nil
	}
	p := strings.Split(name, "/")
	for _, s := range p {
		if s == "" || s == "." || s == ".." || strings.TrimRight(s, " .") != s || !filepath.IsLocal(s) {
			return nil, denied
		}
		for _, r := range s {
			if r < 32 {
				return nil, denied
			}
		}
	}
	return p, nil
}
