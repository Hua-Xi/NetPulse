[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$ErrorActionPreference='Stop'
$reply='操作未完成，请以管理员身份运行，并检查队列是否仍存在'
try {
 $arg=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::In.ReadToEnd())) | ConvertFrom-Json
 $principal=[Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
 if(!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)){$reply='请以管理员身份运行，再确认所选打印队列';throw 'admin'}
 $all=@(Get-CimInstance -Query 'SELECT Name,PortName,Local,Network FROM Win32_Printer')
 $q=@($all|Where-Object {$_.Name -eq $arg.queue})
 if($q.Count -ne 1 -or !$q[0].Local -or $q[0].Network){throw 'queue'}
 $q=$q[0]
 switch -Exact ($arg.action){
  'clear_queue' {
    $pending=@(Get-CimInstance -Query 'SELECT Name FROM Win32_PrintJob' | Where-Object {($_.Name -replace ',\s*\d+$','') -eq $q.Name})
    if($pending.Count -eq 0){$reply='这个队列已没有待打印任务，未重启服务';throw 'empty'}
    $out=Invoke-CimMethod -InputObject $q -MethodName CancelAllJobs
    if($out.ReturnValue -ne 0){throw 'cancel'}
    $reply='已请求取消该队列的任务，打印服务重启未完成，请检查服务状态'
    Restart-Service -Name Spooler -ErrorAction Stop
    if((Get-Service Spooler).Status -ne 'Running'){throw 'service'}
  }
  'rebind_wsd' {
    if($q.PortName -notlike 'WSD-*'){$reply='这个队列现在没有使用 WSD，请重新取证';throw 'port'}
    $port='NetPulse_RAW_'+$arg.ip
    # $port consists of a fixed prefix and the IP validated by the backend.
    $existing=@(Get-CimInstance -Namespace root/StandardCimv2 -Query "SELECT Name FROM MSFT_PrinterPort WHERE Name='$port'")
    if($existing.Count){
      $tcp=@(Get-CimInstance -Query "SELECT Name,HostAddress,PortNumber,Protocol FROM Win32_TCPIPPrinterPort WHERE Name='$port'")
      if($tcp.Count -ne 1 -or $tcp[0].HostAddress -ne $arg.ip -or $tcp[0].PortNumber -ne 9100 -or $tcp[0].Protocol -ne 1){$reply='同名端口配置不同，已停止改绑';throw 'collision'}
    }
    $dest=@(Get-Printer|Where-Object {$_.Name -eq $q.Name -and $_.PortName -eq $q.PortName})
    if($dest.Count -ne 1){throw 'stale'}
    $created=$false
    if(!$existing.Count){Add-PrinterPort -Name $port -PrinterHostAddress $arg.ip -PortNumber 9100;$created=$true}
    try {Set-Printer -InputObject $dest[0] -PortName $port} catch {
      if($created -and !(@(Get-Printer|Where-Object {$_.PortName -eq $port}).Count)){Remove-PrinterPort -Name $port}
      throw
    }
  }
  'disable_snmp' {
    if(@($all|Where-Object {$_.PortName -eq $q.PortName}).Count -ne 1){$reply='多个队列共用该端口，请先安排单独的标准端口';throw 'shared'}
    # prnport is the Windows print administrator's supported local port editor.
    # Keep native arguments separate and pass only concrete endpoint and spool settings.
    if($q.PortName -notmatch '^[\p{L}\p{N}_.: ][\p{L}\p{N}_.: -]{0,127}$'){$reply='端口名称需在打印机属性中手工核对';throw 'name'}
    $query="SELECT Name,HostAddress,PortNumber,Protocol,Queue,ByteCount,SNMPEnabled FROM Win32_TCPIPPrinterPort WHERE Name='$($q.PortName)'"
    $ports=@(Get-CimInstance -Query $query)
    if($ports.Count -ne 1 -or !$ports[0].SNMPEnabled){$reply='端口状态已变，请重新取证';throw 'port'}
    $p=$ports[0]
    if($p.HostAddress -notmatch '^[a-zA-Z0-9:][a-zA-Z0-9.:-]{0,252}$'){throw 'host'}
    $params=@('-t','-r',$q.PortName,'-md','-h',$p.HostAddress)
    if($p.Protocol -eq 1){$params+=@('-o','raw','-n',([string]$p.PortNumber))}
    elseif($p.Protocol -eq 2 -and $p.Queue -match '^[\p{L}\p{N}_][\p{L}\p{N}_. -]{0,126}$'){
      $params+=@('-o','lpr','-q',$p.Queue)
      if($p.ByteCount){$params+='-2e'}else{$params+='-2d'}
    }else{$reply='当前端口协议或队列名需要在打印机属性中手工核对';throw 'protocol'}
    $base=Join-Path ([Environment]::SystemDirectory) 'Printing_Admin_Scripts'
    $vbs=Get-ChildItem -LiteralPath $base -Directory | Where-Object { !($_.Attributes -band [IO.FileAttributes]::ReparsePoint) } | ForEach-Object {
      $tool=Join-Path $_.FullName 'prnport.vbs'
      if(Test-Path -LiteralPath $tool -PathType Leaf){Get-Item -LiteralPath $tool}
    }|Where-Object {!($_.Attributes -band [IO.FileAttributes]::ReparsePoint)}|Select-Object -First 1
    if(!$vbs){$reply='未安装 Windows 打印管理脚本，请到打印机属性取消 SNMP 状态检测';throw 'missing'}
    & (Join-Path ([Environment]::SystemDirectory) 'cscript.exe') '//NoLogo' '//B' $vbs.FullName @params | Out-Null
    if($LASTEXITCODE -ne 0){throw 'prnport'}
    $check=@(Get-CimInstance -Query $query)
    if($check.Count -ne 1 -or $check[0].SNMPEnabled -or $check[0].Protocol -ne $p.Protocol -or $check[0].HostAddress -ne $p.HostAddress -or $check[0].PortNumber -ne $p.PortNumber -or $check[0].Queue -ne $p.Queue -or $check[0].ByteCount -ne $p.ByteCount){$reply='端口回读结果与预期不同，请在打印机属性中核对';throw 'verify'}
  }
  default {throw 'action'}
 }
 $reply='ok'
}catch{}
ConvertTo-Json -InputObject $reply -Compress
