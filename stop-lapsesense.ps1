[CmdletBinding()]
param()
$ErrorActionPreference = "Continue"
$Root = $PSScriptRoot
Set-Location $Root
$stateDir = Join-Path $Root ".lapsesense"
foreach ($name in @("simulator", "frontend")) {
    $pidFile = Join-Path $stateDir "$name.pid"
    if (-not (Test-Path $pidFile)) { continue }
    $processId = 0
    try { $processId = [int](Get-Content $pidFile -Raw) } catch { $processId = 0 }
    if ($processId -gt 0 -and (Get-Process -Id $processId -ErrorAction SilentlyContinue)) {
        Write-Host "Stopping launcher-managed $name (PID $processId)..."
        & taskkill.exe /PID $processId /T /F *> $null
    }
    Remove-Item $pidFile -Force -ErrorAction SilentlyContinue
}
Write-Host "Stopping Docker Compose services (persistent volumes are preserved)..."
& docker compose down
if ($LASTEXITCODE -ne 0) {
    Write-Warning "Docker Compose did not stop cleanly. Check Docker Desktop and run 'docker compose down' manually."
    exit 1
}
Write-Host "LapseSense stopped. Database, Grafana and Prometheus volumes were preserved." -ForegroundColor Green
