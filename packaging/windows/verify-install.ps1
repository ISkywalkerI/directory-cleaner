param(
  [Parameter(Mandatory = $true)][string]$Setup,
  [Parameter(Mandatory = $true)][string]$Version,
  [switch]$SkipGui,
  [string]$Log = ""
)

$ErrorActionPreference = "Stop"

$app = Join-Path $env:LOCALAPPDATA "Programs\Directory Cleaner"
$startMenu = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Directory Cleaner.lnk"
$config = Join-Path $app "directory-cleaner.yaml"
if (-not $Log) { $Log = Join-Path (Split-Path -Parent $Setup) "install-verify.log" }

function Assert([bool]$Condition, [string]$Message) {
  if (-not $Condition) { throw "ASSERT FAILED: $Message" }
}

function Invoke-Installer([string]$Path) {
  $process = Start-Process -FilePath $Path `
    -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-", "/LOG=$Log" `
    -PassThru -Wait
  Assert ($process.ExitCode -eq 0) "installer exit code $($process.ExitCode)"
}

if (Test-Path -LiteralPath $app) {
  throw "目标目录已存在，请先卸载旧版本：$app"
}
if (-not (Test-Path -LiteralPath $Setup)) {
  throw "安装包不存在：$Setup"
}

Write-Host "== 静默安装 $Setup"
Invoke-Installer $Setup

Write-Host "== 校验文件"
$expected = @(
  "dircleaner-gui.exe",
  "dircleaner-cli.exe",
  "directory-cleaner.yaml",
  "directory-cleaner.yaml.example",
  "deploy\install-nssm.ps1",
  "deploy\install-systemd.sh",
  "deploy\start.ps1",
  "tools\nssm.exe",
  "licenses\NSSM-README.txt",
  "LICENSE",
  "VERSION.json"
)
foreach ($relative in $expected) {
  Assert (Test-Path -LiteralPath (Join-Path $app $relative)) "缺少文件 $relative"
}
Assert (Test-Path -LiteralPath $startMenu) "缺少开始菜单快捷方式"
Assert (-not (Get-Service -Name "directory-cleaner" -ErrorAction SilentlyContinue)) "安装器不应自动注册服务"

Write-Host "== 校验命令行"
$versionOutput = & (Join-Path $app "dircleaner-cli.exe") -version
Assert ($versionOutput -match [regex]::Escape("dircleaner-cli $Version")) "版本输出不符：$versionOutput"

if (-not $SkipGui) {
  Write-Host "== 校验 GUI 启动"
  $gui = Start-Process -FilePath (Join-Path $app "dircleaner-gui.exe") -PassThru
  Start-Sleep -Seconds 8
  $gui.Refresh()
  Assert (-not $gui.HasExited) "GUI 提前退出，ExitCode=$($gui.ExitCode)"
  $null = $gui.CloseMainWindow()
  if (-not $gui.WaitForExit(15000)) { $gui.Kill() }
}

Write-Host "== 校验升级不覆盖配置"
Add-Content -LiteralPath $config -Value "# upgrade-sentinel"
Invoke-Installer $Setup
$configText = Get-Content -LiteralPath $config -Raw
Assert ($configText -match "upgrade-sentinel") "升级覆盖了用户配置"

Write-Host "== 静默卸载"
$uninstaller = Get-ChildItem -LiteralPath $app -Filter "unins*.exe" | Select-Object -First 1
Assert ($null -ne $uninstaller) "未找到卸载程序"
$process = Start-Process -FilePath $uninstaller.FullName `
  -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART" -PassThru -Wait
Assert ($process.ExitCode -eq 0) "卸载退出码 $($process.ExitCode)"
Assert (-not (Test-Path -LiteralPath (Join-Path $app "dircleaner-gui.exe"))) "卸载后仍残留 dircleaner-gui.exe"
Assert (-not (Test-Path -LiteralPath $startMenu)) "卸载后仍残留快捷方式"
Assert (Test-Path -LiteralPath $config) "uninsneveruninstall 未生效：配置被删除"
Assert ((Get-Content -LiteralPath $config -Raw) -match "upgrade-sentinel") "卸载改动了用户配置"

Write-Host "VERIFIED DirectoryCleaner $Version" -ForegroundColor Green
