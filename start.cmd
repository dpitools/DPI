@echo off
setlocal
cd /d "%~dp0"
if not exist "bin\medodpi.exe" (
 echo The application binary is missing. Run scripts\build.cmd first.
 pause
 exit /b 1
)
"bin\medodpi.exe" --data="%~dp0data"
if errorlevel 1 pause
