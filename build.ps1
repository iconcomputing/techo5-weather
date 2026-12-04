# Builds techo5-weather for TECHO5 (linux/arm ARMv7 and linux/arm64, static), after running the tests.
# Uses the portable Go in ..\tools\go when there is no go on PATH.
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$tools = Join-Path $PSScriptRoot '..\tools'
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $env:GOROOT = Join-Path $tools 'go'
    $env:GOPATH = Join-Path $tools 'gopath'
    $env:GOCACHE = Join-Path $tools 'gocache'
    $env:PATH = (Join-Path $tools 'go\bin') + ';' + $env:PATH
}
$env:GOTELEMETRY = 'off'

go vet .
go test .
New-Item -ItemType Directory -Force dist | Out-Null
$env:CGO_ENABLED = '0'; $env:GOOS = 'linux'; $env:GOARCH = 'arm'; $env:GOARM = '7'
go build -trimpath -ldflags '-s -w' -o dist/techo5-weather-arm .
$env:GOARCH = 'arm64'; Remove-Item Env:GOARM
go build -trimpath -ldflags '-s -w' -o dist/techo5-weather-arm64 .
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
Copy-Item addon.json dist/addon.json
Get-ChildItem dist | ForEach-Object {
    '{0}  {1:N0} bytes  sha256 {2}' -f $_.Name, $_.Length, (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower()
}
