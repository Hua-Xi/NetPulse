[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$ErrorActionPreference='Stop'
$warnings=@()
$os=Get-CimInstance -Query 'SELECT Caption,Version,BuildNumber,OSArchitecture FROM Win32_OperatingSystem'
$r=@{os="$($os.Caption) $($os.Version) (Build $($os.BuildNumber))";bits=$os.OSArchitecture;queues=@();events=@();spooler='未知';managedDefault=$null}
try {$r.spooler=(Get-Service -Name Spooler).Status.ToString()} catch {$warnings+='无法读取打印服务状态'}
$v=Get-ItemPropertyValue -LiteralPath 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\Windows' -Name LegacyDefaultPrinterMode -ErrorAction SilentlyContinue
if($null -ne $v){$r.managedDefault=($v -eq 0)}
$drivers=@{}
try {Get-CimInstance -Namespace root/StandardCimv2 -Query 'SELECT Name,MajorVersion,DriverVersion FROM MSFT_PrinterDriver'|ForEach-Object {$drivers[$_.Name]=$_}} catch {$warnings+='未取得驱动版本'}
$ports=@{}
try {Get-CimInstance -Query 'SELECT Name,HostAddress,PortNumber,Protocol,SNMPEnabled FROM Win32_TCPIPPrinterPort'|ForEach-Object {$ports[$_.Name]=$_}} catch {$warnings+='未取得标准端口状态'}
$jobs=@{}; $jobRead=$true
try {
 Get-CimInstance -Query 'SELECT Name,TimeSubmitted FROM Win32_PrintJob' | ForEach-Object {
  $name=$_.Name -replace ',\s*\d+$',''
  if(!$jobs.ContainsKey($name)){$jobs[$name]=@{count=0;age=0}}
  $jobs[$name].count++
  if($_.TimeSubmitted){$jobs[$name].age=[Math]::Max([double]$jobs[$name].age,((Get-Date)-$_.TimeSubmitted).TotalSeconds)}
 }
} catch {$jobRead=$false;$warnings+='队列积压数和等待时长未取得'}
try {
 $r.queues=@(Get-CimInstance -Query 'SELECT Name,PortName,DriverName,Default,Network FROM Win32_Printer'|ForEach-Object {
  $p=$ports[$_.PortName];$d=$drivers[$_.DriverName];$type='Local Port'
  if($p){$type='TCP/IP'}elseif($_.PortName -like 'WSD-*'){$type='WSD'}elseif($_.Network){$type='共享'}elseif($_.PortName -like 'USB*'){$type='USB'}elseif($_.PortName -in @('FILE:','PORTPROMPT:','XPSPort:')){$type='虚拟端口'}
  $ver='';$dt=''
  if($d){if($d.MajorVersion){$dt='v'+$d.MajorVersion};if($d.DriverVersion){$n=[uint64]$d.DriverVersion;$ver=@(($n -shr 48), (($n -shr 32) -band 65535),(($n -shr 16) -band 65535),($n -band 65535)) -join '.'}}
  $count=0;$age=0
  if(!$jobRead){$count=-1;$age=-1}elseif($jobs.ContainsKey($_.Name)){$count=$jobs[$_.Name].count;$age=[int]$jobs[$_.Name].age}
  $n=[int]$p.PortNumber;if($p.Protocol -eq 2){$n=515}
  @{name=$_.Name;driver=$_.DriverName;driverType=$dt;driverVersion=$ver;port=$_.PortName;portType=$type;ip=[string]$p.HostAddress;number=$n;snmp=$p.SNMPEnabled;isDefault=[bool]$_.Default;jobs=$count;oldestSeconds=$age}
 })
} catch {$warnings+='无法读取本机队列，请检查打印服务'}
# Inspect typed event fields only. Do not render provider messages or fetch raw event XML.
try {
 $log='Microsoft-Windows-PrintService/Admin'
 $query="*[System[TimeCreated[timediff(@SystemTime) <= 600000]] and (System[EventID=215 or EventID=808] or EventData[Data='0x80070bcb' or Data='0x80070BCB' or Data='2147945419'] or UserData[*[HResult=2147945419 or ErrorCode=2147945419]])]"
 $q=[Diagnostics.Eventing.Reader.EventLogQuery]::new($log,[Diagnostics.Eventing.Reader.PathType]::LogName,$query)
 $q.ReverseDirection=$true
 $reader=[Diagnostics.Eventing.Reader.EventLogReader]::new($q)
 try {
  $sel=[Diagnostics.Eventing.Reader.EventLogPropertySelector]::new([string[]]@("Event/EventData/Data[@Name='ErrorCode']","Event/EventData/Data[@Name='HResult']","Event/UserData/*/ErrorCode","Event/UserData/*/HResult"))
  try {for($i=0;$i -lt 64;$i++){
   $entry=$reader.ReadEvent();if(!$entry){break}
   try {
    $code=''
    foreach($raw in $entry.GetPropertyValues($sel)){
      if(([string]$raw) -match '^0x[A-Fa-f0-9]{1,8}$'){$code=[string]$raw;break}
      if(([string]$raw) -match '^\d{1,10}$' -and [uint64]$raw -le 4294967295 -and [uint64]$raw -gt 0){$code='0x{0:x8}' -f [uint64]$raw;break}
    }
    if($entry.Id -notin @(215,808)){$code='0x80070bcb'}
    $r.events+=@{id=$entry.Id;code=$code;time=$entry.TimeCreated.ToString('o')}
   }finally{$entry.Dispose()}
  }}finally{$sel.Dispose()}
 }finally{$reader.Dispose()}
}catch{$warnings+='近十分钟打印事件未能读取，请查看事件查看器'}
# Group Policy Printers can report the missing-driver HRESULT in the Application log.
# The XPath tests only the numeric error field. No text, queue owner or job data is projected.
try {
 $filter="*[System[Provider[@Name='Group Policy Printers'] and EventID=4098 and TimeCreated[timediff(@SystemTime) <= 600000]] and EventData[Data='0x80070bcb' or Data='0x80070BCB' or Data='2147945419']]"
 $query=[Diagnostics.Eventing.Reader.EventLogQuery]::new('Application',[Diagnostics.Eventing.Reader.PathType]::LogName,$filter)
 $query.ReverseDirection=$true
 $reader=[Diagnostics.Eventing.Reader.EventLogReader]::new($query)
 try {for($i=0;$i -lt 16;$i++){
  $row=$reader.ReadEvent();if(!$row){break}
  try {$r.events+=@{id=$row.Id;time=$row.TimeCreated.ToString('o');code='0x80070bcb'}}finally{$row.Dispose()}
 }}finally{$reader.Dispose()}
}catch{$warnings+='无法读取组策略打印事件'}
$r.findings=@($warnings)
$r|ConvertTo-Json -Depth 5 -Compress
