[CmdletBinding()]
param(
    [ValidateRange(1, 100)][int]$MachineCount = 5,
    [ValidateSet("normal", "bearing_wear", "overheating")][string]$Fault = "bearing_wear",
    [ValidateRange(0.1, 60)][double]$Interval = 1,
    [switch]$NoBrowser
)
$ErrorActionPreference = "Stop"
$Root = $PSScriptRoot
Set-Location $Root

function Write-Step([string]$Message) {
    Write-Host ""
    Write-Host "==> $Message" -ForegroundColor Cyan
}
function New-Secret([int]$Bytes = 32) {
    $value = & python -c "import secrets; print(secrets.token_urlsafe($Bytes))"
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace(($value -join ""))) { throw "Python could not generate a local credential." }
    return ($value -join "").Trim()
}
function Set-EnvValue([string]$Name, [string]$Value) {
    $lines = [System.Collections.Generic.List[string]]::new()
    if (Test-Path ".env") { foreach ($line in Get-Content ".env") { $lines.Add($line) } }
    $pattern = "^" + [regex]::Escape($Name) + "="
    $index = -1
    for ($i = 0; $i -lt $lines.Count; $i++) { if ($lines[$i] -match $pattern) { $index = $i; break } }
    $entry = "$Name=$Value"
    if ($index -ge 0) { $lines[$index] = $entry } else { $lines.Add($entry) }
    Set-Content -Path ".env" -Value $lines -Encoding ascii
}
function Get-EnvValue([string]$Name) {
    if (-not (Test-Path ".env")) { return $null }
    $match = Get-Content ".env" | Where-Object { $_ -match ("^" + [regex]::Escape($Name) + "=") } | Select-Object -Last 1
    if ($null -eq $match) { return $null }
    return ($match -split "=", 2)[1]
}
function Wait-ForHttp([string]$Url, [string]$Label, [int]$TimeoutSeconds = 120) {
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        try {
            $response = Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 3
            if ($response.StatusCode -ge 200 -and $response.StatusCode -lt 500) {
                Write-Host "$Label is responding." -ForegroundColor Green
                return
            }
        } catch { Start-Sleep -Seconds 3 }
    }
    throw "$Label did not become ready at $Url within $TimeoutSeconds seconds. Check Docker logs with: docker compose logs --tail=100"
}
try {
    Write-Step "Checking local prerequisites"
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { throw "Docker CLI not found. Install/start Docker Desktop, then rerun this script." }
    if (-not (Get-Command python -ErrorAction SilentlyContinue)) { throw "Python 3.10+ was not found on PATH." }
    if (-not (Get-Command node -ErrorAction SilentlyContinue) -or -not (Get-Command npm -ErrorAction SilentlyContinue)) { throw "Node.js 20+ and npm are required for the dashboard. Install Node.js, then rerun." }
    & docker info *> $null
    if ($LASTEXITCODE -ne 0) { throw "Docker Desktop is not running. Start Docker Desktop and rerun." }

    Write-Step "Preparing the local Python environment"
    $Python = Join-Path $Root ".venv\Scripts\python.exe"
    if (-not (Test-Path $Python)) {
        & python -m venv .venv
        if ($LASTEXITCODE -ne 0) { throw "Could not create .venv." }
    }
    & $Python -m pip install -e "./simulator[mqtt]"
    if ($LASTEXITCODE -ne 0) { throw "Simulator dependency installation failed." }

    Write-Step "Preparing local credentials"
    if (-not (Test-Path ".env")) {
        Set-Content ".env" @("POSTGRES_DB=lapsesense","POSTGRES_USER=lapsesense","POSTGRES_PASSWORD=lapsesense_dev_only","POSTGRES_PORT=5432","API_RATE_LIMIT_PER_MINUTE=120","API_RATE_LIMIT_BURST=30","GRAFANA_ADMIN_USER=admin") -Encoding ascii
    }
    foreach ($name in @("OPERATOR_API_KEY", "ANALYTICS_API_KEY", "GRAFANA_ADMIN_PASSWORD")) {
        $current = Get-EnvValue $name
        if ([string]::IsNullOrWhiteSpace($current) -or $current -match "^replace_with_") {
            $bytes = if ($name -eq "GRAFANA_ADMIN_PASSWORD") { 24 } else { 32 }
            Set-EnvValue $name (New-Secret $bytes)
        }
    }
    $env:OPERATOR_API_KEY = Get-EnvValue "OPERATOR_API_KEY"
    $env:ANALYTICS_API_KEY = Get-EnvValue "ANALYTICS_API_KEY"
    $env:GRAFANA_ADMIN_PASSWORD = Get-EnvValue "GRAFANA_ADMIN_PASSWORD"
    $env:POSTGRES_DB = Get-EnvValue "POSTGRES_DB"
    $env:POSTGRES_USER = Get-EnvValue "POSTGRES_USER"
    if ([string]::IsNullOrWhiteSpace($env:POSTGRES_DB)) { $env:POSTGRES_DB = "lapsesense" }
    if ([string]::IsNullOrWhiteSpace($env:POSTGRES_USER)) { $env:POSTGRES_USER = "lapsesense" }

    Write-Step "Starting database, MQTT broker and trace collector"
    & docker compose up -d postgres mosquitto jaeger
    if ($LASTEXITCODE -ne 0) { throw "Docker Compose could not start the infrastructure services." }
    $ready = $false
    for ($attempt = 0; $attempt -lt 40; $attempt++) {
        & docker compose exec -T postgres pg_isready -U $env:POSTGRES_USER -d $env:POSTGRES_DB *> $null
        if ($LASTEXITCODE -eq 0) { $ready = $true; break }
        Start-Sleep -Seconds 3
    }
    if (-not $ready) { throw "PostgreSQL did not become ready. Inspect: docker compose logs postgres" }

    Write-Step "Applying idempotent database migrations"
    foreach ($migration in @("backend/migrations/000001_initial_telemetry.sql","backend/migrations/000002_anomaly_predictions.sql","backend/migrations/000003_alert_lifecycle.sql","backend/migrations/000004_maintenance_work_orders.sql")) {
        Get-Content -Raw $migration | docker compose exec -T postgres psql -U $env:POSTGRES_USER -d $env:POSTGRES_DB -v ON_ERROR_STOP=1
        if ($LASTEXITCODE -ne 0) { throw "Database migration failed: $migration. No volumes were deleted; inspect the PostgreSQL output above." }
    }

    Write-Step "Building and starting the backend and observability services"
    & docker compose up -d --build backend prometheus grafana
    if ($LASTEXITCODE -ne 0) { throw "Docker Compose could not build/start the backend stack." }
    Wait-ForHttp "http://127.0.0.1:8080/readyz" "LapseSense API"
    Wait-ForHttp "http://127.0.0.1:9090/-/ready" "Prometheus"
    Wait-ForHttp "http://127.0.0.1:3000/api/health" "Grafana"
    & docker compose exec -T grafana grafana cli admin reset-admin-password $env:GRAFANA_ADMIN_PASSWORD *> $null
    if ($LASTEXITCODE -ne 0) { Write-Warning "Grafana password reset was not confirmed. Check the existing Grafana login before the demo." }

    Write-Step "Preparing and starting the operator dashboard"
    Set-Content "frontend/.env.local" @("VITE_API_BASE_URL=http://127.0.0.1:8080","VITE_OPERATOR_API_KEY=$env:OPERATOR_API_KEY") -Encoding ascii
    if (-not (Test-Path "frontend/node_modules")) {
        Push-Location "frontend"
        try { & npm install; if ($LASTEXITCODE -ne 0) { throw "npm install failed. Check Node/npm and network connectivity." } }
        finally { Pop-Location }
    }
    $stateDir = Join-Path $Root ".lapsesense"
    $logDir = Join-Path $stateDir "logs"
    New-Item -ItemType Directory -Force -Path $logDir | Out-Null

    $frontendPidFile = Join-Path $stateDir "frontend.pid"
    if (Test-Path $frontendPidFile) {
        $oldPid = [int](Get-Content $frontendPidFile -Raw)
        if (Get-Process -Id $oldPid -ErrorAction SilentlyContinue) { Write-Host "A launcher-managed frontend process is already running (PID $oldPid)." -ForegroundColor Yellow }
        else { Remove-Item $frontendPidFile -Force }
    }
    if (-not (Test-Path $frontendPidFile)) {
        $frontend = Start-Process -FilePath "cmd.exe" -ArgumentList "/c npm run dev" -WorkingDirectory (Join-Path $Root "frontend") -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $logDir "frontend.out.log") -RedirectStandardError (Join-Path $logDir "frontend.err.log")
        Set-Content $frontendPidFile $frontend.Id -Encoding ascii
    }
    Wait-ForHttp "http://127.0.0.1:5173" "LapseSense dashboard"

    Write-Step "Starting the virtual machine fleet"
    $simulatorPidFile = Join-Path $stateDir "simulator.pid"
    if (Test-Path $simulatorPidFile) {
        $oldPid = [int](Get-Content $simulatorPidFile -Raw)
        if (Get-Process -Id $oldPid -ErrorAction SilentlyContinue) { Write-Host "A launcher-managed simulator is already running (PID $oldPid)." -ForegroundColor Yellow }
        else { Remove-Item $simulatorPidFile -Force }
    }
    if (-not (Test-Path $simulatorPidFile)) {
        $simArgs = @("-m","lapsesense_sim","--transport","mqtt","--machine-count","$MachineCount","--machine-id-prefix","DEMO","--fault",$Fault,"--count","0","--interval","$Interval")
        $simulator = Start-Process -FilePath $Python -ArgumentList $simArgs -WorkingDirectory $Root -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $logDir "simulator.out.log") -RedirectStandardError (Join-Path $logDir "simulator.err.log")
        Set-Content $simulatorPidFile $simulator.Id -Encoding ascii
    }
    Write-Host ""
    Write-Host "LapseSense is ready." -ForegroundColor Green
    Write-Host "Dashboard:  http://127.0.0.1:5173"
    Write-Host "Grafana:    http://127.0.0.1:3000  (admin / password stored in .env)"
    Write-Host "Prometheus: http://127.0.0.1:9090"
    Write-Host "Jaeger:     http://127.0.0.1:16686"
    Write-Host "API health: http://127.0.0.1:8080/readyz"
    Write-Host "Fleet:      $MachineCount simulated machines; scenario=$Fault; continuous telemetry"
    Write-Host "Logs:       .lapsesense\logs"
    Write-Host "Stop:       .\stop-lapsesense.ps1"
    if (-not $NoBrowser) { Start-Process "http://127.0.0.1:5173"; Start-Process "http://127.0.0.1:3000" }
} catch {
    Write-Host ""
    Write-Host "LapseSense startup stopped: $($_.Exception.Message)" -ForegroundColor Red
    Write-Host "Inspect service logs with: docker compose logs --tail=100" -ForegroundColor Yellow
    exit 1
}
