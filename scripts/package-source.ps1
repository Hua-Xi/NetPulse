param([string]$Destination)
$ErrorActionPreference='Stop'
$projectRoot=(Resolve-Path (Split-Path -Parent $PSScriptRoot)).Path
if (-not $Destination) { $Destination=Join-Path (Split-Path -Parent $projectRoot) ("NetPulse-" + (Get-Content -LiteralPath (Join-Path $projectRoot VERSION) -Raw).Trim() + "-source.zip") }
$archivePath=[IO.Path]::GetFullPath($Destination)
if ($archivePath.StartsWith($projectRoot+[IO.Path]::DirectorySeparatorChar,[StringComparison]::OrdinalIgnoreCase)) { throw '请把源码 ZIP 输出到项目目录之外，避免把 ZIP 自身打入包内。' }
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$fileStream=[IO.File]::Open($archivePath,[IO.FileMode]::Create)
try {
    $archive=New-Object IO.Compression.ZipArchive($fileStream,[IO.Compression.ZipArchiveMode]::Create)
    try {
        Get-ChildItem -LiteralPath $projectRoot -File -Recurse -Force | ForEach-Object {
            $relative=$_.FullName.Substring($projectRoot.Length+1).Replace([char]92,[char]47)
            if ($relative -match '(^|/)(node_modules|[.]git|[.]local|reports|[.]vite)(/|$)' -or ($relative -match '(^|/)screenshots/' -and $relative -notmatch '^docs/screenshots/') -or $_.Name -ieq 'nul' -or $relative -match '^(mobile|community-playbooks|build/bin|frontend/dist)/' -or $relative -match '[.](exe|apk|dll|syso|keystore|jks|p12|db|db-wal|db-shm|test|md5|tsbuildinfo|log|tmp)$') { return }
            [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive,$_.FullName,$relative,[IO.Compression.CompressionLevel]::Optimal) | Out-Null
        }
    } finally { $archive.Dispose() }
} finally { $fileStream.Dispose() }
Get-FileHash -LiteralPath $archivePath -Algorithm SHA256
