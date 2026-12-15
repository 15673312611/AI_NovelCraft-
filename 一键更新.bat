@echo off
setlocal
set "shell=powershell.exe"
where pwsh.exe >nul 2>nul && set "shell=pwsh.exe"
%shell% -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\deploy.ps1"
set "rc=%ERRORLEVEL%"
pause
exit /b %rc%
