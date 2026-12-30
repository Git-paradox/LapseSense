[CmdletBinding(SupportsShouldProcess = $true, ConfirmImpact = "High")]
param(
    [Parameter(Mandatory = $true)][ValidateScript({ Test-Path $_ -PathType Leaf })][string]$BackupFile,
    [string]$Database = "lapsesense",
    [string]$User = "lapsesense"
)
$ErrorActionPreference = "Stop"
$backup = (Resolve-Path $BackupFile).Path
$containerFile = "/tmp/lapsesense-restore-$([guid]::NewGuid().ToString('N')).dump"
if (-not $PSCmdlet.ShouldProcess("PostgreSQL database '$Database'", "Replace database contents from '$backup'")) { return }
& docker compose cp $backup "postgres:$containerFile"
if ($LASTEXITCODE -ne 0) { throw "Could not copy backup into the PostgreSQL container." }
try {
    & docker compose exec -T postgres pg_restore --list $containerFile
    if ($LASTEXITCODE -ne 0) { throw "The supplied file is not a readable pg_dump archive; database was not changed." }
    Write-Warning "Restore replaces objects in '$Database'. Ensure the application is stopped and the target is correct."
    & docker compose exec -T postgres pg_restore --clean --if-exists --no-owner --no-privileges -U $User -d $Database $containerFile
    if ($LASTEXITCODE -ne 0) { throw "pg_restore failed. Inspect PostgreSQL output before restarting services." }
    Write-Host "Restore completed for database '$Database'." -ForegroundColor Green
} finally {
    & docker compose exec -T postgres rm -f $containerFile
}
