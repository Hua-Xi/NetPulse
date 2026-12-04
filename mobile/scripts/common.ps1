$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
$windowsHost = [System.IO.Path]::DirectorySeparatorChar -eq '\'
$npmTool = if ($windowsHost) { 'npm.cmd' } else { 'npm' }

function Invoke-Checked([string]$Command, [string[]]$Arguments) {
    & $Command @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Command $($Arguments -join ' ') 失败 (退出码 $LASTEXITCODE)" }
}

function Test-CoreElf([string]$Path, [int]$Class, [int]$Machine, [switch]$StaticArmv7) {
    $bytes = [IO.File]::ReadAllBytes($Path)
    if ($bytes.Length -lt 52 -or $bytes[0] -ne 127 -or [Text.Encoding]::ASCII.GetString($bytes,1,3) -ne 'ELF' -or
        $bytes[4] -ne $Class -or $bytes[5] -ne 1 -or [BitConverter]::ToUInt16($bytes,18) -ne $Machine) {
        throw "核心 ELF 架构错误: $Path"
    }
    $kind = [BitConverter]::ToUInt16($bytes,16)
    if ($kind -notin @(2,3)) { throw "核心不能执行: $Path" }
    if ($StaticArmv7) {
        $flags = [BitConverter]::ToUInt32($bytes,36)
        $offset = [long][BitConverter]::ToUInt32($bytes,28)
        $size = [BitConverter]::ToUInt16($bytes,42)
        $count = [BitConverter]::ToUInt16($bytes,44)
        if (($flags -shr 24) -ne 5 -or $kind -ne 2 -or $offset -lt 52 -or $size -lt 32 -or
            $count -eq 0 -or $offset + [long]$size * $count -gt $bytes.Length) {
            throw "32 位兼容核心的 EABI 或程序头无效: $Path"
        }
        $hasLoad = $false
        for ($i = 0; $i -lt $count; $i++) {
            $type = [BitConverter]::ToUInt32($bytes, ($offset + $i * $size))
            if ($type -in @(2,3)) { throw "32 位兼容核心含动态段或解释器: $Path" }
            if ($type -eq 1) { $hasLoad = $true }
        }
        if (-not $hasLoad) { throw "32 位兼容核心缺少可装载段: $Path" }
    }
}

function Build-MobileCore([string]$Destination, [switch]$StrictAndroidArm) {
    $previous = @{}
    foreach ($key in 'GOOS','GOARCH','GOARM','CGO_ENABLED') { $previous[$key] = [Environment]::GetEnvironmentVariable($key) }
    $scratch = Join-Path ([IO.Path]::GetTempPath()) ('netpulse-core-' + [Guid]::NewGuid().ToString('N'))
    $abis = 'arm64-v8a','armeabi-v7a'
    $PSNativeCommandUseErrorActionPreference = $false
    Push-Location (Join-Path $projectRoot 'core')
    try {
        $env:CGO_ENABLED = '0'
        foreach ($abi in $abis) {
            $folder = New-Item -ItemType Directory -Force (Join-Path $scratch $abi)
            $exe = Join-Path $folder.FullName 'libnetpulse_core.so'
            $env:GOOS = 'android'
            $env:GOARCH = if ($abi -eq 'arm64-v8a') { 'arm64' } else { 'arm' }
            $buildArgs = @('build','-trimpath','-buildvcs=false','-ldflags=-s -w','-o',$exe,'./cmd/netpulse-core')
            if ($env:GOARCH -eq 'arm') {
                $env:GOARM = '7'
                if (-not $StrictAndroidArm) { $env:GOOS = 'linux' }
                Invoke-Checked 'go' $buildArgs
            } else {
                Invoke-Checked 'go' $buildArgs
            }
            if ($abi -eq 'arm64-v8a') { Test-CoreElf $exe 2 183 }
            else { Test-CoreElf $exe 1 40 -StaticArmv7:($env:GOOS -eq 'linux') }
            $metadata = & go version -m $exe
            if ($LASTEXITCODE -ne 0) { throw "无法读取核心构建信息: $exe" }
            $settings = @(foreach ($line in $metadata) {
                if ($line -match '^\s*build\s+(\S+)$') { $Matches[1] }
            })
            foreach ($required in 'CGO_ENABLED=0', "GOOS=$env:GOOS", "GOARCH=$env:GOARCH") {
                if ($settings -notcontains $required) { throw "$abi 核心的构建信息缺少 $required" }
            }
            if ($env:GOARCH -eq 'arm' -and -not ($settings -match '^GOARM=7(?:,hardfloat)?$')) {
                throw "$abi 核心的构建信息缺少 GOARM=7"
            }
            Write-Host "$abi 已校验  GOOS=$env:GOOS GOARCH=$env:GOARCH CGO_ENABLED=0"
            $metadata | Write-Host
        }
        # Keep previously verified binaries if either build or verification fails.
        foreach ($abi in $abis) {
            $folder = New-Item -ItemType Directory -Force (Join-Path $Destination $abi)
            $source = Join-Path (Join-Path $scratch $abi) 'libnetpulse_core.so'
            Copy-Item -LiteralPath $source -Destination $folder.FullName -Force
        }
    } finally {
        foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key,$previous[$key]) }
        Pop-Location
        if (Test-Path -LiteralPath $scratch) { Remove-Item -LiteralPath $scratch -Recurse -Force }
    }
}

function Build-Web([switch]$WithTests) {
    Push-Location (Join-Path $projectRoot 'web')
    try {
        Invoke-Checked $npmTool @('ci','--no-audit','--no-fund')
        Invoke-Checked $npmTool @('run','typecheck')
        if ($WithTests) { Invoke-Checked $npmTool @('test') }
        Invoke-Checked $npmTool @('run','build')
    } finally { Pop-Location }
}
