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
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$scripts = @{
  'fbshow-populate-showcase.ps1'    = 'populate-showcase.ps1'
  'fbshow-read-showcase-logins.ps1' = 'read-showcase-logins.ps1'
}
foreach ($pair in $scripts.GetEnumerator()) {
  $from = Join-Path $PSScriptRoot $pair.Key
  if (-not (Test-Path -LiteralPath $from)) { throw "Missing $from" }
  $to = Join-Path $Target $pair.Value
  if (Test-Path -LiteralPath $to) {
    Copy-Item -LiteralPath $to -Destination "$to.$stamp.bak"
  }
  Copy-Item -LiteralPath $from -Destination $to -Force
}
$ignore = Join-Path $Target '.gitignore'
if (-not (Test-Path -LiteralPath $ignore)) {
  Set-Content -LiteralPath $ignore -Encoding ascii -Value @('credentials/')
} elseif (-not ((Get-Content -LiteralPath $ignore) -contains 'credentials/')) {
  Add-Content -LiteralPath $ignore -Encoding ascii -Value 'credentials/'
}
Write-Host 'Installed populate-showcase.ps1 and read-showcase-logins.ps1. Run it with no arguments first: that is a read-only plan.'
