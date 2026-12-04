@echo off
setlocal
title Build Admin Backend With Embedded Frontend

set "SCRIPT=%~dp0..\scripts\package-admin-go.ps1"
if not exist "%SCRIPT%" (
    echo [ERROR] Missing packaging script: %SCRIPT%
    exit /b 1
)

powershell -NoProfile -ExecutionPolicy Bypass -File "%SCRIPT%" %*
set "EXIT_CODE=%ERRORLEVEL%"
if not "%EXIT_CODE%"=="0" echo [ERROR] Admin package build failed with code %EXIT_CODE%.
endlocal & exit /b %EXIT_CODE%
