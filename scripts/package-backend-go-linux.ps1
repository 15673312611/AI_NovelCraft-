param(
  [ValidateSet('amd64', 'arm64')]
  [string]$Arch = 'amd64',
  [string]$OutputRoot = '',
  [string]$PackageName = ''
)

$ErrorActionPreference = 'Stop'

$scriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$repoRoot = Resolve-Path (Join-Path $scriptRoot '..')
$backendDir = Join-Path $repoRoot 'backend-go'
$frontendDir = Join-Path $repoRoot 'frontend'
$frontendDistDir = Join-Path $frontendDir 'dist'
$embeddedFrontendDir = Join-Path $backendDir 'internal\web\frontend'

if ([string]::IsNullOrWhiteSpace($OutputRoot)) {
  $OutputRoot = Join-Path $repoRoot 'dist'
}
if ([string]::IsNullOrWhiteSpace($PackageName)) {
  $PackageName = "novel-backend-go-linux-$Arch"
}

$outputRootFull = [System.IO.Path]::GetFullPath($OutputRoot)
$packageDir = Join-Path $outputRootFull $PackageName
$binaryPath = Join-Path $packageDir 'novel-backend-go'
$archivePath = Join-Path $outputRootFull "$PackageName.tar.gz"

if (!(Test-Path (Join-Path $frontendDir 'package.json'))) {
  throw "frontend package.json was not found: $frontendDir"
}

if (!(Get-Command npm -ErrorAction SilentlyContinue)) {
  throw 'npm is required to build the frontend before packaging.'
}

Push-Location $frontendDir
try {
  $tscPath = Join-Path $frontendDir 'node_modules\.bin\tsc.cmd'
  $tscUnixPath = Join-Path $frontendDir 'node_modules\.bin\tsc'
  if (!(Test-Path $tscPath) -and !(Test-Path $tscUnixPath)) {
    Write-Host 'Installing frontend dependencies...'
    & npm install
    if ($LASTEXITCODE -ne 0) {
      throw "npm install failed with exit code $LASTEXITCODE"
    }
  }

  Write-Host 'Checking frontend types...'
  & npm run typecheck
  if ($LASTEXITCODE -ne 0) {
    throw "frontend typecheck failed with exit code $LASTEXITCODE"
  }

  Write-Host 'Building frontend...'
  & npm run build
  if ($LASTEXITCODE -ne 0) {
    throw "frontend build failed with exit code $LASTEXITCODE"
  }
} finally {
  Pop-Location
}

$frontendIndexPath = Join-Path $frontendDistDir 'index.html'
if (!(Test-Path $frontendIndexPath)) {
  throw "frontend build output was not found: $frontendIndexPath"
}

New-Item -ItemType Directory -Force -Path $outputRootFull | Out-Null
if (Test-Path $packageDir) {
  Remove-Item -LiteralPath $packageDir -Recurse -Force
}
New-Item -ItemType Directory -Force -Path $packageDir | Out-Null

if (Test-Path $embeddedFrontendDir) {
  Remove-Item -LiteralPath $embeddedFrontendDir -Recurse -Force
}
New-Item -ItemType Directory -Force -Path $embeddedFrontendDir | Out-Null
Copy-Item -Path (Join-Path $frontendDistDir '*') -Destination $embeddedFrontendDir -Recurse -Force

try {
  Push-Location $backendDir
  try {
    go test -tags embedded_frontend ./internal/web
    if ($LASTEXITCODE -ne 0) {
      throw "embedded frontend test failed with exit code $LASTEXITCODE"
    }

    $oldGoos = $env:GOOS
    $oldGoarch = $env:GOARCH
    $oldCgo = $env:CGO_ENABLED

    $env:GOOS = 'linux'
    $env:GOARCH = $Arch
    $env:CGO_ENABLED = '0'

    go build -tags embedded_frontend -trimpath -ldflags '-s -w' -o $binaryPath .
    if ($LASTEXITCODE -ne 0) {
      throw "go build failed with exit code $LASTEXITCODE"
    }
  } finally {
    $env:GOOS = $oldGoos
    $env:GOARCH = $oldGoarch
    $env:CGO_ENABLED = $oldCgo
    Pop-Location
  }
} finally {
  # The frontend is embedded in the binary; do not leave a second copy in the
  # source tree after packaging.
  if (Test-Path $embeddedFrontendDir) {
    Remove-Item -LiteralPath $embeddedFrontendDir -Recurse -Force
  }
}

Copy-Item -LiteralPath (Join-Path $backendDir '.env.example') -Destination (Join-Path $packageDir '.env') -Force

Set-Content -LiteralPath (Join-Path $packageDir 'run.sh') -Encoding UTF8 -Value @'
#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
chmod +x ./novel-backend-go 2>/dev/null || true
exec ./novel-backend-go
'@

Set-Content -LiteralPath (Join-Path $packageDir 'README-LINUX.txt') -Encoding UTF8 -Value @"
novel-backend-go Linux package

1. Edit .env in this directory and set database values:
   DB_HOST, DB_PORT, DB_NAME, DB_USERNAME, DB_PASSWORD

2. Keep JWT_SECRET stable across releases and restarts. On its first start the
   service fills a blank JWT_SECRET in this .env automatically; retain that
   file when replacing the executable, or configure JWT_SECRET in your service
   environment.

3. Start:
   chmod +x ./run.sh ./novel-backend-go
   ./run.sh

The React frontend is embedded in novel-backend-go. Open the service root in a
browser after startup; no separate frontend directory or web server is needed.

Defaults follow the Java backend unless overridden by environment variables:
   SERVER_PORT=8080
   API_PREFIX=/api

Health check:
   curl http://127.0.0.1:8080/api/health
"@

if (Test-Path $archivePath) {
  Remove-Item -LiteralPath $archivePath -Force
}

$tar = Get-Command tar -ErrorAction SilentlyContinue
if ($tar) {
  Push-Location $outputRootFull
  try {
    tar -czf $archivePath $PackageName
    if ($LASTEXITCODE -ne 0) {
      throw "tar failed with exit code $LASTEXITCODE"
    }
  } finally {
    Pop-Location
  }
  Write-Host "Package directory: $packageDir"
  Write-Host "Archive: $archivePath"
} else {
  Write-Host "Package directory: $packageDir"
  Write-Host 'tar was not found, skipped .tar.gz archive.'
}
