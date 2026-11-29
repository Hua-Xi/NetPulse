//go:build windows

package netcard

import (
	"context"
	"testing"
	"time"
)

// Exercise the PowerShell boundary with local function stubs. No network cmdlet is called.
func TestNativeDNSRestoresPerFamilyPolicy(t *testing.T) {
	const harness = `
function Get-DnsClientServerAddress($InterfaceIndex,$AddressFamily){return "$InterfaceIndex/$AddressFamily"}
function Set-DnsClientServerAddress($InputObject,$ServerAddresses,[switch]$ResetServerAddresses){
 if($ResetServerAddresses){"$InputObject auto"}else{"$InputObject $($ServerAddresses -join ',')"}
}
$settings=@(@{family='IPv4';manual=$true;servers=@('192.0.2.1','192.0.2.2')},@{family='IPv6';manual=$false;servers=@('::1')})
@(RestoreDNS 7 $settings)|ConvertTo-Json -Compress
`
	var got []string
	e := powerShell(context.Background(), restoreDNSScript+harness, nil, &got, 10*time.Second)
	if e != nil || len(got) != 2 || got[0] != "7/IPv4 192.0.2.1,192.0.2.2" || got[1] != "7/IPv6 auto" {
		t.Fatal(got, e)
	}
}
