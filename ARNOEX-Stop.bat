@echo off
rem ============================================================
rem  ARNOEX 1.1.1 one-click stop  (ARNOEX only, embedded SQLite)
rem  ASCII only.
rem ============================================================
setlocal EnableDelayedExpansion
set "BASE=%~dp0"
set "BASE=%BASE:~0,-1%"
title ARNOEX 1.1.1 Stop
cd /d "%BASE%"

echo ================================================
echo     ARNOEX 1.1.1  -  stop
echo ================================================

taskkill /f /im arnoex.exe >nul 2>&1
if errorlevel 1 (echo [*] ARNOEX was not running) else (echo [+] ARNOEX stopped)

set "BRIDGE=%BASE%\data\sessions\conv-7\gemini-web-bridge\stop_bridge.bat"
if exist "%BRIDGE%" (
	call "%BRIDGE%" >nul 2>&1
	echo [+] Gemini Web bridge stopped (if it was running)
)

echo.
echo window closes in 3 seconds ...
ping -n 4 127.0.0.1 >nul
exit /b 0
