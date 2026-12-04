param(
  [ValidateSet('amd64', 'arm64')]
  [string]$Arch = 'amd64',
  [string]$OutputRoot = '',
  [switch]$SkipWindows
)

$ErrorActionPreference = 'Stop'

$scriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$repoRoot = [System.IO.Path]::GetFullPath((Join-Path $scriptRoot '..'))
$adminRoot = Join-Path $repoRoot 'admin-go'
$backendDir = Join-Path $adminRoot 'backend'
$frontendDir = Join-Path $adminRoot 'frontend'
$frontendDistDir = Join-Path $frontendDir 'dist'
$embeddedDistDir = Join-Path $backendDir 'webui\dist'

if ([string]::IsNullOrWhiteSpace($OutputRoot)) {
  $OutputRoot = Join-Path $adminRoot 'release'
}
$outputRootFull = [System.IO.Path]::GetFullPath($OutputRoot)
$linuxName = "novel-admin-linux-$Arch"
$linuxDir = Join-Path $outputRootFull $linuxName
$linuxBinary = Join-Path $linuxDir 'novel-admin'
$linuxArchive = Join-Path $outputRootFull "$linuxName.tar.gz"
$windowsBinary = Join-Path $outputRootFull 'novel-admin.exe'

function Remove-BuildDirectory([string]$Path, [string]$ParentPath) {
  $fullPath = [System.IO.Path]::GetFullPath($Path)
  $parentFull = [System.IO.Path]::GetFullPath($ParentPath)
  if ([System.IO.Path]::GetDirectoryName($fullPath) -ne $parentFull) {
    throw "Refusing to remove a directory outside its expected parent: $fullPath"
  }
  if (Test-Path -LiteralPath $fullPath) {
    $item = Get-Item -LiteralPath $fullPath -Force
    if (!$item.PSIsContainer -or ($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint)) {
      throw "Build directory must be an ordinary directory: $fullPath"
    }
    Remove-Item -LiteralPath $fullPath -Recurse -Force
  }
}

foreach ($required in @((Join-Path $frontendDir 'package.json'), (Join-Path $backendDir 'go.mod'), (Join-Path $backendDir '.env.example'))) {
  if (!(Test-Path -LiteralPath $required)) { throw "Required file was not found: $required" }
}
foreach ($tool in @('npm', 'go')) {
  if (!(Get-Command $tool -ErrorAction SilentlyContinue)) { throw "$tool is required to package the admin backend." }
}

New-Item -ItemType Directory -Force -Path $outputRootFull | Out-Null
$buildTempDir = Join-Path $outputRootFull ('.tmp-admin-build-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $buildTempDir | Out-Null
$oldTemp = $env:TEMP
$oldTmp = $env:TMP
$oldTmpdir = $env:TMPDIR
$oldGoos = $env:GOOS
$oldGoarch = $env:GOARCH
$oldCgo = $env:CGO_ENABLED

try {
  $env:TEMP = $buildTempDir
  $env:TMP = $buildTempDir
  $env:TMPDIR = $buildTempDir

  Push-Location $frontendDir
  try {
    $npmBin = Join-Path $frontendDir 'node_modules\.bin\vite.cmd'
    if (!(Test-Path -LiteralPath $npmBin)) {
      Write-Host 'Installing admin frontend dependencies...'
      & npm install
      if ($LASTEXITCODE -ne 0) { throw "admin frontend npm install failed with exit code $LASTEXITCODE" }
    }
    Write-Host 'Building admin frontend...'
    & npm run build
    if ($LASTEXITCODE -ne 0) { throw "admin frontend build failed with exit code $LASTEXITCODE" }
  } finally { Pop-Location }

  if (!(Test-Path -LiteralPath (Join-Path $frontendDistDir 'index.html'))) {
    throw "admin frontend build output was not found: $frontendDistDir"
  }

  Remove-BuildDirectory $embeddedDistDir (Join-Path $backendDir 'webui')
  New-Item -ItemType Directory -Force -Path $embeddedDistDir | Out-Null
  Copy-Item -Path (Join-Path $frontendDistDir '*') -Destination $embeddedDistDir -Recurse -Force

  Push-Location $backendDir
  try {
    $env:GOOS = $null
    $env:GOARCH = $null
    $env:CGO_ENABLED = '0'
    Write-Host 'Testing embedded admin frontend...'
    & go test -tags embedded_admin_frontend ./webui
    if ($LASTEXITCODE -ne 0) { throw "embedded admin frontend test failed with exit code $LASTEXITCODE" }

    Remove-BuildDirectory $linuxDir $outputRootFull
    New-Item -ItemType Directory -Force -Path $linuxDir | Out-Null
    $env:GOOS = 'linux'
    $env:GOARCH = $Arch
    $env:CGO_ENABLED = '0'
    Write-Host "Building Linux admin backend ($Arch)..."
    & go build -tags embedded_admin_frontend -trimpath -ldflags '-s -w' -o $linuxBinary .
    if ($LASTEXITCODE -ne 0) { throw "Linux admin backend build failed with exit code $LASTEXITCODE" }

    if (!$SkipWindows) {
      $env:GOOS = 'windows'
      $env:GOARCH = 'amd64'
      Write-Host 'Building Windows admin backend...'
      & go build -tags embedded_admin_frontend -trimpath -ldflags '-s -w' -o $windowsBinary .
      if ($LASTEXITCODE -ne 0) { throw "Windows admin backend build failed with exit code $LASTEXITCODE" }
    }
  } finally { Pop-Location }

  Copy-Item -LiteralPath (Join-Path $backendDir '.env.example') -Destination (Join-Path $linuxDir '.env') -Force
  Copy-Item -LiteralPath (Join-Path $backendDir 'DEPLOY-LINUX.md') -Destination (Join-Path $linuxDir 'DEPLOY-LINUX.md') -Force
  Copy-Item -LiteralPath (Join-Path $backendDir 'nginx.embedded.conf.example') -Destination (Join-Path $linuxDir 'nginx.conf.example') -Force
  $runScript = @'
#!/usr/bin/env sh
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
cd "$SCRIPT_DIR"

chmod +x ./novel-admin 2>/dev/null || true
exec ./novel-admin
'@
  [System.IO.File]::WriteAllText((Join-Path $linuxDir 'start.sh'), ($runScript.Replace("`r`n", "`n") + "`n"), (New-Object System.Text.UTF8Encoding($false)))

  if (Test-Path -LiteralPath $linuxArchive) { Remove-Item -LiteralPath $linuxArchive -Force }
  Push-Location $outputRootFull
  try {
    $tar = Get-Command tar -ErrorAction SilentlyContinue
    if ($tar) {
      & tar -czf $linuxArchive $linuxName
      if ($LASTEXITCODE -ne 0) { throw "tar failed with exit code $LASTEXITCODE" }
    }
  } finally { Pop-Location }
} finally {
  $env:TEMP = $oldTemp
  $env:TMP = $oldTmp
  $env:TMPDIR = $oldTmpdir
  $env:GOOS = $oldGoos
  $env:GOARCH = $oldGoarch
  $env:CGO_ENABLED = $oldCgo
  Remove-BuildDirectory $embeddedDistDir (Join-Path $backendDir 'webui')
  Remove-BuildDirectory $buildTempDir $outputRootFull
}

Write-Host "Embedded admin frontend: $frontendDistDir -> $linuxBinary"
Write-Host "Linux package directory: $linuxDir"
if (Test-Path -LiteralPath $linuxArchive) { Write-Host "Linux archive: $linuxArchive" }
if (!$SkipWindows) { Write-Host "Windows binary: $windowsBinary" }
