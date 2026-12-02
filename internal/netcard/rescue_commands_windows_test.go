//go:build windows

package netcard

import (
	"context"
	"slices"
	"testing"
	"time"
)

// Exercise the exact PowerShell dispatch with local cmdlet stand-ins. This never
// changes firewall, DHCP, network, route, or power state on the test machine.
const rescuePSMocks = `
$trace=New-Object 'System.Collections.Generic.List[string]'
$id='37c33913-ec30-49dc-ab4d-b660fa5ff668'
function Get-NetAdapter([switch]$IncludeHidden){[pscustomobject]@{ifIndex=6;InterfaceGuid=$id;Name='Local Test'}}
function Get-CimInstance($ClassName,$Namespace){
 switch($ClassName){
  'Win32_NetworkAdapterConfiguration'{[pscustomobject]@{InterfaceIndex=6;DHCPEnabled=$true;SettingID=$id}}
  'Win32_NetworkAdapter'{[pscustomobject]@{InterfaceIndex=6;GUID=$id;PNPDeviceID='demo'}}
  'MSPower_DeviceEnable'{[pscustomobject]@{InstanceName='demo_0'}}
 }
}
function Set-NetIPInterface($InterfaceIndex,$AddressFamily,$PolicyStore,$Dhcp){$trace.Add("mode/$InterfaceIndex/$AddressFamily/$PolicyStore/$Dhcp")}
function Invoke-CimMethod($InputObject,$MethodName){$trace.Add($MethodName);[pscustomobject]@{ReturnValue=0}}
function Invoke-NetPulseNative([string]$program,[string[]]$arguments){$trace.Add("$program $($arguments -join ' ')")}
function Clear-DnsClientCache{$trace.Add('dns')}
function Get-NetNeighbor($AddressFamily,$PolicyStore){foreach($v in @(@(6,'Reachable'),@(6,'Permanent'),@(7,'Stale'))){[pscustomobject]@{InterfaceIndex=$v[0];State=$v[1]}}}
function Remove-NetNeighbor([switch]$Confirm){process{$trace.Add("arp/$($_.InterfaceIndex)/$($_.State)")}}
function Enable-NetAdapter([switch]$Confirm){process{$trace.Add("enable/$($_.ifIndex)")}}
function Disable-NetAdapter([switch]$Confirm){process{$trace.Add("disable/$($_.ifIndex)")}}
function Get-NetConnectionProfile($InterfaceIndex){[pscustomobject]@{NetworkCategory='Public'}}
function Set-NetConnectionProfile($NetworkCategory){process{$trace.Add([string]$NetworkCategory)}}
function New-NetRoute($PolicyStore,$DestinationPrefix,$InterfaceIndex,$NextHop,$RouteMetric){$trace.Add("new/$PolicyStore/$InterfaceIndex/$DestinationPrefix/$NextHop")}
function Get-NetRoute($PolicyStore){foreach($prefix in @('0.0.0.0/0','192.0.2.0/24')){[pscustomobject]@{InterfaceIndex=6;Protocol='NetMgmt';DestinationPrefix=$prefix;NextHop='198.51.100.1';Store=$PolicyStore}}}
function Remove-NetRoute([switch]$Confirm){process{$trace.Add("remove/$($_.Store)/$($_.DestinationPrefix)")}}
function Get-NetFirewallRule($PolicyStore,$Name){if($p.action -eq 'firewallRemove'){[pscustomobject]@{Name=$Name;Group=$group;Enabled='True'}}}
function New-NetFirewallRule($Name,$DisplayName,$Group,$PolicyStore,$Direction,$Action,$RemoteAddress,$InterfaceAlias,$Profile,$Enabled,$Protocol,$IcmpType,$LocalPort){$trace.Add("$Direction/$Action/$RemoteAddress/$InterfaceAlias/$Protocol/$IcmpType/$LocalPort")}
function Remove-NetFirewallRule {process{$trace.Add("revoke/$($_.Name)")}}
function Set-CimInstance($InputObject,$Property){$trace.Add("power/$($InputObject.InstanceName)/$($Property.Enable)")}
$requests=@(foreach($name in @('engineeringStatic','engineeringDHCP','release','renew','flushDNS','clearARP','netbios','disable','enable','winsock','tcpip','private','public','routeAdd','routeRemove','powerOff','firewallRemove')){@{action=$name;index=6;id=$id;preset='icmp';destination='192.0.2.0/24';nextHop='198.51.100.1'}};foreach($v in @('icmp','snmp','tftp','http')){@{action='firewallAdd';index=6;id=$id;preset=$v}})
foreach($p in $requests){& {
`
const rescuePSEnd = `
}}
ConvertTo-Json -InputObject $trace.ToArray() -Compress
`

func TestWindowsRescuePowerShellDispatch(t *testing.T) {
	expected := []string{"mode/6/IPv4/ActiveStore/Disabled", "mode/6/IPv4/ActiveStore/Enabled", "ReleaseDHCPLease", "RenewDHCPLease", "dns", "arp/6/Reachable", "nbtstat.exe -R", "disable/6", "enable/6", "netsh.exe winsock reset", "netsh.exe int ip reset", "Private", "Public", "new/ActiveStore/6/192.0.2.0/24/198.51.100.1", "remove/PersistentStore/192.0.2.0/24", "remove/ActiveStore/192.0.2.0/24", "power/demo_0/False", "revoke/NetPulse-37c33913ec3049dcab4db660fa5ff668-icmp", "Inbound/Allow/LocalSubnet/Local Test/ICMPv4/8/", "Inbound/Allow/LocalSubnet/Local Test/UDP//161", "Inbound/Allow/LocalSubnet/Local Test/UDP//69", "Inbound/Allow/LocalSubnet/Local Test/TCP//8080"}
	var got []string
	err := powerShell(context.Background(), rescuePSMocks+rescueSelection+rescueMutation+rescuePSEnd, nil, &got, 20*time.Second)
	if err != nil || !slices.Equal(got, expected) {
		t.Fatal(got, err)
	}
}
