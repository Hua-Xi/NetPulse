package mystery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func regString(path, name string) string {
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if e != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return v
}
func regNumber(path, name string) (uint64, bool) {
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if e != nil {
		return 0, false
	}
	defer k.Close()
	v, _, e := k.GetIntegerValue(name)
	return v, e == nil
}
func ncsiDefaults() (string, string, string) {
	const path = `SYSTEM\CurrentControlSet\Services\NlaSvc\Parameters\Internet`
	const policy = `SOFTWARE\Policies\Microsoft\Windows\NetworkConnectivityStatusIndicator`
	host := regString(path, "ActiveWebProbeHost")
	page := regString(path, "ActiveWebProbePath")
	body := regString(path, "ActiveWebProbeContent")
	var notes []string
	url, want := "http://www.msftconnecttest.com/connecttest.txt", "Microsoft Connect Test"
	if strings.EqualFold(host, "www.msftncsi.com") && page == "ncsi.txt" {
		url, want = "http://www.msftncsi.com/ncsi.txt", "Microsoft NCSI"
	} else if host != "" && (!strings.EqualFold(host, "www.msftconnecttest.com") || page != "connecttest.txt") {
		notes = append(notes, "本机设置了自定义检测页。本次测微软默认地址，请另核企业检测页")
	}
	if body != "" && body != want {
		notes = append(notes, "系统预期网页正文与微软默认值不同")
	}
	if dns := regString(path, "ActiveDnsProbeHost"); dns != "" && !strings.EqualFold(dns, "dns.msftncsi.com") {
		notes = append(notes, "系统自定义了检测域名")
	}
	if n, ok := regNumber(path, "EnableActiveProbing"); ok && n == 0 {
		notes = append(notes, "系统主动探测已关闭")
	}
	if n, ok := regNumber(policy, "NoActiveProbe"); ok && n != 0 {
		notes = append(notes, "组策略禁用了主动探测")
	}
	return url, want, strings.Join(notes, "；")
}

// USE_INFO_0 exposes only a local mapping and its remote share path.
type useInfo struct{ Local, Remote *uint16 }

var netapi = windows.NewLazySystemDLL("netapi32.dll")

func connections(ctx context.Context) ([]Session, error) {
	var resume uint32
	var out []Session
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var buf *byte
		var count, total uint32
		rc, _, _ := netapi.NewProc("NetUseEnum").Call(0, 0, uintptr(unsafe.Pointer(&buf)), 64<<10, uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&resume)))
		if buf != nil {
			if count > 4096 || len(out)+int(count) > 4096 {
				windows.NetApiBufferFree(buf)
				return nil, errors.New("共享连接过多")
			}
			if rc == 0 || rc == uintptr(windows.ERROR_MORE_DATA) {
				for _, v := range unsafe.Slice((*useInfo)(unsafe.Pointer(buf)), count) {
					p := windows.UTF16PtrToString(v.Remote)
					if validShare(p) {
						out = append(out, Session{p})
					}
				}
			}
			windows.NetApiBufferFree(buf)
		}
		if rc == 0 {
			return out, nil
		}
		if rc != uintptr(windows.ERROR_MORE_DATA) || count == 0 {
			return nil, errors.New("Windows 未返回当前登录会话的共享连接")
		}
	}
}
func disconnect(ctx context.Context, path string) error {
	ss, e := connections(ctx)
	if e != nil {
		return e
	}
	count := 0
	for _, s := range ss {
		if strings.EqualFold(s.Path, path) {
			count++
		}
	}
	if count != 1 {
		return errors.New("此连接已消失或对应多个映射，请刷新后到资源管理器确认")
	}
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	// USE_NOFORCE refuses removal when files are still open.
	rc, _, _ := netapi.NewProc("NetUseDel").Call(0, uintptr(unsafe.Pointer(p)), 0)
	if rc != 0 {
		return fmt.Errorf("断开失败（Windows %d），请先关闭该共享上的文件", rc)
	}
	return nil
}

type reading struct{ Title, Value string }

func readSettings(ctx context.Context, mode string) ([]reading, error) {
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		return nil, e
	}
	var parts []string
	if mode != "power" {
		parts = append(parts, `
 try { $net=@(Get-NetConnectionProfile -ErrorAction Stop | ForEach-Object { $_.InterfaceAlias+' / '+$_.NetworkCategory }); if($net.Count){row '活动网络' ($net -join '、')} }catch{}
 try { $s=Get-SmbClientConfiguration -ErrorAction Stop
 if($null -ne $s.EnableInsecureGuestLogons){row '来宾访问' $s.EnableInsecureGuestLogons}
 if($null -ne $s.RequireSecuritySignature){row '共享签名' $s.RequireSecuritySignature}
 }catch{}
 `)
	}
	if mode != "smb" {
		parts = append(parts, `
$powerDevices=@(try{Get-CimInstance -Namespace root/wmi -ClassName MSPower_DeviceEnable -ErrorAction Stop}catch{})
 foreach($n in @(Get-NetAdapter -ErrorAction SilentlyContinue | Where-Object Status -eq Up | Select-Object -First 32)){
 if($n.PnPDeviceID){foreach($dev in $powerDevices){if($dev.InstanceName.StartsWith($n.PnPDeviceID+'_',[StringComparison]::OrdinalIgnoreCase)){row ('power|'+$n.Name+' · 允许电脑关闭网卡') $dev.Enable;break}}}
 try{$p=$n|Get-NetAdapterPowerManagement -ErrorAction Stop
 foreach($key in @('AllowComputerToTurnOffDevice','SelectiveSuspend','DeviceSleepOnDisconnect')){
if($null -ne $p.$key){$display=switch($key){'AllowComputerToTurnOffDevice'{'允许电脑关闭网卡'} 'SelectiveSuspend'{'选择性挂起'} 'DeviceSleepOnDisconnect'{'断线时网卡休眠'}};row ('power|'+$n.Name+' · '+$display) ($p.$key.ToString())}
 }}catch{}
try{foreach($v in @(Get-NetAdapterAdvancedProperty -Name $n.Name -ErrorAction Stop | Where-Object { $_.RegistryKeyword -match '^\*?EEE|EnergyEfficient|GreenEthernet|PowerSav|SMPS|MIMO' } | Select-Object -First 8)){$display=switch -Regex ($v.RegistryKeyword+' '+$v.DisplayName){
 'SMPS|MIMO' {'多天线省电模式';break}
 'EnergyEfficient|EEE|Energy.Efficient' {'节能以太网';break}
 'GreenEthernet|Green Ethernet' {'绿色以太网节能';break}
 default {if($v.DisplayName -match '[一-龥]'){$v.DisplayName}else{'网卡驱动节能选项'}}
 };row ('power|'+$n.Name+' · '+$display) $v.DisplayValue}}catch{}
 }
 `)
	}
	script := "[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)\nfunction row($t,$v){[pscustomobject]@{Title=$t;Value=[string]$v}}\n$rows=@(\n" + strings.Join(parts, "\n") + "\n)\nConvertTo-Json -InputObject @($rows) -Compress"
	ctx, stop := context.WithTimeout(ctx, 12*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.Output()
	var out []reading
	if e != nil || json.Unmarshal(b, &out) != nil {
		return nil, errors.New("系统未返回网卡或共享设置")
	}
	return out, nil
}
func local(ctx context.Context, q Request) Report {
	r := Report{}
	list, _ := readSettings(ctx, q.Mode)
	m := map[string]string{}
	for _, row := range list {
		m[row.Title] = row.Value
	}
	if q.Mode != "power" {
		const policy = `SOFTWARE\Policies\Microsoft\Windows\LanmanWorkstation`
		const client = `SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters`
		if m["共享签名"] == "" {
			if n, ok := regNumber(client, "RequireSecuritySignature"); ok {
				m["共享签名"] = fmt.Sprint(n != 0)
			}
		}
		if m["来宾访问"] == "" {
			if n, ok := regNumber(client, "AllowInsecureGuestAuth"); ok {
				m["来宾访问"] = fmt.Sprint(n != 0)
			}
		}
		if n, ok := regNumber(policy, "AllowInsecureGuestAuth"); ok {
			m["来宾访问"] = fmt.Sprint(n != 0)
		}
		if n, ok := regNumber(`SYSTEM\CurrentControlSet\Control\Lsa`, "LimitBlankPasswordUse"); ok {
			m["空密码限制"] = fmt.Sprint(n != 0)
		}
		for _, s := range []struct{ key, on, off string }{
			{"来宾访问", "允许不安全的来宾登录；优先使用有密码的账号", "阻止不安全的来宾登录，老 NAS 只开来宾会被拒"},
			{"共享签名", "客户端要求签名，核对老 NAS 是否支持签名", "客户端未强制签名，服务端仍可能强制"},
			{"空密码限制", "本机限制空密码账号远程登录；请在共享主机上也核对此项", "本机未启用空密码限制；共享主机有独立策略"},
			{"活动网络", "", ""},
		} {
			v := m[s.key]
			if s.key == "活动网络" {
				v = strings.NewReplacer(" / DomainAuthenticated", " / 域网络", " / Public", " / 公用网络", " / Private", " / 专用网络").Replace(v)
			}
			switch strings.ToLower(v) {
			case "true":
				v = s.on
			case "false":
				v = s.off
			case "":
				v = "当前系统未返回此项，需在对应电脑核对"
			}
			r.Findings = append(r.Findings, Finding{"smb", s.key, "info", v})
		}
		ss, e := connections(ctx)
		level, note := "info", "未发现当前账号的共享映射"
		if e != nil {
			note = e.Error()
		} else {
			for _, s := range ss {
				server := strings.Split(strings.TrimPrefix(s.Path, `\\`), `\`)[0]
				if q.Target == "" || strings.EqualFold(server, q.Target) {
					r.Sessions = append(r.Sessions, s)
				}
			}
			if len(r.Sessions) > 0 {
				note = fmt.Sprintf("找到 %d 条连接。换账号登录同一主机时，旧会话可能报 1219", len(r.Sessions))
			}
		}
		if q.ErrorCode != "" {
			level = "warn"
			note += "。现场已记录 1219，请核对同一共享主机是否用了两个账号"
		}
		r.Findings = append(r.Findings, Finding{"smb", "已有共享连接", level, note})
	}
	if q.Mode != "smb" {
		var keys []string
		for k := range m {
			if strings.HasPrefix(k, "power|") {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := m[k]
			lv := "info"
			switch strings.ToLower(v) {
			case "enabled", "true":
				v = "已启用"
			case "disabled", "false":
				v = "已关闭"
			case "auto smps":
				v = "自动节能，若锁屏断网可关闭后复测"
			case "static smps":
				v = "固定使用单路天线以省电"
			case "dynamic smps":
				v = "按流量切换天线以省电"
			case "no smps":
				v = "已关闭多天线省电"
			case "unsupported":
				v = "驱动未提供"
			}
			if strings.EqualFold(v, "enabled") || strings.EqualFold(v, "true") || v == "启用" || v == "已启用" {
				lv = "warn"
				v += "；若锁屏后掉线，请对照断线时间与休眠记录"
			}
			r.Findings = append(r.Findings, Finding{"power", strings.TrimPrefix(k, "power|"), lv, v})
		}
		if len(keys) == 0 {
			r.Findings = append(r.Findings, Finding{"power", "网卡节能", "info", "驱动未返回节能项，请在设备管理器的网卡电源管理页核对"})
		}
	}
	return r
}
