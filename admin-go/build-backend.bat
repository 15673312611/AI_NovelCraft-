@echo off
setlocal
title Build Admin Backend With Embedded Frontend

set "ROOT=%~dp0"
set "BACKEND=%ROOT%backend"
set "FRONTEND=%ROOT%frontend"
set "RELEASE=%ROOT%release"
set "EMBED_DIST=%BACKEND%\webui\dist"
set "BACKEND_GOCACHE=%BACKEND%\gocache"
set "WINDOWS_BIN=%BACKEND%\novel-admin.exe"
set "RELEASE_WINDOWS_BIN=%RELEASE%\novel-admin.exe"
set "TARGET_OS=linux"
set "TARGET_ARCH=amd64"
set "PACKAGE_NAME=novel-admin-%TARGET_OS%-%TARGET_ARCH%"
set "PACKAGE_DIR=%RELEASE%\%PACKAGE_NAME%"
set "LINUX_BIN_NAME=novel-admin"
set "ARCHIVE_NAME=%PACKAGE_NAME%.tar.gz"

echo ========================================
echo   Build Admin Backend With Embedded Frontend
echo ========================================
echo.

where npm >nul 2>&1
if %errorlevel% neq 0 (
    echo [ERROR] npm not found in PATH. Please install Node.js first.
    pause
    exit /b 1
)

where go >nul 2>&1
if %errorlevel% neq 0 (
    echo [ERROR] Go not found in PATH. Please install Go first.
    pause
    exit /b 1
)

if not exist "%RELEASE%" mkdir "%RELEASE%" >nul 2>&1
if not exist "%BACKEND_GOCACHE%" mkdir "%BACKEND_GOCACHE%" >nul 2>&1

echo [1/6] Building frontend dist...
cd /d "%FRONTEND%"
powershell -NoProfile -ExecutionPolicy Bypass -Command "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; npm run build"
if %errorlevel% neq 0 (
    echo [ERROR] Frontend build failed.
    pause
    exit /b 1
)

echo [2/6] Syncing frontend dist into backend embed directory...
if exist "%EMBED_DIST%" rmdir /s /q "%EMBED_DIST%"
xcopy "%FRONTEND%\dist" "%EMBED_DIST%\" /E /I /Y >nul
if %errorlevel% neq 0 (
    echo [ERROR] Failed to copy frontend dist.
    pause
    exit /b 1
)

echo [3/6] Building Windows executable with embedded frontend...
cd /d "%BACKEND%"
set "GOCACHE=%BACKEND_GOCACHE%"
set "GOTELEMETRY=off"
set "CGO_ENABLED=0"
set "GOOS=windows"
set "GOARCH=amd64"
go build -o "%WINDOWS_BIN%" .
if %errorlevel% neq 0 (
    echo [ERROR] Windows backend build failed.
    pause
    exit /b 1
)
copy /Y "%WINDOWS_BIN%" "%RELEASE_WINDOWS_BIN%" >nul
if %errorlevel% neq 0 (
    echo [ERROR] Failed to copy Windows executable to release folder.
    pause
    exit /b 1
)

echo [4/6] Preparing Linux release directory...
if exist "%PACKAGE_DIR%" rmdir /s /q "%PACKAGE_DIR%"
mkdir "%PACKAGE_DIR%" >nul 2>&1

echo [5/6] Building Linux executable with embedded frontend...
set "GOOS=%TARGET_OS%"
set "GOARCH=%TARGET_ARCH%"
go build -o "%PACKAGE_DIR%\%LINUX_BIN_NAME%" .
if %errorlevel% neq 0 (
    echo [ERROR] Linux backend build failed.
    pause
    exit /b 1
)

echo [6/6] Copying runtime files...
if exist "%BACKEND%\.env" (
    copy /Y "%BACKEND%\.env" "%PACKAGE_DIR%\.env" >nul
) else if exist "%BACKEND%\.env.example" (
    copy /Y "%BACKEND%\.env.example" "%PACKAGE_DIR%\.env" >nul
)

if exist "%BACKEND%\start.sh.example" (
    copy /Y "%BACKEND%\start.sh.example" "%PACKAGE_DIR%\start.sh" >nul
)

if exist "%BACKEND%\nginx.embedded.conf.example" (
    copy /Y "%BACKEND%\nginx.embedded.conf.example" "%PACKAGE_DIR%\nginx.conf.example" >nul
)

if exist "%BACKEND%\DEPLOY-LINUX.md" (
    copy /Y "%BACKEND%\DEPLOY-LINUX.md" "%PACKAGE_DIR%\DEPLOY-LINUX.md" >nul
)

where tar >nul 2>&1
if %errorlevel% == 0 (
    if exist "%RELEASE%\%ARCHIVE_NAME%" del /f /q "%RELEASE%\%ARCHIVE_NAME%" >nul 2>&1
    cd /d "%RELEASE%"
    tar -czf "%ARCHIVE_NAME%" "%PACKAGE_NAME%"
)

echo.
echo Build completed:
echo   Embedded UI : %EMBED_DIST%
echo   Windows EXE : %WINDOWS_BIN%
echo   Release EXE : %RELEASE_WINDOWS_BIN%
echo   Linux Dir   : %PACKAGE_DIR%
echo   Linux Bin   : %PACKAGE_DIR%\%LINUX_BIN_NAME%
if exist "%PACKAGE_DIR%\nginx.conf.example" echo   Nginx       : %PACKAGE_DIR%\nginx.conf.example
if exist "%PACKAGE_DIR%\DEPLOY-LINUX.md" echo   Guide       : %PACKAGE_DIR%\DEPLOY-LINUX.md
if exist "%RELEASE%\%ARCHIVE_NAME%" echo   Archive     : %RELEASE%\%ARCHIVE_NAME%
echo.
echo Every build now rebuilds frontend and re-embeds it before backend compilation.
echo.
pause
