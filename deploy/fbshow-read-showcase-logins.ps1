# Installed beside fbshow/common.ps1 as read-showcase-logins.ps1. It prints the
# one-time passwords of a showcase run back on screen, from the encrypted file
# populate-showcase.ps1 copied out of the container.
#
# The file never stays in the container: this copies it in, reads it, and
# removes it again. Nothing is written to disk and nothing is logged.
#
#   .\read-showcase-logins.ps1                        # the newest file
#   .\read-showcase-logins.ps1 -File credentials\showcase-logins-....enc
param([string]$File)
. (Join-Path $PSScriptRoot 'common.ps1')

if (-not $File) {
  $newest = Get-ChildItem -LiteralPath (Join-Path $Here 'credentials') -Filter 'showcase-logins-*.enc' -ErrorAction SilentlyContinue |
    Sort-Object LastWriteTime -Descending | Select-Object -First 1
  if (-not $newest) { throw 'No credentials file found; pass -File' }
  $File = $newest.FullName
}
if (-not (Test-Path -LiteralPath $File)) { throw "Missing $File" }
$File = (Resolve-Path -LiteralPath $File).Path
$dc = Compose
$backend = (docker @dc ps -q backend).Trim()
Check 'find backend container'
if (-not $backend) { throw 'backend container is not running' }

$inside = "/tmp/showcase-logins-read-$(Get-Date -Format 'yyyyMMddHHmmss').enc"
docker cp $File "${backend}:$inside"
Check 'copy the credentials file into the container'
try {
  Step 'The slips (you will be asked for the passphrase you chose)'
  docker @dc exec backend /app/populate-showcase -read $inside
  Check 'read the credentials file'
} finally {
  docker @dc exec -T backend rm -f $inside | Out-Null
}
Write-Host 'Each holder must choose their own password at the first sign-in.' -ForegroundColor Yellow
