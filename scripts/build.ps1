param(
  [string]$Version = "dev",
  [switch]$SkipGui,
  [switch]$SkipNssm,
  [string]$NssmExe = ""
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root

try {
  $commit = "unknown"
  if (Test-Path .git) {
    $resolved = (& git rev-parse --short HEAD 2>$null)
    if ($LASTEXITCODE -eq 0 -and $resolved) { $commit = $resolved.Trim() }
  }
  $built = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
  $ldflags = "-s -w " +
    "-X dircleaner/internal/buildinfo.Version=$Version " +
    "-X dircleaner/internal/buildinfo.Commit=$commit " +
    "-X dircleaner/internal/buildinfo.BuildTime=$built"

  New-Item -ItemType Directory -Force -Path dist | Out-Null
  # 清理上一轮由本脚本管理的产物，避免旧文件混入安装包
  Remove-Item dist/dircleaner.exe, dist/logs -Recurse -Force -ErrorAction SilentlyContinue
  foreach ($dir in "deploy", "tools", "licenses") {
    Remove-Item (Join-Path "dist" $dir) -Recurse -Force -ErrorAction SilentlyContinue
  }

  $env:CGO_ENABLED = "0"
  Write-Host "building headless CLI..." -ForegroundColor Cyan
  & go build -trimpath -ldflags $ldflags -o dist/dircleaner-cli.exe ./cmd/dircleaner
  if ($LASTEXITCODE -ne 0) { throw "headless build failed" }

  if (-not $SkipGui) {
    Write-Host "building desktop GUI (Wails v2)..." -ForegroundColor Cyan
    # -H windowsgui：双击不弹控制台窗口；脚本场景请使用 dircleaner-cli.exe
    $guiLdflags = "$ldflags -H windowsgui"
    & go build -tags "desktopgui desktop production" -trimpath -ldflags $guiLdflags -o dist/dircleaner-gui.exe .
    if ($LASTEXITCODE -ne 0) { throw "desktop build failed" }
  }

  Write-Host "assembling runtime files..." -ForegroundColor Cyan
  New-Item -ItemType Directory -Force -Path dist/deploy, dist/licenses | Out-Null
  Copy-Item deploy/install-nssm.ps1, deploy/start.ps1, deploy/README.md -Destination dist/deploy -Force
  Copy-Item deploy/directory-cleaner.service, deploy/install-systemd.sh -Destination dist/deploy -Force
  Copy-Item LICENSE -Destination dist/LICENSE -Force
  Copy-Item LICENSE -Destination dist/licenses/DirectoryCleaner-LICENSE.txt -Force

  $goRoot = (& go env GOROOT).Trim()
  if ($goRoot -and (Test-Path (Join-Path $goRoot "LICENSE"))) {
    Copy-Item (Join-Path $goRoot "LICENSE") dist/licenses/Go-LICENSE.txt -Force
  }
  $moduleCache = (& go env GOMODCACHE).Trim()
  $thirdParty = @{
    "gopkg.in/yaml.v3@v3.0.1/LICENSE"          = "yaml-LICENSE.txt"
    "github.com/wailsapp/wails/v2@v2.16.0/LICENSE" = "Wails-LICENSE.txt"
  }
  foreach ($relative in $thirdParty.Keys) {
    $source = Join-Path $moduleCache $relative
    if (Test-Path $source) { Copy-Item $source (Join-Path "dist/licenses" $thirdParty[$relative]) -Force }
  }

  if (-not $SkipNssm) {
    & "$root/scripts/fetch-nssm.ps1" -OutDir "dist/tools" -LicenseDir "dist/licenses" -NssmExe $NssmExe
    if ($LASTEXITCODE -ne 0) { throw "NSSM fetch failed" }
  }

  if (-not (Test-Path dist/directory-cleaner.yaml) -and (Test-Path packaging/common/directory-cleaner.yaml)) {
    Copy-Item packaging/common/directory-cleaner.yaml dist/directory-cleaner.yaml
  }
  if (-not (Test-Path dist/directory-cleaner.yaml) -and (Test-Path directory-cleaner.yaml.example)) {
    Copy-Item directory-cleaner.yaml.example dist/directory-cleaner.yaml
  }
  if (Test-Path directory-cleaner.yaml.example) {
    Copy-Item directory-cleaner.yaml.example dist/ -Force
  }

  $versionInfo = [ordered]@{
    version    = $Version
    commit     = $commit
    build_time = $built
    go_version = (& go env GOVERSION).Trim()
    goos       = "windows"
    goarch     = "amd64"
    gui        = if ($SkipGui) { $null } else { "wails-v2" }
  }
  $versionInfo | ConvertTo-Json | Set-Content -Encoding utf8 dist/VERSION.json

  Get-ChildItem dist -Recurse -File | Select-Object FullName, Length | Format-Table -AutoSize
} finally {
  Pop-Location
}
