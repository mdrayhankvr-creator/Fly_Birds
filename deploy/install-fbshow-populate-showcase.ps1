# Owner-only installer. Run after the reviewed commit is deployed. It copies
# the versioned wrapper beside fbshow/common.ps1 and changes nothing else:
# fbshow.env, secrets, volumes and common.ps1 are left alone.
param([string]$Target = 'C:\Users\Laptop Click\Fly_Birds_QA_env\fbshow')
$ErrorActionPreference = 'Stop'
$common = Join-Path $Target 'common.ps1'
if (-not (Test-Path -LiteralPath $common)) { throw "Missing $common" }
$body = [System.IO.File]::ReadAllText($common)
if (-not $body.Contains('quick-login-off.override.yaml')) {
  throw 'Install the clean-slate wrapper first: quick-login must be disabled in common.ps1'
}
$from = Join-Path $PSScriptRoot 'fbshow-populate-showcase.ps1'
$to = Join-Path $Target 'populate-showcase.ps1'
if (Test-Path -LiteralPath $to) {
  Copy-Item -LiteralPath $to -Destination "$to.$(Get-Date -Format 'yyyyMMdd-HHmmss').bak"
}
Copy-Item -LiteralPath $from -Destination $to -Force
$ignore = Join-Path $Target '.gitignore'
if (-not (Test-Path -LiteralPath $ignore)) {
  Set-Content -LiteralPath $ignore -Encoding ascii -Value @('credentials/')
} elseif (-not ((Get-Content -LiteralPath $ignore) -contains 'credentials/')) {
  Add-Content -LiteralPath $ignore -Encoding ascii -Value 'credentials/'
}
Write-Host 'Installed populate-showcase.ps1. Run it with no arguments first: that is a read-only plan.'
