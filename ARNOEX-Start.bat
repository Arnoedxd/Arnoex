@echo off
rem ============================================================
rem  ARNOEX 1.1.1 one-click launcher  (embedded SQLite, no PostgreSQL)
rem  ASCII only: cmd.exe parses .bat with the OEM codepage.
rem ============================================================
setlocal EnableDelayedExpansion
set "BASE=%~dp0"
set "BASE=%BASE:~0,-1%"
title ARNOEX 1.1.1 Launcher
cd /d "%BASE%"

echo ================================================
echo     ARNOEX 1.1.1  -  one-click start
echo ================================================

if not exist "%BASE%\arnoex.exe" goto noexe

rem ---------- 1) ARNOEX backend (SQLite store is opened in place) ----------
call :httpok
if "!H!"=="1" goto web_ok
echo [1/3] starting ARNOEX ...
start "ARNOEX" /min "%BASE%\arnoex.exe" -addr 127.0.0.1:8787 -proxy 127.0.0.1:8788 -open=false
set /a w=0
:webwait
set /a w+=1
call :httpok
if "!H!"=="1" goto web_ok
if !w! geq 120 goto web_fail
ping -n 2 127.0.0.1 >nul
goto webwait
:web_ok
echo       ARNOEX ready (data=%BASE%\data\arnoex.sqlite)

rem ---------- 2) optional Gemini Web bridge (local LLM proxy) ----------
set "BRIDGE=%BASE%\data\sessions\conv-7\gemini-web-bridge\start_bridge.bat"
if exist "%BRIDGE%" (
	echo [2/3] starting Gemini Web bridge ...
	call "%BRIDGE%"
) else (
	echo [2/3] Gemini Web bridge not present, skipped
)

rem ---------- 3) browser ----------
echo [3/3] opening http://127.0.0.1:8787
start "" http://127.0.0.1:8787/
echo.
echo   [+] opened http://127.0.0.1:8787
echo       admin account: ARNOEX  (password unchanged from the migrated install)
echo       stop         : ARNOEX-Stop.bat, or close the ARNOEX window
echo.
goto end

:web_fail
echo       [x] ARNOEX not ready in 120s - see the ARNOEX window / _run.out.log
goto end

:noexe
echo [x] not found: "%BASE%\arnoex.exe"

:end
echo window closes in 8 seconds ...
ping -n 9 127.0.0.1 >nul
exit /b 0

rem ---------- subroutine: ARNOEX http alive ? sets H=1/0 ----------
:httpok
set "H=0"
curl -s -o nul -m 3 --noproxy "*" http://127.0.0.1:8787/api/health >nul 2>&1
if not errorlevel 1 set "H=1"
goto :eof
