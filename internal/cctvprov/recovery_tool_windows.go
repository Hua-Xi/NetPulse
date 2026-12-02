//go:build windows

package cctvprov

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Read the machine installation records for both installer architectures. DisplayIcon
// is registry data, never a command line. Do not execute uninstallers or shell links.
func registeredRecoveryTools() []string {
	const uninstall = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	var choices []string
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		root, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstall, registry.READ|view)
		if err != nil {
			continue
		}
		names, _ := root.ReadSubKeyNames(-1)
		for _, name := range names {
			key, e := registry.OpenKey(root, name, registry.QUERY_VALUE|view)
			if e != nil {
				continue
			}
			product, _, _ := key.GetStringValue("DisplayName")
			icon, _, _ := key.GetStringValue("DisplayIcon")
			dir, _, _ := key.GetStringValue("InstallLocation")
			key.Close()
			n := strings.ToLower(strings.TrimSpace(product))
			if !(strings.Contains(n, "sadp") || strings.Contains(n, "hitools delivery") || strings.Contains(n, "hitoolsdelivery") || strings.Contains(n, "交付助手")) {
				continue
			}
			choices = append(choices, displayIconPath(icon))
			if filepath.IsAbs(dir) {
				for _, f := range []string{"SADPTool.exe", "HiTools Delivery.exe", "HiToolsDelivery.exe"} {
					choices = append(choices, filepath.Join(dir, f), filepath.Join(dir, "bin", f))
				}
			}
		}
		root.Close()
	}
	return choices
}

const verifyToolScript = `$ErrorActionPreference='Stop';[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false);[Console]::InputEncoding=[Text.UTF8Encoding]::new($false)
$paths=ConvertFrom-Json -InputObject ([Console]::In.ReadToEnd())
@(foreach($path in $paths){
 $sig=Get-AuthenticodeSignature -LiteralPath $path
 if($sig.Status -ne 'Valid' -or !$sig.SignerCertificate){continue}
 $file=Get-Item -LiteralPath $path
 [pscustomobject]@{Path=$file.FullName;Publisher=$sig.SignerCertificate.GetNameInfo('SimpleName',$false);Product=$file.VersionInfo.ProductName;Description=$file.VersionInfo.FileDescription;Original=$file.VersionInfo.OriginalFilename}
})|ConvertTo-Json -Compress`

type toolSignature struct{ Path, Publisher, Product, Description, Original string }

func OpenRecoveryTool(ctx context.Context) (string, error) {
	var roots []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86} {
		if p, e := windows.KnownFolderPath(id, 0); e == nil && p != "" {
			roots = append(roots, p)
		}
	}
	choices := registeredRecoveryTools()
	for _, root := range roots {
		for _, rel := range []string{`SADPTool\SADPTool.exe`, `HiTools Delivery\HiTools Delivery.exe`, `HiTools Delivery\HiToolsDelivery.exe`, `Hikvision\HiTools Delivery\HiToolsDelivery.exe`} {
			choices = append(choices, filepath.Join(root, rel))
		}
	}
	eligible := map[string]bool{}
	var paths []string
	for _, p := range choices {
		if !filepath.IsAbs(p) || toolName(filepath.Base(p)) == "" {
			continue
		}
		final, e := filepath.EvalSymlinks(p)
		if e != nil {
			continue
		}
		clean := filepath.Clean(final)
		key := strings.ToLower(clean)
		st, e := os.Stat(clean)
		if e != nil || !st.Mode().IsRegular() || eligible[key] {
			continue
		}
		for _, root := range roots {
			rel, e := filepath.Rel(root, clean)
			if e == nil && filepath.IsLocal(rel) {
				eligible[key] = true
				paths = append(paths, clean)
				break
			}
		}
	}
	if len(paths) == 0 {
		return "", errors.New("未在 Windows 程序目录找到已安装的 SADP 或 HiTools Delivery。请先从海康官网下载，或自行打开已安装的工具。")
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	check, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(check, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", verifyToolScript)
	data, _ := json.Marshal(paths)
	cmd.Stdin = bytes.NewReader(data)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("无法核验已安装程序的 Windows 数字签名，请从开始菜单手工打开海康工具")
	}
	// Windows PowerShell 5.1 unwraps one item when piping to ConvertTo-Json.
	var signatures []toolSignature
	if json.Unmarshal(out, &signatures) != nil {
		var one toolSignature
		if json.Unmarshal(out, &one) == nil {
			signatures = []toolSignature{one}
		}
	}
	for _, sig := range signatures {
		if !eligible[strings.ToLower(filepath.Clean(sig.Path))] || !toolPublisher(sig.Publisher) {
			continue
		}
		title := toolName(filepath.Base(sig.Path))
		if title == "" || (!strings.EqualFold(title, toolName(sig.Product)) && !strings.EqualFold(title, toolName(sig.Description)) && !strings.EqualFold(title, toolName(sig.Original))) {
			continue
		}
		if strings.Contains(strings.ToLower(sig.Description+" "+sig.Original), "setup") {
			continue
		}
		app := exec.Command(sig.Path)
		app.Dir = filepath.Dir(sig.Path)
		if err = app.Start(); err != nil {
			return "", errors.New("官方工具未能启动，请从开始菜单手工打开")
		}
		_ = app.Process.Release()
		return "已启动 " + title + "。请选择同一序列号的设备，点击「忘记密码」导出本次 XML 或查看二维码。", nil
	}
	return "", errors.New("本机工具缺少可验证的海康厂商签名或产品标识，请从开始菜单手工打开官方程序")
}
