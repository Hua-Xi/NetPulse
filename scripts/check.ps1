param([switch]$SkipInstall)
$ErrorActionPreference='Stop'
$projectRoot=Split-Path -Parent $PSScriptRoot
Push-Location $projectRoot
try {
    Push-Location frontend
    try {
        if (-not $SkipInstall) { & npm.cmd ci --no-audit --no-fund; if ($LASTEXITCODE -ne 0) { throw '前端依赖还原失败' } }
        & npm.cmd run typecheck
        if ($LASTEXITCODE -ne 0) { throw 'TypeScript 类型检查失败' }
        & npm.cmd test
        if ($LASTEXITCODE -ne 0) { throw '前端图表或 Markdown 回归测试失败' }
        & npm.cmd run build
        if ($LASTEXITCODE -ne 0) { throw '前端类型检查或构建失败' }
    } finally { Pop-Location }
    & go vet ./...
    if ($LASTEXITCODE -ne 0) { throw 'Go 静态检查失败' }
    if (-not (Get-Command gcc -ErrorAction SilentlyContinue)) { throw 'race 检查需要 Windows x64 GCC/MinGW；请把其 bin 目录加入 PATH。普通产品构建不需要 GCC。' }
    $oldCGO=$env:CGO_ENABLED
    try {
        $env:CGO_ENABLED='1'
        & go test -race -count=2 ./...
        if ($LASTEXITCODE -ne 0) { throw 'Go 并发检查或测试失败' }
    } finally { $env:CGO_ENABLED=$oldCGO }
} finally { Pop-Location }
