param([switch]$SkipFrontend)
$ErrorActionPreference='Stop'
$projectRoot=Split-Path -Parent $PSScriptRoot
Push-Location $projectRoot
$oldCGO=$env:CGO_ENABLED
try {
    if (-not (Get-Command wails -ErrorAction SilentlyContinue)) { throw '请先运行 go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2，并将 Go bin 目录加入 PATH。' }
    $env:CGO_ENABLED='0'
    if ($SkipFrontend) { & wails build -s -platform windows/amd64 -webview2 error -trimpath }
    else { & wails build -platform windows/amd64 -webview2 error -trimpath }
    if ($LASTEXITCODE -ne 0) { throw '桌面构建失败' }
    & go build -trimpath -o build/bin/netpulse-cli.exe ./cmd/netpulse-cli
    if ($LASTEXITCODE -ne 0) { throw 'CLI 构建失败' }
    $dataOutput=Join-Path $projectRoot 'build/bin/data'
    New-Item -ItemType Directory -Force -Path $dataOutput | Out-Null
    Get-ChildItem -LiteralPath data | Where-Object { $_.Extension -ne '.go' } | Copy-Item -Destination $dataOutput -Recurse -Force
    Copy-Item -LiteralPath VERSION,README.md,LICENSE -Destination build/bin -Force
} finally { $env:CGO_ENABLED=$oldCGO; Pop-Location }
