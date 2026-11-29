param([string]$OutFile = (Join-Path $PSScriptRoot 'NetPulse-selfcheck.json'))
$ErrorActionPreference = 'Stop'
$watch = [Diagnostics.Stopwatch]::StartNew()
function Start-Reader($name, $arguments) {
    $si = New-Object Diagnostics.ProcessStartInfo
    $si.FileName = Join-Path ([Environment]::SystemDirectory) $name
    $si.Arguments = $arguments
    $si.UseShellExecute = $false
    $si.CreateNoWindow = $true
    $si.RedirectStandardOutput = $true
    $proc = [Diagnostics.Process]::Start($si)
    return @{ proc = $proc; text = $proc.StandardOutput.ReadToEndAsync() }
}
function Empty-Probe { return @{ state = 'unknown'; ms = -1 } }
$r = [ordered]@{ schema='netpulse.selfcheck/1'; checkedAt=[DateTime]::UtcNow.ToString('o'); adapters=-1; wifiSignal=-1; proxy='unknown'; routes=-1; defaultRoutes=-1; gateway=(Empty-Probe); dns=(Empty-Probe); internet=(Empty-Probe) }
$helpers = @{}
$pings = @{}
try {
    try { $helpers.wifi = Start-Reader 'netsh.exe' 'wlan show interfaces' } catch {}
    try { $helpers.routes = Start-Reader 'route.exe' 'print -4' } catch {}
    try {
        $v = Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings'
        $r.proxy = if ($v.ProxyEnable -eq 1) { 'on' } else { 'off' }
    } catch {}
    $targets = @{ internet = '223.5.5.5' }
    try {
        $links = @([Net.NetworkInformation.NetworkInterface]::GetAllNetworkInterfaces() | Where-Object { $_.OperationalStatus -eq 'Up' -and $_.NetworkInterfaceType -ne 'Loopback' })
        $r.adapters = $links.Count
        foreach ($link in $links) {
            $ip = $link.GetIPProperties()
            $gw = @($ip.GatewayAddresses | Where-Object { $_.Address.AddressFamily -eq 'InterNetwork' } | Select-Object -First 1)
            if ($gw.Count) {
                $targets.gateway = $gw[0].Address
                $dns = @($ip.DnsAddresses | Where-Object AddressFamily -eq InterNetwork | Select-Object -First 1)
                if ($dns.Count) { $targets.dns = $dns[0] }
                break
            }
        }
    } catch {}
    foreach ($k in $targets.Keys) {
        try {
            $p = New-Object Net.NetworkInformation.Ping
            $pings[$k] = @{ sender=$p; task=$p.SendPingAsync([Net.IPAddress]::Parse([string]$targets[$k]), 1400) }
        } catch {}
    }
    foreach ($k in $pings.Keys) {
        try {
            if ($pings[$k].task.Wait([Math]::Max(0, [int](8500-$watch.ElapsedMilliseconds)))) {
                $reply = $pings[$k].task.Result
                if ($reply.Status -eq 'Success') { $r[$k]=@{state='ok'; ms=$reply.RoundtripTime} } else { $r[$k]=@{state='fail';ms=-1} }
            }
        } catch {}
    }
    foreach ($k in $helpers.Keys) {
        $h=$helpers[$k]
        if ($h.text.Wait([Math]::Max(0,[int](8500-$watch.ElapsedMilliseconds)))) {
            $lines = $h.text.Result -split '\r?\n'
            if ($k -eq 'wifi') {
                foreach ($line in $lines) { if ($line -match ':\s*(\d{1,3})\s*%\s*$') { $r.wifiSignal=[int]$Matches[1]; break } }
            } else {
                $rows=@($lines | Where-Object { $_ -match '^\s*\d+\.\d+\.\d+\.\d+\s+\d+\.\d+\.\d+\.\d+\s+\S+\s+\d+\.\d+\.\d+\.\d+\s+\d+\s*$' })
                $r.routes=$rows.Count
                $r.defaultRoutes=@($rows | Where-Object { $_ -match '^\s*0\.0\.0\.0\s+0\.0\.0\.0\s' }).Count
            }
        }
    }
} finally {
    foreach ($h in $helpers.Values) { try { if (!$h.proc.HasExited) { $h.proc.Kill() }; $h.proc.Dispose() } catch {} }
    foreach ($p in $pings.Values) { try { $p.sender.Dispose() } catch {} }
}
[IO.File]::WriteAllText($OutFile, ($r | ConvertTo-Json -Depth 4), (New-Object Text.UTF8Encoding($false)))
Write-Output ("自检已完成，请把这份报告发给网管：" + $OutFile)
