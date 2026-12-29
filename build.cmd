@echo off
cd /d "%~dp0"
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go test -buildvcs=false . || exit /b 1
go build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o ScrcpyLauncher_v1.1.0.exe .
