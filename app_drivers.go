package main

import (
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"path/filepath"
	"strings"
)

func installerDir() (string, error) {
	p, e := os.Executable()
	if e != nil {
		return "", e
	}
	p, e = filepath.EvalSymlinks(p)
	if e != nil {
		return "", e
	}
	root := filepath.Join(filepath.Dir(p), "tools")
	real, e := filepath.EvalSymlinks(root)
	if e != nil || !strings.EqualFold(real, root) {
		return "", errors.New("程序旁没有 tools 目录")
	}
	return root, nil
}
func (a *App) LocalNpcapInstallers() []string {
	var out []string
	root, e := installerDir()
	if e != nil {
		return out
	}
	files, _ := os.ReadDir(root)
	for _, f := range files {
		name := strings.ToLower(f.Name())
		if f.Type().IsRegular() && strings.HasPrefix(name, "npcap") && strings.HasSuffix(name, ".exe") {
			p := filepath.Join(root, f.Name())
			real, e := filepath.EvalSymlinks(p)
			if e == nil && strings.EqualFold(real, p) {
				out = append(out, f.Name())
			}
		}
	}
	return out
}
func (a *App) OpenDriverSite(name string) {
	switch name {
	case "npcap":
		runtime.BrowserOpenURL(a.ctx, "https://npcap.com/#download")
	case "nmap":
		runtime.BrowserOpenURL(a.ctx, "https://nmap.org/download.html")
	}
}
func (a *App) LaunchNpcap(name string) error {
	for _, n := range a.LocalNpcapInstallers() {
		if n == name {
			root, e := installerDir()
			if e != nil {
				return e
			}
			return launchInstaller(filepath.Join(root, n))
		}
	}
	return errors.New("没有找到选中的安装程序")
}
