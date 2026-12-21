@echo off
setlocal
cd /d "%~dp0.."
set "GOPATH=%CD%\.cache\gopath"
set "GOMODCACHE=%CD%\.cache\gomod"
set "GOCACHE=%CD%\.cache\gobuild"
set "npm_config_cache=%CD%\.cache\npm"
set "GOFLAGS=%GOFLAGS% -buildvcs=false"
set "GOOS=windows"
for /f %%A in ('go env GOHOSTARCH') do set "GOARCH=%%A"
set "CGO_ENABLED=0"
set "ARTIFACTS=windows"
pushd frontend
call npm.cmd ci --no-audit --no-fund
if errorlevel 1 goto fail
call npm.cmd run lint
if errorlevel 1 goto fail
call npm.cmd run test
if errorlevel 1 goto fail
call npm.cmd run build
if errorlevel 1 goto fail
popd
go test ./...
if errorlevel 1 exit /b 1
go vet ./...
if errorlevel 1 exit /b 1
if not exist bin mkdir bin
if errorlevel 1 exit /b 1
go build -trimpath -o bin/ ./cmd/medodpi ./cmd/client-agent ./cmd/server-agent
if errorlevel 1 exit /b 1
if exist bin\medodpi-check.exe (
  copy /y bin\medodpi.exe bin\medodpi-check.exe >nul
  if errorlevel 1 exit /b 1
  set "ARTIFACTS=windows alias"
)
node scripts/write-checksums.mjs %ARTIFACTS%
if errorlevel 1 exit /b 1
echo Build passed. Run start.cmd.
exit /b 0
:fail
popd
exit /b 1
