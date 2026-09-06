param(
  [string]$Root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path,
  [switch]$FrontendOnly,
  [switch]$BackendOnly
)

$ErrorActionPreference = 'Stop'

function Resolve-OptionalCommandPath {
  param(
    [Parameter(Mandatory = $true)]
    [string[]]$Names
  )

  foreach ($name in $Names) {
    $command = Get-Command $name -ErrorAction SilentlyContinue
    if ($command) {
      return $command.Source
    }
  }

  return $null
}

function Resolve-ToolCommandPath {
  param(
    [Parameter(Mandatory = $true)]
    [string[]]$CommandNames,

    [Parameter(Mandatory = $false)]
    [string[]]$FallbackGlobs = @()
  )

  $resolved = Resolve-OptionalCommandPath -Names $CommandNames
  if ($resolved) {
    return $resolved
  }

  foreach ($pattern in $FallbackGlobs) {
    $matches = Get-ChildItem -Path $pattern -ErrorAction SilentlyContinue
    if ($matches) {
      return $matches[0].FullName
    }
  }

  return $null
}

function Stop-Port {
  param(
    [Parameter(Mandatory = $true)]
    [int]$Port
  )

  $processIds = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue |
    Select-Object -ExpandProperty OwningProcess -Unique

  foreach ($processId in $processIds) {
    if ($processId -and $processId -ne $PID) {
      Write-Host ("[dev] stopping process on port {0}: {1}" -f $Port, $processId)
      Stop-Process -Id $processId -Force -ErrorAction SilentlyContinue
    }
  }
}

function Stop-ProjectProcesses {
  param(
    [Parameter(Mandatory = $true)]
    [string]$RootPath
  )

  # Only match the main application's two development directories. Matching the
  # repository root also catches admin-go's independent Vite process.
  $escapedBackendDir = [regex]::Escape((Join-Path $RootPath 'backend-go').TrimEnd('\'))
  $escapedFrontendDir = [regex]::Escape((Join-Path $RootPath 'frontend').TrimEnd('\'))
  $processes = Get-CimInstance Win32_Process |
    Where-Object {
      $_.ProcessId -ne $PID -and
      $_.CommandLine -and
      (
        ($_.CommandLine -match $escapedBackendDir -and
          $_.CommandLine -match 'go(\.exe)?\s+run\s+\.|backend-go') -or
        ($_.CommandLine -match $escapedFrontendDir -and
          $_.CommandLine -match 'vite[\\/]+bin[\\/]+vite|node_modules[\\/]+\.bin[\\/]+vite|npm(\.cmd)?\s+run\s+dev')
      )
    }

  foreach ($process in $processes) {
    Stop-Process -Id $process.ProcessId -Force -ErrorAction SilentlyContinue
  }
}

function Start-DevJob {
  param(
    [Parameter(Mandatory = $true)]
    [string]$Name,

    [Parameter(Mandatory = $true)]
    [string]$Command,

    [Parameter(Mandatory = $true)]
    [string[]]$Arguments,

    [Parameter(Mandatory = $true)]
    [string]$WorkingDirectory,

    [Parameter(Mandatory = $false)]
    [hashtable]$EnvironmentOverrides = @{}
  )

  return Start-Job -Name $Name -ScriptBlock {
    param($Label, $FilePath, $CommandArguments, $Cwd, $EnvironmentValues)

    Set-Location -LiteralPath $Cwd
    foreach ($entry in $EnvironmentValues.GetEnumerator()) {
      [System.Environment]::SetEnvironmentVariable($entry.Key, $entry.Value)
      Set-Item -Path ("Env:" + $entry.Key) -Value $entry.Value
    }

    & $FilePath @CommandArguments 2>&1 | ForEach-Object {
      '[' + $Label + '] ' + $_
    }

    exit $LASTEXITCODE
  } -ArgumentList @($Name, $Command, $Arguments, $WorkingDirectory, $EnvironmentOverrides)
}

$rootPath = (Resolve-Path -LiteralPath $Root).Path
$backendDir = Join-Path $rootPath 'backend-go'
$frontendDir = Join-Path $rootPath 'frontend'

if ($FrontendOnly -and $BackendOnly) {
  throw 'FrontendOnly and BackendOnly cannot be used together.'
}

$shouldStartBackend = -not $FrontendOnly
$shouldStartFrontend = -not $BackendOnly

$go = $null
$npm = $null

if ($shouldStartBackend) {
  $go = Resolve-ToolCommandPath `
    -CommandNames @('go.exe', 'go') `
    -FallbackGlobs @('C:\Program Files\Go\bin\go.exe', 'D:\tool\go\bin\go.exe')
}

if ($shouldStartFrontend) {
  $npm = Resolve-OptionalCommandPath -Names @('npm.cmd', 'npm')
}

$missingDependencies = New-Object System.Collections.Generic.List[string]

if ($shouldStartBackend) {
  if (-not (Test-Path -LiteralPath $backendDir)) {
    $missingDependencies.Add('Missing Go backend directory: backend-go')
  }
  if (-not $go) {
    $missingDependencies.Add('Go toolchain (go)')
  }
  if (-not (Test-Path -LiteralPath (Join-Path $backendDir 'go.mod'))) {
    $missingDependencies.Add('Missing backend-go\go.mod')
  }
}

if ($shouldStartFrontend -and -not $npm) {
  $missingDependencies.Add('Node.js / npm')
}

if ($missingDependencies.Count -gt 0) {
  Write-Host '============================================================' -ForegroundColor Yellow
  Write-Host 'Dev startup prerequisites are missing.' -ForegroundColor Yellow
  Write-Host '============================================================' -ForegroundColor Yellow
  foreach ($item in $missingDependencies) {
    Write-Host (' - ' + $item) -ForegroundColor Red
  }
  Write-Host ''
  Write-Host 'Suggestions:' -ForegroundColor Cyan
  if ($shouldStartBackend) {
    Write-Host '  1. Install Go and ensure `go version` works.'
    Write-Host '  2. Configure backend-go\.env if your MySQL credentials are not root/root.'
  }
  if ($shouldStartFrontend) {
    Write-Host '  3. Ensure Node.js and npm are installed.'
  }
  Write-Host ''
  Write-Host 'Frontend only:'
  Write-Host '  powershell -ExecutionPolicy Bypass -File scripts\start-dev.ps1 -FrontendOnly'
  throw 'Startup aborted because required dependencies are missing.'
}

Write-Host '============================================================'
Write-Host 'Novel Creation System - Dev Hot Reload'
if ($shouldStartBackend) {
  Write-Host 'Backend : http://localhost:8080/api'
}
if ($shouldStartFrontend) {
  Write-Host 'Frontend: http://localhost:3200'
}
Write-Host ''
Write-Host 'Press Ctrl+C in this window to stop all started services.'
Write-Host '============================================================'
Write-Host ''

$backendEnvironment = @{}
if ($shouldStartBackend) {
  $goDir = Split-Path -Parent $go
  $backendEnvironment['PATH'] = $goDir + ';' + $env:PATH
  $backendEnvironment['SERVER_PORT'] = '8080'
  $backendEnvironment['API_PREFIX'] = '/api'

  Write-Host ('[dev] Go        = ' + $go)
  Write-Host ('[dev] Backend   = ' + $backendDir)
  Write-Host '[dev] Backend port forced to 8080 for frontend proxy compatibility.'
  Write-Host ''
}

Stop-ProjectProcesses $rootPath
if ($shouldStartBackend) {
  Stop-Port 8080
}
if ($shouldStartFrontend) {
  Stop-Port 3200
}

$jobs = @()

try {
  if ($shouldStartBackend) {
    $jobs += Start-DevJob `
      -Name 'backend' `
      -Command $go `
      -Arguments @('run', '.\main.go') `
      -WorkingDirectory $backendDir `
      -EnvironmentOverrides $backendEnvironment
  }

  if ($shouldStartFrontend) {
    $jobs += Start-DevJob `
      -Name 'frontend' `
      -Command $npm `
      -Arguments @('run', 'dev', '--', '--host', '127.0.0.1', '--strictPort') `
      -WorkingDirectory $frontendDir
  }

  foreach ($job in $jobs) {
    Write-Host ('[dev] ' + $job.Name + ' job = ' + $job.Id)
  }
  Write-Host ''

  while ($true) {
    Receive-Job -Job $jobs

    $finished = $jobs | Where-Object { $_.State -in @('Completed', 'Failed', 'Stopped') }
    if ($finished.Count -gt 0) {
      foreach ($job in $finished) {
        Write-Host ('[dev] ' + $job.Name + ' job ended: ' + $job.State)
      }
      throw 'One of the dev services exited.'
    }

    Start-Sleep -Milliseconds 300
  }
}
finally {
  Write-Host ''
  Write-Host '[dev] stopping services...'

  if ($jobs.Count -gt 0) {
    Stop-Job -Job $jobs -ErrorAction SilentlyContinue
    Remove-Job -Job $jobs -Force -ErrorAction SilentlyContinue
  }

  Stop-ProjectProcesses $rootPath
  if ($shouldStartBackend) {
    Stop-Port 8080
  }
  if ($shouldStartFrontend) {
    Stop-Port 3200
  }
}
