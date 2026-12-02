//go:build windows

package netcard

import (
	"context"
	"time"
)

// The PowerShell source is constant. The JSON data arrives on stdin and is never evaluated as code.
const rescuePayload = "$p=[Console]::In.ReadToEnd()|ConvertFrom-Json\n"
const rescueSelection = `
$n=[int]$p.index
$a=@(Get-NetAdapter -IncludeHidden | Where-Object ifIndex -eq $n)
if($a.Count -ne 1 -or [string]$a[0].InterfaceGuid -ne [string]$p.id){throw 'NETPULSE_ADAPTER_CHANGED'}
$a=$a[0]
$guid=([guid]$a.InterfaceGuid).ToString('N')
$group='NetPulse LAN diagnostics'
`

func (WindowsExecutor) details(ctx context.Context, a Adapter) (RescueState, error) {
	var r RescueState
	err := powerShell(ctx, rescuePayload+rescueSelection+`
$profile=@(Get-NetConnectionProfile -InterfaceIndex $n -ErrorAction SilentlyContinue)
$category=if($profile.Count -eq 1){[string]$profile[0].NetworkCategory}else{''}
$rules=@(Get-NetFirewallRule -PolicyStore PersistentStore -Group $group -ErrorAction SilentlyContinue | Where-Object { $_.Enabled -eq 'True' })
$enabled=@(foreach($v in @('icmp','snmp','tftp','http')){if($rules.Name -contains "NetPulse-$guid-$v"){$v}})
@{category=$category;firewall=$enabled}|ConvertTo-Json -Depth 3 -Compress
`, RescueRequest{Index: a.Index, ID: a.ID}, &r, 20*time.Second)
	return r, err
}

func (WindowsExecutor) command(ctx context.Context, a Adapter, r RescueRequest) error {
	// The backend has already compared the GUID and index. Recheck in the process making the change.
	selection := rescueSelection
	if a.ID == "" {
		selection = ""
	}
	return powerShell(ctx, rescuePayload+selection+rescueNative+rescueMutation, r, nil, 45*time.Second)
}

// Keep native program selection and exit-code handling outside the operation dispatch.
const rescueNative = `
function Invoke-NetPulseNative([string]$program,[string[]]$arguments){
 if($program -notin @('nbtstat.exe','netsh.exe')){throw 'NETPULSE_NATIVE'}
 & (Join-Path ([Environment]::SystemDirectory) $program) @arguments | Out-Null
 if($LASTEXITCODE -ne 0){throw 'NETPULSE_NATIVE'}
}
`
const rescueMutation = `
function DHCP($method){
 $cfg=@(Get-CimInstance -ClassName Win32_NetworkAdapterConfiguration | Where-Object { $_.InterfaceIndex -eq $n -and $_.DHCPEnabled -and ([guid]$_.SettingID) -eq ([guid]$a.InterfaceGuid) })
 if($cfg.Count -ne 1){throw 'NETPULSE_DHCP'}
 $result=Invoke-CimMethod -InputObject $cfg[0] -MethodName $method
 if($result.ReturnValue -notin @(0,1)){throw 'NETPULSE_DHCP'}
}
function SetCategory($category){
 $profile=@(Get-NetConnectionProfile -InterfaceIndex $n)
 if($profile.Count -ne 1 -or $profile[0].NetworkCategory -eq 'DomainAuthenticated'){throw 'NETPULSE_PROFILE'}
 $profile[0] | Set-NetConnectionProfile -NetworkCategory $category
}
function RouteRows($store){
 Get-NetRoute -PolicyStore $store -ErrorAction Stop | Where-Object {
  $_.InterfaceIndex -eq $n -and $_.Protocol -eq 'NetMgmt' -and $_.DestinationPrefix -ne '0.0.0.0/0' -and $_.DestinationPrefix -eq [string]$p.destination -and $_.NextHop -eq [string]$p.nextHop
 }
}
function Firewall($add){
 $preset=[string]$p.preset
 $name="NetPulse-$guid-$preset"
 $existing=@(Get-NetFirewallRule -PolicyStore PersistentStore -Name $name -ErrorAction SilentlyContinue)
 if($existing.Count -gt 0){
  if($existing.Count -ne 1 -or $existing[0].Group -ne $group){throw 'NETPULSE_FIREWALL'}
  if(!$add){$existing[0]|Remove-NetFirewallRule;return}
 }
 if(!$add){return}
 $spec=@{Name=$name;PolicyStore='PersistentStore';Direction='Inbound';Action='Allow';RemoteAddress='LocalSubnet';InterfaceAlias=[System.Management.Automation.WildcardPattern]::Escape([string]$a.Name);Profile='Any';Enabled='True'}
 switch($preset){
  'icmp'{$spec.Protocol='ICMPv4';$spec.IcmpType=8}
  'snmp'{$spec.Protocol='UDP';$spec.LocalPort=161}
  'tftp'{$spec.Protocol='UDP';$spec.LocalPort=69}
  'http'{$spec.Protocol='TCP';$spec.LocalPort=8080}
  default{throw 'NETPULSE_FIREWALL'}
 }
 if($existing.Count -eq 1){Set-NetFirewallRule @spec | Out-Null}
 else{New-NetFirewallRule @spec -DisplayName "NetPulse $preset ($($a.Name))" -Group $group | Out-Null}
}
switch($p.action){
 'engineeringStatic'{Set-NetIPInterface -InterfaceIndex $n -AddressFamily IPv4 -PolicyStore ActiveStore -Dhcp Disabled}
 'engineeringDHCP'{Set-NetIPInterface -InterfaceIndex $n -AddressFamily IPv4 -PolicyStore ActiveStore -Dhcp Enabled}
 'release'{DHCP 'ReleaseDHCPLease'}
 'renew'{DHCP 'RenewDHCPLease'}
 'flushDNS'{Clear-DnsClientCache}
 'clearARP'{Get-NetNeighbor -AddressFamily IPv4 -PolicyStore ActiveStore | Where-Object { $_.InterfaceIndex -eq $n -and $_.State -ne 'Permanent' } | Remove-NetNeighbor -Confirm:$false}
 'netbios'{Invoke-NetPulseNative 'nbtstat.exe' @('-R')}
 'disable'{$a | Disable-NetAdapter -Confirm:$false}
 'enable'{$a | Enable-NetAdapter -Confirm:$false}
 'winsock'{Invoke-NetPulseNative 'netsh.exe' @('winsock','reset')}
 'tcpip'{Invoke-NetPulseNative 'netsh.exe' @('int','ip','reset')}
 'private'{SetCategory 'Private'}
 'public'{SetCategory 'Public'}
 'routeAdd'{
  if(([string]$p.destination).EndsWith('/0')){throw 'NETPULSE_ROUTE'}
  New-NetRoute -PolicyStore ActiveStore -DestinationPrefix ([string]$p.destination) -InterfaceIndex $n -NextHop ([string]$p.nextHop) -RouteMetric 256 | Out-Null
 }
 'routeRemove'{
  if(([string]$p.destination).EndsWith('/0') -or @(RouteRows 'ActiveStore').Count -ne 1){throw 'NETPULSE_ROUTE'}
  RouteRows 'PersistentStore' | Remove-NetRoute -Confirm:$false
  RouteRows 'ActiveStore' | Remove-NetRoute -Confirm:$false
 }
 'firewallAdd'{Firewall $true}
 'firewallRemove'{Firewall $false}
 'powerOff'{
  $device=@(Get-CimInstance -ClassName Win32_NetworkAdapter | Where-Object { $_.InterfaceIndex -eq $n -and $_.GUID -and ([guid]$_.GUID) -eq ([guid]$a.InterfaceGuid) })
  if($device.Count -ne 1 -or !$device[0].PNPDeviceID){throw 'NETPULSE_POWER'}
  $instance=[string]$device[0].PNPDeviceID + '_'
  $settings=@(Get-CimInstance -Namespace root/wmi -ClassName MSPower_DeviceEnable -ErrorAction SilentlyContinue | Where-Object { $_.InstanceName.StartsWith($instance,[StringComparison]::OrdinalIgnoreCase) -and $_.InstanceName.Substring($instance.Length) -match '^\d+$' })
  if($settings.Count -ne 1){throw 'NETPULSE_POWER'}
  Set-CimInstance -InputObject $settings[0] -Property @{Enable=$false} | Out-Null
 }
 default{throw '未知急救操作'}
}
`
