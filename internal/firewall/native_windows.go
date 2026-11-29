package firewall

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unicode/utf16"
)

// INetFwPolicy2 is available to ordinary users, including when NetSecurity CIM providers deny reads.
const queryPolicy = `
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$f=New-Object -ComObject HNetCfg.FwPolicy2
$mask=$f.CurrentProfileTypes
$names=@('域','专用','公用')
$profiles=@(for($i=0;$i -lt 3;$i++){ $bit=1 -shl $i
 [pscustomobject]@{Name=$names[$i];Enabled=[bool]$f.FirewallEnabled($bit);DefaultInbound=if($f.DefaultInboundAction($bit) -eq 1){'放行'}else{'阻止'};BlockAll=[bool]$f.BlockAllInboundTraffic($bit)}
})
$nets=@(try{foreach($p in Get-NetConnectionProfile -ErrorAction Stop){
 $kind=switch ([int]$p.NetworkCategory){0{'公用'} 1{'专用'} 2{'域'} default{'未知'}}
 [pscustomobject]@{Name=$p.InterfaceAlias;Profile=$kind}
}}catch{})
if(!$nets.Count){$nets=@(for($i=0;$i -lt 3;$i++){if($mask -band (1 -shl $i)){[pscustomobject]@{Name='活动网络';Profile=$names[$i]}}})}
$rules=@(if($includeRules){foreach($r in $f.Rules){
 if(!$r.Enabled -or $r.Direction -ne 1 -or !($r.Profiles -band $mask) -or $r.Protocol -notin 6,17,256){continue}
 $conditional=[bool]($r.ApplicationName -or $r.ServiceName -or $r.LocalAddresses -notin '*','', $null -or $r.RemoteAddresses -notin '*','',$null -or $r.RemotePorts -notin '*','',$null -or $r.InterfaceTypes -notin 'All','',$null -or $r.Interfaces -or $r.LocalAppPackageId -or $r.SecureFlags)
 [pscustomobject]@{Name=$r.Name;Profiles=$r.Profiles;Protocol=$r.Protocol;Ports=$r.LocalPorts;Allow=($r.Action -eq 1);Restricted=$conditional}
}})
[pscustomobject]@{Active=$mask;Networks=$nets;Profiles=$profiles;Rules=$rules}|ConvertTo-Json -Depth 4 -Compress
`

func inspect(ctx context.Context, rules bool) (policy, error) {
	var p policy
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		return p, e
	}
	script := "$includeRules=$false\n"
	if rules {
		script = "$includeRules=$true\n"
	}
	chars := utf16.Encode([]rune(script + queryPolicy))
	buf := make([]byte, len(chars)*2)
	for i, c := range chars {
		binary.LittleEndian.PutUint16(buf[2*i:], c)
	}
	ctx, stop := context.WithTimeout(ctx, 25*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(buf))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	data, e := cmd.Output()
	if ctx.Err() != nil {
		return p, ctx.Err()
	}
	if e != nil {
		return p, errors.New("无法读取 Windows 防火墙策略，请确认防火墙服务已启动，或请管理员核对策略读取权限")
	}
	if json.Unmarshal(data, &p) != nil || len(p.Profiles) != 3 {
		return p, errors.New("Windows 未返回完整的防火墙配置文件")
	}
	return p, nil
}
