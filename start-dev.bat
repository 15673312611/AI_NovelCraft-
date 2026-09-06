@echo off
setlocal EnableExtensions
chcp 65001 >nul

set "ROOT=%~dp0"
set "SCRIPT=%ROOT%scripts\start-dev.ps1"

if not exist "%SCRIPT%" (
  echo [ERROR] Missing script: %SCRIPT%
  pause
  exit /b 1
)

powershell -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%SCRIPT%"
set "EXIT_CODE=%ERRORLEVEL%"

if not "%EXIT_CODE%"=="0" (
  echo.
  echo [ERROR] Dev startup exited with code %EXIT_CODE%.
  echo Press any key to close this window.
  pause >nul
)

endlocal & exit /b %EXIT_CODE%
