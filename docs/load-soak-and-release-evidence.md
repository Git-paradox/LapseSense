# Load, soak and release evidence

This guide explains how to produce and review repeatable evidence for a LapseSense demo. It does not claim production capacity or real-world predictive-maintenance accuracy.

## What the benchmark measures

`scripts/run_load_soak_test.py` runs a synthetic MQTT fleet while issuing concurrent authenticated telemetry-history requests to the Go API. Its JSON report records the scenario, fleet size, expected and persisted event counts, ingestion rate, API request outcomes, HTTP status breakdown, and p50/p95/p99/max request latency.

The benchmark does **not** measure host CPU, memory, disk I/O, network saturation, physical-machine behavior, or model accuracy. Results depend on the machine running Docker, its configuration, and other workloads. Treat them as reproducible observations for that environment, not service-level guarantees.

## Run a short smoke benchmark

Run from the repository root in PowerShell after the normal demo is healthy. The launcher creates the local credentials in `.env`; load the operator key into the current shell without printing it:

```powershell
$env:OPERATOR_API_KEY = (Get-Content .env | Where-Object { $_ -match '^OPERATOR_API_KEY=' } | Select-Object -First 1) -replace '^OPERATOR_API_KEY=', ''
python scripts/run_load_soak_test.py --duration-seconds 60 --machine-count 5 --concurrency 4 --output reports/load-smoke.json
python scripts/validate_load_soak_report.py reports/load-smoke.json
```

Keep the report local until secrets and environment-specific details have been checked. The report does not include the API key, but it may still reveal operational details.

## Run a sustained soak

For a longer observation, start with a modest fleet and increase duration only after the short run passes:

```powershell
python scripts/run_load_soak_test.py --duration-seconds 7200 --machine-count 5 --concurrency 4 --output reports/load-soak-2h.json
python scripts/validate_load_soak_report.py reports/load-soak-2h.json
```

A two-hour run is a suggested manual exercise, not a result already achieved by CI. Keep the host powered and avoid changing the stack during the run. Record the host CPU/RAM, Docker resource limits, software revision, and any concurrent workloads separately if you want to compare runs meaningfully.

## Acceptance checks

The validator checks the report schema and internal consistency, then requires:

- Persisted events equal expected events.
- Per-machine event totals sum to the persisted event count.
- Every benchmark API request succeeded (no 429, 5xx, timeout/transport status 0, or other non-200 response).
- The simulator exited successfully.

A report can be structurally valid but fail acceptance. Investigate the status breakdown and backend/broker logs rather than treating a failed run as a performance result. The validator does not decide whether a latency value is “good”; set an explicit target before comparing environments.

## Reproducibility record

For each manual run, retain:

| Field | Record |
|---|---|
| Git revision | Commit SHA |
| Date/time | Start time and timezone |
| Host | OS, CPU, RAM |
| Runtime | Docker Desktop and Docker Engine versions |
| Scenario | Fleet size, duration, interval, concurrency |
| Result | Validator pass/fail and report path |
| Notes | Resource limits, background workloads, interruptions |

Do not fill this table with estimated values. Use measurements from the actual demo host.

## Portfolio and release checklist

- [ ] Clone the repository and run `.\start-lapsesense.ps1` on a clean Windows environment.
- [ ] Confirm machine readings update in the dashboard.
- [ ] Run the automated Python, Go/PostgreSQL, MQTT, frontend, Windows launcher and Compose CI checks.
- [ ] Run and validate a short load benchmark.
- [ ] Run a sustained soak on the intended demo host and retain its actual report.
- [ ] Exercise database backup and restore using the [recovery guide](backup-and-recovery.md), preferably against disposable data first.
- [ ] Capture dashboard and observability screenshots from the actual running demo; redact credentials and private host details.
- [ ] State clearly that the machine telemetry and fault labels are synthetic and that no physical industrial deployment has been validated.

A green CI pipeline establishes that the automated checks passed for a commit. It does not replace the clean-host demo, sustained soak, or manual recovery drill.
