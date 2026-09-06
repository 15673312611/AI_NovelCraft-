@echo off
title Admin Panel

set "ROOT=%~sdp0"
set "BACKEND=%ROOT%backend"
set "FRONTEND=%ROOT%frontend"
set "BACKEND_MODE=%~1"
if /I "%BACKEND_MODE%"=="" set "BACKEND_MODE=build"

echo ========================================
echo   Admin Panel - Starting...
echo ========================================
echo.
echo Backend mode: %BACKEND_MODE%
echo.

netstat -ano | findstr ":8081 " >nul 2>&1
if %errorlevel% == 0 (
    echo [WARN] Port 8081 in use, killing old process...
    for /f "tokens=5" %%a in ('netstat -ano ^| findstr ":8081 "') do (
        taskkill /PID %%a /F >nul 2>&1
    )
    timeout /t 1 /nobreak >nul
)

netstat -ano | findstr ":5180 " >nul 2>&1
if %errorlevel% == 0 (
    echo [WARN] Port 5180 in use, killing old frontend process...
    for /f "tokens=5" %%a in ('netstat -ano ^| findstr ":5180 "') do (
        taskkill /PID %%a /F >nul 2>&1
    )
    timeout /t 1 /nobreak >nul
)

echo [1/2] Starting Go backend on port 8081...
echo Config source: %BACKEND%\.env
where go >nul 2>&1
if %errorlevel% neq 0 (
    echo [ERROR] Go not found in PATH. Please install Go first.
    pause
    exit /b 1
)

cd /d "%BACKEND%"
if not exist "%BACKEND%\gocache" mkdir "%BACKEND%\gocache" >nul 2>&1

if /I "%BACKEND_MODE%"=="run" (
    echo Starting backend with go run...
    start "" /b cmd /d /c "cd /d ""%BACKEND%"" && set ""GOCACHE=%BACKEND%\gocache"" && go run ."
) else (
    echo Building backend executable...
    set "GOCACHE=%BACKEND%\gocache"
    go build -o novel-admin.exe .
    if %errorlevel% neq 0 (
        echo [ERROR] Backend build failed.
        pause
        exit /b 1
    )
    start "" /b cmd /d /c "cd /d ""%BACKEND%"" && novel-admin.exe"
)

echo Waiting for backend...
timeout /t 2 /nobreak >nul

echo [2/2] Starting frontend on port 5180...
if not exist "%FRONTEND%\package.json" (
    echo [ERROR] frontend\package.json not found.
    pause
    exit /b 1
)

echo.
echo ========================================
echo   Backend : http://localhost:8081
echo   Frontend: http://localhost:5180
echo   Login   : admin / admin123
echo   Usage   : start.bat [build^|run]
echo ========================================
echo.

if exist "%FRONTEND%\node_modules\.vite" (
    echo Clearing Vite cache...
    rmdir /s /q "%FRONTEND%\node_modules\.vite" >nul 2>&1
)

if not exist "%FRONTEND%\node_modules" (
    echo First run - installing npm dependencies...
    cd /d "%FRONTEND%"
    call npm install
    if errorlevel 1 (
        echo [ERROR] Frontend dependency installation failed.
        pause
        exit /b 1
    )
    call npm run dev -- --force
) else (
    cd /d "%FRONTEND%"
    call npm run dev -- --force
)

echo.
echo [WARN] Frontend has stopped. The admin window will now close.
