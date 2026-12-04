param(
    [ValidateSet('Debug','Release','Both')][string]$Variant = 'Debug',
    [switch]$FieldTest, [switch]$StrictAndroidArm, [switch]$CompatibilityArm
)
. (Join-Path $PSScriptRoot 'common.ps1')
if ($CompatibilityArm -and $StrictAndroidArm) { throw '严格构建与兼容构建不能同时选择。' }
$useStrictArm = $StrictAndroidArm
$mainDir = Join-Path $projectRoot 'android/app/src/main'
Build-MobileCore -Destination (Join-Path $mainDir 'jniLibs') -StrictAndroidArm:$useStrictArm
Build-Web
$target = Join-Path $mainDir 'assets/www'
if (Test-Path -LiteralPath $target) {
    $actual = (Resolve-Path -LiteralPath $target).Path
    $expected = [IO.Path]::GetFullPath($target)
    if ($actual -ne $expected -or ((Get-Item -LiteralPath $actual).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw 'assets/www 路径不符合预期'
    }
    Remove-Item -LiteralPath $actual -Recurse -Force
}
New-Item -Type Directory -Path $target -Force | Out-Null
Get-ChildItem -LiteralPath (Join-Path $projectRoot 'web/dist') | Copy-Item -Destination $target -Recurse
Push-Location (Join-Path $projectRoot 'android')
try {
    $tasks = switch ($Variant) {
        'Debug' { 'assembleDebug' }
        'Release' { 'assembleRelease' }
        'Both' { 'assembleDebug'; 'assembleRelease' }
    }
    if ($FieldTest) { $tasks = @('-PnetpulseFieldTest=true') + @($tasks) }
    if ($windowsHost) { Invoke-Checked '.\gradlew.bat' (@($tasks) + '--console=plain') }
    else { Invoke-Checked 'sh' (@('./gradlew') + @($tasks) + '--console=plain') }
    Write-Host 'APK 位于 android/app/build/outputs/apk/'
} finally { Pop-Location }
