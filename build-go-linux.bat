@echo off
setlocal

where pwsh >nul 2>nul
if not errorlevel 1 goto :use_pwsh

powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\package-backend-go-linux.ps1" -Arch amd64
set "EXIT_CODE=%ERRORLEVEL%"
goto :finish

:use_pwsh
pwsh -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\package-backend-go-linux.ps1" -Arch amd64
set "EXIT_CODE=%ERRORLEVEL%"

:finish
endlocal & exit /b %EXIT_CODE%
