param([switch]$StrictAndroidArm, [switch]$CompatibilityArm)
. (Join-Path $PSScriptRoot 'common.ps1')
if ($CompatibilityArm -and $StrictAndroidArm) { throw '严格构建与兼容构建不能同时选择。' }
$useStrictArm = $StrictAndroidArm
Push-Location (Join-Path $projectRoot 'core')
$previous = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = '0'
    Invoke-Checked 'go' @('vet','./...')
    $env:CGO_ENABLED = '1'  # 仅宿主机 race 检查使用 C 工具链
    Invoke-Checked 'go' @('test','-race','-count=2','./...')
} finally { $env:CGO_ENABLED = $previous; Pop-Location }
Build-MobileCore -Destination (Join-Path $projectRoot 'build/check') -StrictAndroidArm:$useStrictArm
Build-Web -WithTests
Write-Host '宿主机检查、双 ABI 产物和前端检查通过。上方已列出交付 ELF 的实际 GOOS。'
