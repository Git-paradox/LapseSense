[CmdletBinding()]
param(
    [string]$OutputDirectory = (Join-Path $PSScriptRoot "..\backups"),
    [string]$Database = "lapsesense",
    [string]$User = "lapsesense"
)
$ErrorActionPreference = "Stop"
$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$resolved = [System.IO.Path]::GetFullPath($OutputDirectory)
New-Item -ItemType Directory -Force -Path $resolved | Out-Null
$file = Join-Path $resolved "lapsesense-$stamp.dump"
$temp = "/tmp/lapsesense-backup-$stamp.dump"
& docker compose exec -T postgres sh -c "pg_dump -U '$User' -d '$Database' -Fc -f '$temp'"
if ($LASTEXITCODE -ne 0) { throw "pg_dump failed; no backup was copied." }
try {
    & docker compose cp "postgres:$temp" $file
    if ($LASTEXITCODE -ne 0) { throw "Could not copy the database backup out of the container." }
    & docker compose exec -T postgres rm -f $temp
    if ($LASTEXITCODE -ne 0) { Write-Warning "Temporary backup remains inside the PostgreSQL container: $temp" }
    & docker compose exec -T postgres pg_restore --list $temp
    if ($LASTEXITCODE -ne 0) { throw "Backup verification failed inside PostgreSQL container." }
    Write-Host "Backup created: $file" -ForegroundColor Green
} catch {
    throw
}
