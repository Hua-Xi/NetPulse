package envcheck

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func NmapPath() (string, error) {
	name := "nmap"
	if runtime.GOOS == "windows" {
		name = "nmap.exe"
	}
	var paths []string
	if runtime.GOOS == "windows" {
		for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			if root := os.Getenv(v); filepath.IsAbs(root) {
				paths = append(paths, filepath.Join(root, "Nmap", name))
			}
		}
	}
	if p, e := exec.LookPath(name); e == nil {
		paths = append(paths, p)
	}
	for _, p := range paths {
		if filepath.IsAbs(p) && strings.EqualFold(filepath.Base(p), name) {
			if f, e := os.Stat(p); e == nil && f.Mode().IsRegular() {
				return p, nil
			}
		}
	}
	return "", errors.New("未找到本机 Nmap 可执行文件")
}
