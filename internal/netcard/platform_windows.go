//go:build windows

package netcard

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type WindowsExecutor struct{}

func (WindowsExecutor) Inspect(ctx context.Context) (Inventory, error) {
	var out Inventory
	err := powerShell(ctx, inventoryScript, nil, &out, 25*time.Second)
	if err == nil {
		out.Admin = windows.GetCurrentProcessToken().IsElevated()
	}
	return out, err
}
func (WindowsExecutor) Apply(ctx context.Context, a Adapter, c Change) error {
	payload := struct {
		Index   int     `json:"index"`
		ID      string  `json:"id"`
		Mode    string  `json:"mode"`
		Profile Profile `json:"profile"`
		Metric  Metric  `json:"metric"`
		Restore Adapter `json:"restore"`
	}{a.Index, a.ID, c.Mode, c.Profile, c.Metric, c.restore}
	err := powerShell(ctx, mutationScript, payload, nil, 25*time.Second)
	if err != nil && strings.Contains(err.Error(), "NETPULSE_ADAPTER_CHANGED") {
		return ErrAdapterChanged
	}
	return err
}
func powerShell(ctx context.Context, script string, input, out any, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	script = "$ErrorActionPreference='Stop';$ProgressPreference='SilentlyContinue';[Console]::InputEncoding=[Text.UTF8Encoding]::new($false);[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false);\n" + script
	wide := utf16.Encode([]rune(script))
	buf := make([]byte, 2*len(wide))
	for i, v := range wide {
		binary.LittleEndian.PutUint16(buf[i*2:], v)
	}
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	executable := filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, executable, "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(buf))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		cmd.Stdin = bytes.NewReader(data)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message := stderr.String()
		if len(message) > 3000 {
			message = message[:3000]
		}
		return fmt.Errorf("Windows 网卡命令失败：%w %s", err, message)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), out)
}

const inventoryScript = `
$netAdapters=@(Get-NetAdapter -IncludeHidden)
$ipifs=@(Get-NetIPInterface -PolicyStore ActiveStore)
$ips=@(Get-NetIPAddress -AddressFamily IPv4 -PolicyStore ActiveStore)
$routes=@(Get-NetRoute -PolicyStore ActiveStore)
$servers=@(Get-DnsClientServerAddress)
$badNeighbors=@(Get-NetNeighbor -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.State -in @('Unreachable','Incomplete') })
$metrics=@{}
foreach($i in $ipifs){$metrics["$($i.InterfaceIndex)/$($i.AddressFamily)"]=[int]$i.InterfaceMetric}
$rt=@(foreach($r in $routes){
 @{index=[int]$r.InterfaceIndex; destination=[string]$r.DestinationPrefix; nextHop=[string]$r.NextHop; metric=[int]$r.RouteMetric; interfaceMetric=[int]$metrics["$($r.InterfaceIndex)/$($r.AddressFamily)"]; protocol=[string]$r.Protocol}
})
$rows=@(foreach($a in $netAdapters){
 $n=[int]$a.ifIndex
 $m=@($ipifs | Where-Object InterfaceIndex -eq $n)
 $v4=@($m | Where-Object AddressFamily -eq 'IPv4')
 $duplex=switch([int]$a.MediaDuplexState){1{'Half'} 2{'Full'} default{'Unknown'}}
 $speed=0
 if($a.Status -eq 'Up'){
  $speed=[double]$a.TransmitLinkSpeed/1000000
  if($speed -le 0 -and "$($a.LinkSpeed)" -match '^([\d.]+)\s*(Gbps|Mbps|Kbps)'){
   $speed=[double]$Matches[1];if($Matches[2] -eq 'Gbps'){$speed*=1000};if($Matches[2] -eq 'Kbps'){$speed/=1000}
  }
 }
 @{index=$n;id=[string]$a.InterfaceGuid;name=[string]$a.Name;mac=[string]$a.MacAddress;status=[string]$a.Status;speedMbps=$speed;duplex=$duplex;
 wired=([bool]$a.HardwareInterface -and ([int]$a.NdisPhysicalMedium -eq 14 -or ([int]$a.NdisPhysicalMedium -eq 0 -and [int]$a.InterfaceType -eq 6)));
 ipv4=($v4.Count -gt 0); dhcp=($v4.Count -gt 0 -and $v4[0].Dhcp -eq 'Enabled');
 addresses=@(foreach($x in $ips | Where-Object InterfaceIndex -eq $n){if($x.PrefixOrigin -eq 'Manual'){@{ip=[string]$x.IPAddress;prefix=[int]$x.PrefixLength;skip=[bool]$x.SkipAsSource}}});
 badNeighbors=@($badNeighbors | Where-Object InterfaceIndex -eq $n | ForEach-Object { [string]$_.IPAddress });
 ipv4Evidence=@(foreach($x in $ips | Where-Object InterfaceIndex -eq $n){@{ip=[string]$x.IPAddress;prefix=[int]$x.PrefixLength;prefixOrigin=[string]$x.PrefixOrigin;suffixOrigin=[string]$x.SuffixOrigin;addressState=[string]$x.AddressState}});
 liveAddresses=@($ips | Where-Object InterfaceIndex -eq $n | ForEach-Object { [string]$_.IPAddress });
 dnsSettings=@(foreach($d in $servers | Where-Object InterfaceIndex -eq $n){
  $family=switch([int]$d.AddressFamily){2{'IPv4'} 23{'IPv6'} default{''}}
  if($family){
   $service=if($family -eq 'IPv4'){'Tcpip'}else{'Tcpip6'}
   $guid=([guid]$a.InterfaceGuid).ToString('B')
   $key=Get-Item -LiteralPath ("HKLM:\SYSTEM\CurrentControlSet\Services\$service\Parameters\Interfaces\$guid") -ErrorAction SilentlyContinue
   $manual=$false
   if($key){$manual= -not [string]::IsNullOrWhiteSpace([string]$key.GetValue('NameServer'))}
   @{family=$family;manual=$manual;servers=@($d.ServerAddresses | Where-Object {$_})}
  }
 });
 dns=@($servers | Where-Object InterfaceIndex -eq $n | ForEach-Object { $_.ServerAddresses } | Where-Object { $_ });
 metrics=@(foreach($i in $m){@{family=[string]$i.AddressFamily;value=[int]$i.InterfaceMetric;automatic=($i.AutomaticMetric -eq 'Enabled')}});
 gateways=@($rt | Where-Object { $_.index -eq $n -and $_.destination -eq '0.0.0.0/0' })}
})
@{adapters=$rows;routes=$rt}|ConvertTo-Json -Depth 8 -Compress
`

const restoreDNSScript = `
function RestoreDNS($index,$settings){
 foreach($entry in $settings){
  if($entry.family -notin @('IPv4','IPv6')){throw 'Invalid DNS family'}
  $config=Get-DnsClientServerAddress -InterfaceIndex $index -AddressFamily $entry.family
  if($entry.manual){
   if(-not $entry.servers){throw 'Missing static DNS servers'}
   Set-DnsClientServerAddress -InputObject $config -ServerAddresses ([string[]]$entry.servers)
  }else{Set-DnsClientServerAddress -InputObject $config -ResetServerAddresses}
 }
}
`
const mutationScript = restoreDNSScript + `
$p=[Console]::In.ReadToEnd()|ConvertFrom-Json
$n=[int]$p.index
$a=@(Get-NetAdapter -IncludeHidden | Where-Object ifIndex -eq $n)
if($a.Count -ne 1 -or [string]$a[0].InterfaceGuid -ne [string]$p.id){throw 'NETPULSE_ADAPTER_CHANGED'}
function SetMetric($m){
 if($m.family -notin @('IPv4','IPv6')){throw 'Invalid address family'}
 if($m.automatic){Set-NetIPInterface -InterfaceIndex $n -AddressFamily $m.family -PolicyStore ActiveStore -AutomaticMetric Enabled}
 else{Set-NetIPInterface -InterfaceIndex $n -AddressFamily $m.family -PolicyStore ActiveStore -InterfaceMetric ([int]$m.value) -AutomaticMetric Disabled}
}
function AddAddresses($rows){
 foreach($x in $rows){
  New-NetIPAddress -InterfaceIndex $n -AddressFamily IPv4 -PolicyStore ActiveStore -IPAddress ([string]$x.ip) -PrefixLength ([byte]$x.prefix) -SkipAsSource ([bool]$x.skip) | Out-Null
 }
 $until=[DateTime]::UtcNow.AddSeconds(5)
 do {
  $pending=$false
  foreach($x in $rows){
   $v=Get-NetIPAddress -InterfaceIndex $n -AddressFamily IPv4 -IPAddress ([string]$x.ip) -PolicyStore ActiveStore
   if($v.AddressState -in @('Duplicate','Invalid')){throw "Windows DAD detected a conflicting address"}
   if($v.AddressState -ne 'Preferred'){$pending=$true}
  }
  if($pending){Start-Sleep -Milliseconds 200}
 } while($pending -and [DateTime]::UtcNow -lt $until)
 if($pending){throw 'Windows did not confirm the IPv4 addresses within the DAD window'}
}
function SetIPv4($dhcp,$addresses,$gateways){
 Set-NetIPInterface -InterfaceIndex $n -AddressFamily IPv4 -PolicyStore ActiveStore -Dhcp Disabled
 Get-NetRoute -AddressFamily IPv4 -PolicyStore ActiveStore |
   Where-Object { $_.InterfaceIndex -eq $n -and $_.DestinationPrefix -eq '0.0.0.0/0' -and $_.Protocol -eq 'NetMgmt' } | Remove-NetRoute -Confirm:$false
 Get-NetIPAddress -AddressFamily IPv4 -PolicyStore ActiveStore |
   Where-Object { $_.InterfaceIndex -eq $n -and $_.PrefixOrigin -eq 'Manual' } | Remove-NetIPAddress -Confirm:$false
 AddAddresses $addresses
 if($dhcp){Set-NetIPInterface -InterfaceIndex $n -AddressFamily IPv4 -PolicyStore ActiveStore -Dhcp Enabled}
 foreach($g in $gateways){
  if($g.nextHop -and $g.protocol -eq 'NetMgmt'){
   New-NetRoute -InterfaceIndex $n -AddressFamily IPv4 -PolicyStore ActiveStore -DestinationPrefix '0.0.0.0/0' -NextHop ([string]$g.nextHop) -RouteMetric ([uint16]$g.metric)|Out-Null
  }
 }
}
switch($p.mode){
 'renewDHCP'{
  $cfg=@(Get-CimInstance Win32_NetworkAdapterConfiguration | Where-Object { $_.InterfaceIndex -eq $n -and $_.DHCPEnabled })
  if ($cfg.Count -ne 1){throw 'DHCP adapter changed'}
  if ((Invoke-CimMethod -InputObject $cfg[0] -MethodName RenewDHCPLease).ReturnValue -ne 0){throw 'Windows could not renew the lease'}
 }
 'repairDNS'{
  $dns=Get-DnsClientServerAddress -InterfaceIndex $n -AddressFamily IPv4
  Clear-DnsClientCache
  Set-DnsClientServerAddress -InputObject $dns -ServerAddresses @('223.5.5.5','119.29.29.29')
 }
 'restoreDNS'{RestoreDNS $n @($p.restore.dnsSettings | Where-Object family -eq 'IPv4')}
 'clearARP'{Get-NetNeighbor -InterfaceIndex $n -AddressFamily IPv4 | Where-Object { $_.State -in @('Unreachable','Incomplete') } | Remove-NetNeighbor -Confirm:$false}
 'flushDNS'{Clear-DnsClientCache}
 'metric'{SetMetric $p.metric}
 'restoreMetrics'{foreach($m in $p.restore.metrics){SetMetric $m}}
 'alias'{
  if((Get-NetIPInterface -InterfaceIndex $n -AddressFamily IPv4 -PolicyStore ActiveStore).Dhcp -eq 'Enabled'){throw 'DHCP mode changed'}
  AddAddresses $p.profile.addresses
 }
 'removeAlias'{
  $owned=@($p.profile.addresses | ForEach-Object { $_.ip })
  Get-NetIPAddress -AddressFamily IPv4 -PolicyStore ActiveStore |
   Where-Object { $_.InterfaceIndex -eq $n -and $_.PrefixOrigin -eq 'Manual' -and $_.IPAddress -in $owned } |
   Remove-NetIPAddress -Confirm:$false
 }
 'profile'{
  $gw=@();if($p.profile.gateway){$gw=@(@{nextHop=$p.profile.gateway;metric=256;protocol='NetMgmt'})}
  SetIPv4 $p.profile.dhcp $p.profile.addresses $gw
 }
 'restoreIP'{SetIPv4 $p.restore.dhcp $p.restore.addresses $p.restore.gateways;RestoreDNS $n $p.restore.dnsSettings}
 default{throw 'Unsupported operation'}
}
`

// Resolve a neighbor on the selected link, independent of the default IP route.
func neighborOccupied(index int, ip string) bool {
	var row struct {
		Addr         [28]byte
		Index        uint32
		LUID         uint64
		Physical     [32]byte
		Length       uint32
		State        uint32
		Flags        uint32
		Reachability uint32
	}
	binary.LittleEndian.PutUint16(row.Addr[:2], 2)
	copy(row.Addr[4:8], net.ParseIP(ip).To4())
	row.Index = uint32(index)
	p := syscall.NewLazyDLL("iphlpapi.dll").NewProc("ResolveIpNetEntry2")
	if p.Find() != nil {
		return true
	}
	rc, _, _ := p.Call(uintptr(unsafe.Pointer(&row)), 0)
	// Windows reports BAD_NET_NAME (67) for an unanswered neighbor lookup.
	// An unsupported call, missing interface or other error is not a clean check.
	return rc != 67
}
