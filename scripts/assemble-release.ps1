#requires -Version 7.4
param([Parameter(Mandatory)][string]$InputDirectory)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Set-Location (Split-Path -Parent $PSScriptRoot)
$InputDirectory = (Resolve-Path -LiteralPath $InputDirectory).Path
$targets = @('windows-amd64', 'linux-amd64', 'linux-arm64')
$metadataByTarget = @{}
foreach ($target in $targets) {
    $source = Join-Path $InputDirectory $target
    $metadataPath = Join-Path $source 'directory-cleaner/VERSION.json'
    if (-not (Test-Path -LiteralPath $metadataPath)) { throw "Missing release input for $target" }
    $metadataByTarget[$target] = Get-Content -Raw -LiteralPath $metadataPath | ConvertFrom-Json
}
$versions = @($metadataByTarget.Values | ForEach-Object version | Sort-Object -Unique)
if ($versions.Count -ne 1) { throw 'Native release builds do not share one version.' }
$version = $versions[0]
if ($version -match '-dirty$' -or @($metadataByTarget.Values | Where-Object dirty).Count) { throw 'Dirty builds cannot be assembled as a release.' }
$destination = Join-Path (Get-Location) "artifacts/releases/$version"
if (Test-Path -LiteralPath $destination) { throw "Release already exists: $destination" }
$releaseRoot = Join-Path (Get-Location) 'artifacts/releases'
$stage = Join-Path $releaseRoot ('.incomplete-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $stage | Out-Null
foreach ($target in $targets) {
    $source = Join-Path $InputDirectory $target
    Copy-Item -LiteralPath $source -Destination $stage -Recurse
    $suffix = if ($target.StartsWith('windows-')) { '.zip' } else { '.tar.gz' }
    $archiveName = "directory-cleaner-$version-$target$suffix"
    $archive = Join-Path $source $archiveName
    if (-not (Test-Path -LiteralPath $archive)) { throw "Missing archive $archiveName" }
    $partSums = @(Get-Content -LiteralPath (Join-Path $source 'SHA256SUMS'))
    $hash = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($partSums.Count -ne 1 -or $partSums[0] -cne "$hash  $archiveName") { throw "Input checksum mismatch for $target" }
    Copy-Item -LiteralPath $archive -Destination $stage
}
$checksums = foreach ($archive in (Get-ChildItem -LiteralPath $stage -File | Where-Object Name -ne 'SHA256SUMS' | Sort-Object Name)) {
    '{0}  {1}' -f (Get-FileHash -LiteralPath $archive.FullName -Algorithm SHA256).Hash.ToLowerInvariant(), $archive.Name
}
[IO.File]::WriteAllText((Join-Path $stage 'SHA256SUMS'), (($checksums -join "`n") + "`n"), [Text.UTF8Encoding]::new($false))
& "$PSScriptRoot/test-release.ps1" -ReleaseDirectory $stage -StructureOnly
if ($LASTEXITCODE -ne 0) { throw 'Combined release package validation failed.' }
Move-Item -LiteralPath $stage -Destination $destination
Write-Host "Verified release packages: $destination"
Write-Output $destination
