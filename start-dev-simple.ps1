# 简单启动脚本 - 避免PowerShell Job的bug
# 直接启动进程，不使用后台Job

$ErrorActionPreference = 'Stop'

Write-Host "========================================"
Write-Host "启动 Novel Creation System 开发环境"
Write-Host "========================================"
Write-Host ""

# 检查Go
$go = Get-Command go -ErrorAction SilentlyContinue
if (-not $go) {
    Write-Error "未找到Go，请先安装Go语言"
    exit 1
}

# 检查npm
$npm = Get-Command npm -ErrorAction SilentlyContinue
if (-not $npm) {
    Write-Error "未找到npm，请先安装Node.js"
    exit 1
}

$root = $PSScriptRoot
if (-not $root) {
    $root = Get-Location
}

# 启动Go后端
Write-Host "[启动] Go后端服务..."
$backendDir = Join-Path $root "backend-go"
$backendProcess = Start-Process -FilePath "go" -ArgumentList "run", "." `
    -WorkingDirectory $backendDir `
    -PassThru `
    -NoNewWindow

Start-Sleep -Seconds 3

# 启动前端
Write-Host "[启动] 前端开发服务器..."
$frontendDir = Join-Path $root "frontend"
$frontendProcess = Start-Process -FilePath "npm" -ArgumentList "run", "dev" `
    -WorkingDirectory $frontendDir `
    -PassThru `
    -NoNewWindow

Write-Host ""
Write-Host "========================================"
Write-Host "服务已启动！"
Write-Host ""
Write-Host "后端: http://localhost:8080/api"
Write-Host "前端: http://localhost:3200"
Write-Host ""
Write-Host "按Ctrl+C停止服务"
Write-Host "========================================"

# 监控进程
try {
    while ($true) {
        if ($backendProcess.HasExited) {
            Write-Error "Go后端已退出 (退出码: $($backendProcess.ExitCode))"
            break
        }
        if ($frontendProcess.HasExited) {
            Write-Error "前端已退出 (退出码: $($frontendProcess.ExitCode))"
            break
        }
        Start-Sleep -Seconds 1
    }
}
finally {
    Write-Host ""
    Write-Host "停止服务..."

    if (-not $backendProcess.HasExited) {
        Stop-Process -Id $backendProcess.Id -Force -ErrorAction SilentlyContinue
    }
    if (-not $frontendProcess.HasExited) {
        Stop-Process -Id $frontendProcess.Id -Force -ErrorAction SilentlyContinue
    }
}
