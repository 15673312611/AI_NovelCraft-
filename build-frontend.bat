@echo off
setlocal EnableExtensions
chcp 65001 >nul

set "ROOT=%~dp0"
set "FRONTEND=%ROOT%frontend"

if not exist "%FRONTEND%\package.json" (
  echo [ERROR] Missing frontend package.json: %FRONTEND%\package.json
  pause
  exit /b 1
)

where npm >nul 2>nul
if errorlevel 1 (
  echo [ERROR] npm is not available. Please install Node.js first.
  pause
  exit /b 1
)

pushd "%FRONTEND%"

if exist node_modules\.bin\tsc.cmd (
  echo [INFO] Frontend dependencies already installed.
) else (
  echo [INFO] Installing frontend dependencies with npm install...
  call npm install
  if errorlevel 1 goto :fail
)

echo [INFO] Running frontend typecheck...
call npm run typecheck
if errorlevel 1 goto :fail

echo [INFO] Building frontend...
call npm run build
if errorlevel 1 goto :fail

popd
echo.
echo [OK] Frontend build completed. Output: %FRONTEND%\dist
endlocal
exit /b 0

:fail
set "EXIT_CODE=%ERRORLEVEL%"
popd
echo.
echo [ERROR] Frontend build failed with code %EXIT_CODE%.
pause
endlocal
exit /b %EXIT_CODE%
