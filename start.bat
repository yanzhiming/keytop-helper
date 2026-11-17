@echo off
setlocal
set "APP=%~dp0parking-ledger.exe"
if exist "%APP%" goto found
set "TARGET=amd64"
if /I "%PROCESSOR_ARCHITECTURE%"=="ARM64" set "TARGET=arm64"
set "APP=%~dp0dist\parking-ledger-windows-%TARGET%\parking-ledger.exe"
if exist "%APP%" goto found
echo [FAIL] Go executable not found. Extract the Windows package here, or run: go run ./cmd/build
pause
exit /b 1
:found
start "" "%APP%" --data-dir "%~dp0."
