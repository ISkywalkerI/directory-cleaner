$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
& (Join-Path $PSScriptRoot 'dircleaner-cli.exe') @args
exit $LASTEXITCODE
