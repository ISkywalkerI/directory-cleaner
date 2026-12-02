param(
  [string]$Cache = "artifacts/tools/package/tools/nssm-2.24-101-g897c7ad.zip",
  [string]$NssmExe = "",
  [string]$OutDir = "dist/tools",
  [string]$LicenseDir = "dist/licenses"
)

$ErrorActionPreference = "Stop"

# NSSM 2.24-101-g897c7ad（public domain）。内层 zip 的固定哈希，来源 Chocolatey 包。
$ExpectedZipSha = "99F5045FFFBFFB745D67FE3A065A953C4A3D9C253B868892D9B685B0EE7D07B8"
$PackageUrl = "https://community.chocolatey.org/api/v2/package/nssm/2.24.101.20180116"

function Get-Sha256([string]$Path) {
  return (Get-FileHash -Algorithm SHA256 -LiteralPath $Path).Hash.ToUpperInvariant()
}

function Ensure-Dir([string]$Path) {
  if (-not (Test-Path -LiteralPath $Path)) {
    New-Item -ItemType Directory -Force -Path $Path | Out-Null
  }
}

if ($NssmExe) {
  if (-not (Test-Path -LiteralPath $NssmExe)) { throw "NSSM not found: $NssmExe" }
  Ensure-Dir $OutDir
  Copy-Item -LiteralPath $NssmExe -Destination (Join-Path $OutDir "nssm.exe") -Force
  Write-Host ("nssm (local) sha256={0} -> {1}" -f (Get-Sha256 $NssmExe), $OutDir)
  exit 0
}

if (-not (Test-Path -LiteralPath $Cache)) {
  Write-Host "downloading NSSM package from Chocolatey..." -ForegroundColor Cyan
  Ensure-Dir (Split-Path -Parent $Cache)
  $packageZip = Join-Path (Split-Path -Parent $Cache) "nssm-package.zip"
  $tempDownload = Join-Path $env:TEMP ("nssm-" + [guid]::NewGuid().ToString("N") + ".nupkg")
  Invoke-WebRequest -Uri $PackageUrl -OutFile $tempDownload -UseBasicParsing
  Move-Item -LiteralPath $tempDownload -Destination $packageZip -Force

  $stage = Join-Path $env:TEMP ("nssm-unpack-" + [guid]::NewGuid().ToString("N"))
  Expand-Archive -LiteralPath $packageZip -DestinationPath $stage -Force
  $inner = Get-ChildItem -LiteralPath (Join-Path $stage "tools") -Filter "nssm-*.zip" |
    Select-Object -First 1
  if (-not $inner) { throw "NSSM zip not found inside $packageZip" }
  Copy-Item -LiteralPath $inner.FullName -Destination $Cache -Force
  Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
}

$actual = Get-Sha256 $Cache
if ($actual -ne $ExpectedZipSha) {
  throw "NSSM archive checksum mismatch: expected $ExpectedZipSha, got $actual ($Cache)"
}

$extract = Join-Path $env:TEMP ("nssm-extract-" + [guid]::NewGuid().ToString("N"))
Expand-Archive -LiteralPath $Cache -DestinationPath $extract -Force
try {
  $binary = Get-ChildItem -LiteralPath $extract -Recurse -Filter "nssm.exe" |
    Where-Object { $_.FullName -match "win64" } |
    Select-Object -First 1
  if (-not $binary) { throw "win64/nssm.exe not found in $Cache" }

  Ensure-Dir $OutDir
  Ensure-Dir $LicenseDir
  Copy-Item -LiteralPath $binary.FullName -Destination (Join-Path $OutDir "nssm.exe") -Force

  $readme = Get-ChildItem -LiteralPath $extract -Recurse -Filter "README.txt" |
    Select-Object -First 1
  if ($readme) {
    Copy-Item -LiteralPath $readme.FullName -Destination (Join-Path $LicenseDir "NSSM-README.txt") -Force
  }

  Write-Host ("nssm sha256={0} -> {1}" -f (Get-Sha256 $binary.FullName), (Join-Path $OutDir "nssm.exe"))
} finally {
  Remove-Item -LiteralPath $extract -Recurse -Force -ErrorAction SilentlyContinue
}
