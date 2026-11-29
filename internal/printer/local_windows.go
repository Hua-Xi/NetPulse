package printer

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

//go:embed read.ps1
var readScript string

//go:embed repair.ps1
var repairScript string

func shell(ctx context.Context, script string, arg []byte) ([]byte, error) {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if !filepath.IsAbs(exe) {
		return nil, errors.New("找不到 Windows PowerShell")
	}
	// Send only fixed program text to the parser; all field values travel as JSON on stdin.
	cmd := exec.CommandContext(ctx, exe, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = bytes.NewBufferString(base64.StdEncoding.EncodeToString(arg))
	return cmd.Output()
}
func local(ctx context.Context, r *Report) error {
	ctx, stop := context.WithTimeout(ctx, 15*time.Second)
	defer stop()
	b, e := shell(ctx, readScript, nil)
	if e != nil {
		return errors.New("请检查本机打印服务与 WMI")
	}
	return json.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), r)
}
func repairLocal(ctx context.Context, q RepairRequest) error {
	ctx, stop := context.WithTimeout(ctx, 35*time.Second)
	defer stop()
	b, _ := json.Marshal(q)
	out, e := shell(ctx, repairScript, b)
	if e != nil {
		return errors.New("操作未完成，请检查管理员权限及本机队列")
	}
	var result string
	if json.Unmarshal(bytes.TrimSpace(out), &result) != nil {
		return errors.New("未收到操作回执")
	}
	if result != "ok" {
		return errors.New(result)
	}
	return nil
}
