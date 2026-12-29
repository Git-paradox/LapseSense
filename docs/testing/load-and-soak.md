# Load and soak testing

LapseSense includes a repeatable benchmark that publishes a synthetic fleet through the real MQTT simulator while concurrent authenticated clients read persisted telemetry through the Go API.

The benchmark uses a unique machine prefix for every run, so its event counts are isolated from previous simulator runs. It verifies the number of events persisted per machine, records API response status and latency samples, and writes a machine-readable JSON report. It does not write predictions, alerts, or work orders.

## Prerequisites

- Start the full Docker Compose stack and wait for the backend to become healthy.
- Apply database migrations on a fresh database (see the root README).
- Install the simulator with MQTT support: `python -m pip install -e "./simulator[mqtt]"`.
- Set `OPERATOR_API_KEY` in the PowerShell session used to run the benchmark. It must match the key configured for the backend.

## Verify the local simulator version

The benchmark requires the current simulator CLI, including `--machine-count` and `--machine-id-prefix`. After updating the repository to the latest `main`, reinstall the editable package and verify these flags are present:

```powershell
git pull origin main
python -m pip install -e "./simulator[mqtt]"
python -m lapsesense_sim --help
```

If the help output does not list both fleet options, stop before running the benchmark: the active Python environment is using an older simulator checkout or installation.

## Short load run

From the repository root in PowerShell:

```powershell
python .\scripts\run_load_soak_test.py --duration-seconds 60 --machine-count 5 --interval-seconds 0.25 --concurrency 4 --output .\reports\load-test.json
```

This produces 5 machines × 240 ticks = 1,200 expected MQTT events over approximately one minute, while four workers issue authenticated telemetry-history reads. The default per-worker request interval is three seconds (about 80 requests/minute aggregate with four workers), leaving headroom under the default API token-bucket refill rate of 120 requests/minute for baseline and final verification calls. Keep aggregate polling below the configured limit; adjust concurrency and request interval together if the API rate limit has been deliberately changed.

The script waits up to 30 seconds after publishing for asynchronous MQTT persistence to finish. A successful run requires the simulator to exit successfully, every expected event to be present in PostgreSQL as reported by the API, and every measured/final API request to return HTTP 200.

## Soak run

```powershell
python .\scripts\run_load_soak_test.py --duration-seconds 900 --machine-count 10 --interval-seconds 0.25 --concurrency 4 --output .\reports\soak-test-15m.json
```

This runs for approximately 15 minutes and expects 36,000 synthetic events. The report includes elapsed time, persisted event throughput, API request count, HTTP status distribution, and nearest-rank p50/p95/p99/max API latency in milliseconds.

## CI smoke coverage

The MQTT end-to-end CI job also runs the benchmark against its temporary Mosquitto, PostgreSQL, and Go API stack. It uses a bounded five-second workload with two simulated machines, two concurrent authenticated readers, and a two-second polling interval. This verifies the benchmark's end-to-end wiring and event-count assertions on every push and pull request. CI runner measurements are functional smoke results only; they are not a capacity baseline and must not be compared with local workstation runs.

## Interpreting results

- `expected_events` versus `persisted_events`: detects loss or incomplete persistence for the test run.
- `ingestion_events_per_second`: observed persisted event count divided by total wall-clock time, including startup and final verification.
- API latency percentiles: describe the authenticated telemetry-history read path under the selected concurrent workload; they are not a universal API latency SLO.
- HTTP failures: any non-200 benchmark request fails the run. A 429 indicates the configured request load exceeded the API rate limit; it is not a successful throughput result.
- Machine event counts: per-machine persisted totals make uneven delivery visible.

## Scope and limitations

The benchmark is a controlled local-development workload, not a production capacity certification. It exercises the MQTT-to-PostgreSQL path and concurrent telemetry-history reads, but it does not simulate internet latency, multiple hosts, TLS termination, dashboard browser rendering, model training, write-heavy alert workflows, or multi-day availability. Results depend on host hardware, Docker resource limits, database volume state, and background processes. Compare runs on the same machine and configuration. No performance target is claimed until a baseline has been collected and reviewed.
