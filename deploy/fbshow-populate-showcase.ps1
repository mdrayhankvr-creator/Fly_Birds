# Installed beside fbshow/common.ps1 after review. Default is a read-only plan:
# it reports what the school already has and what a real run would add, and
# writes nothing.
#
# Real run: -Execute. It takes the ordinary fbshow backup first, shows the
# plan, asks you to type YES, and then populates the school. The one-time
# passwords of every login it creates are written to one encrypted file,
# which is copied out of the container and removed from inside it. They are
# never printed and never logged.
#
# Re-running adds nothing that is already there.
param(
  [switch]$Execute,
  [int]$StudentsPerSection = 28
)
. (Join-Path $PSScriptRoot 'common.ps1')

if ($Project -ne 'fbshow' -or $Override -ne (Join-Path $Here 'quick-login-off.override.yaml')) {
  throw 'Install the versioned fbshow scripts first; demo quick-login must stay off.'
}
if (-not (HasData)) { throw 'fbshow has no database volume' }
if ($StudentsPerSection -lt 25 -or $StudentsPerSection -gt 30) {
  throw 'StudentsPerSection must be 25 to 30'
}
$dc = Compose

Step 'Read-only plan: what the school has, and what a run would add'
Write-Host 'A whole school year goes through the ordinary services one row at a time: this takes several minutes and prints nothing until it is done.'
docker @dc exec -T backend /app/populate-showcase -students-per-section $StudentsPerSection
Check 'showcase plan'
if (-not $Execute) {
  Write-Host 'Nothing was written. Re-run with -Execute to populate the school.' -ForegroundColor Yellow
  return
}

Step 'Create rollback backup using the existing fbshow backup convention'
$rollback = Backup 'pre-populate-showcase'
foreach ($name in @('db.dump', 'uploads.tgz', 'commit')) {
  if (-not (Test-Path (Join-Path $rollback $name))) { throw "Rollback backup is missing $name" }
}
docker run --rm -v "${rollback}:/in:ro" postgres:17-alpine pg_restore -f /dev/null /in/db.dump
Check 'verify PostgreSQL dump payload'
docker run --rm -v "${rollback}:/in:ro" alpine:3 tar tzf /in/uploads.tgz > $null
Check 'verify uploads archive'
$receipt = @(
  "db.dump $((Get-FileHash -Algorithm SHA256 (Join-Path $rollback 'db.dump')).Hash.ToLowerInvariant())",
  "uploads.tgz $((Get-FileHash -Algorithm SHA256 (Join-Path $rollback 'uploads.tgz')).Hash.ToLowerInvariant())"
)
Set-Content -LiteralPath (Join-Path $rollback 'sha256.txt') -Encoding ascii -Value $receipt
Write-Host "Verified rollback backup: $(Split-Path $rollback -Leaf)" -ForegroundColor Green

Step 'Confirm'
Write-Host 'The counts above are what will be added to fbshow. Nothing already there is changed or removed.'
$answer = Read-Host 'Type YES to populate the showcase school'
if ($answer -ne 'YES') { throw 'Not confirmed; nothing was written.' }

$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$name = "showcase-logins-$stamp.enc"
$inside = "/app/backups/$name"
$outside = Join-Path $Here "credentials\$name"
New-Item -ItemType Directory -Force -Path (Split-Path $outside) | Out-Null
if (Test-Path -LiteralPath $outside) { throw "$outside already exists" }

Step 'Populate the school (you will be asked for a passphrase for the credentials file)'
Write-Host 'Choose a passphrase you can keep: the one-time passwords cannot be read back without it.'
docker @dc exec backend /app/populate-showcase -confirm -credentials $inside -students-per-section $StudentsPerSection
Check 'populate showcase'

Step 'Copy the credentials file out of the container and remove it from inside'
$backend = (docker @dc ps -q backend).Trim()
Check 'find backend container'
if (-not $backend) { throw 'backend container is not running' }
docker cp "${backend}:$inside" $outside
Check 'copy the credentials file'
if (-not (Test-Path -LiteralPath $outside)) { throw 'The credentials file was not copied out' }
docker @dc exec -T backend rm -f $inside
Check 'remove the credentials file from the container'

Wait-Ready
Write-Host "Showcase populated. Logins: $outside" -ForegroundColor Green
Write-Host 'Read the slips back with .ead-showcase-logins.ps1 (it copies the file in, prints them, and removes it again).' -ForegroundColor Green
Write-Host "Keep that file out of the repository and out of any backup you share." -ForegroundColor Yellow
