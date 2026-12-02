param([switch]$SkipGui)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root

function Invoke-Step([string]$Name, [scriptblock]$Action) {
  Write-Host "== $Name" -ForegroundColor Cyan
  & $Action
  if ($LASTEXITCODE -ne 0) { throw "$Name failed with exit code $LASTEXITCODE" }
}

try {
  Write-Host "== gofmt" -ForegroundColor Cyan
  # 只检查源码目录，避免仓库内的缓存目录（.modcache/.tmp-*）影响结果
  $gofmtTargets = @("cmd", "internal", "tools") + (Get-ChildItem -File -Filter *.go | ForEach-Object { $_.Name })
  $unformatted = & gofmt -l @gofmtTargets
  if ($unformatted) {
    Write-Host "files need gofmt:" -ForegroundColor Red
    $unformatted | ForEach-Object { Write-Host "  $_" }
    exit 1
  }

  Invoke-Step "go vet" { & go vet ./... }
  Invoke-Step "go test" { & go test ./... }

  if (-not $SkipGui) {
    Invoke-Step "desktop package tests" { & go test -tags "desktopgui desktop production" . }
  }

  $env:CGO_ENABLED = "0"
  Invoke-Step "headless build" { & go build -trimpath -o "$env:TEMP/dircleaner-test.exe" ./cmd/dircleaner }
  Remove-Item "$env:TEMP/dircleaner-test.exe" -ErrorAction SilentlyContinue

  $deps = & go list -deps ./cmd/dircleaner | Select-String "wailsapp"
  if ($deps) { throw "the headless binary must not depend on Wails" }

  if (-not $SkipGui) {
    Invoke-Step "desktop build" { & go build -tags "desktopgui desktop production" -trimpath -o "$env:TEMP/dircleaner-gui-test.exe" . }
    Remove-Item "$env:TEMP/dircleaner-gui-test.exe" -ErrorAction SilentlyContinue
  }

  Write-Host "all checks passed" -ForegroundColor Green
} finally {
  Pop-Location
}
