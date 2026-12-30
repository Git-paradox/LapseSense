# LapseSense project guide

This guide contains the extra detail that does not belong in the short [README](../README.md). It is intended for development, demos and troubleshooting.

## 1. How the system fits together

LapseSense is a simulation-first monitoring pipeline:

1. The Python simulator creates timestamped machine readings and fault labels.
2. The simulator publishes telemetry to Mosquitto over MQTT.
3. The Go backend consumes and validates messages, then stores accepted events in PostgreSQL.
4. The API exposes machine state and history to the React dashboard. Server-sent events (SSE) provide live updates.
5. The analytics worker can read persisted telemetry and submit predictions through the API.
6. Prometheus, Grafana and Jaeger provide metrics, dashboards and traces.

PostgreSQL is the durable record of telemetry. The dashboard's live stream is a convenience; a browser refresh should recover the latest stored state.

## 2. Running a local demo

The recommended path on Windows is the launcher from the repository root:

```powershell
.\start-lapsesense.ps1
```

Let the first run finish. It may need to download container images and install Python dependencies. Open the dashboard at http://127.0.0.1:5173.

To choose a different scenario:

```powershell
.\start-lapsesense.ps1 -Fault normal
.\start-lapsesense.ps1 -Fault overheating -MachineCount 8
.\start-lapsesense.ps1 -NoBrowser
```

Use the dashboard to check that machines appear, readings change, and fault states are visible. Grafana and Jaeger are supporting views; they are not required for the main demo.

Stop the local stack with:

```powershell
.\stop-lapsesense.ps1
```

This stops the demo services without intentionally deleting persisted database data. To reset local state, inspect the Compose volumes before removing anything; volume deletion is destructive.

## 3. Running the simulator directly

Install the simulator from the repository root:

```powershell
python -m venv .venv
.\.venv\Scripts\Activate.ps1
python -m pip install -e "./simulator[mqtt,ml]"
```

A finite MQTT run is useful for a quick check:

```powershell
python -m lapsesense_sim --transport mqtt --machine-count 5 --machine-id-prefix DEMO --fault bearing_wear --count 60 --interval 1 --seed 42
```

For a continuous demo, omit `--count` or set it to `0`. Stop it with Ctrl+C.

Useful simulator options:

- `--machine-count`: number of virtual machines.
- `--machine-id-prefix`: prefix used to name the fleet.
- `--fault`: `normal`, `bearing_wear` or `overheating`.
- `--seed`: repeatable sensor generation.
- `--replay`: deterministic event IDs and timestamps for replay workflows.
- `--transport`: `stdout` or `mqtt`.

Run `python -m lapsesense_sim --help` for the full option list.

## 4. Quick health checks

For a normal demo, keep checks lightweight:

- Run `docker compose ps` and confirm the backend, PostgreSQL and Mosquitto containers are up. The dashboard and observability services should also be up when used.
- Open the dashboard and confirm that machine cards and readings are visible.
- Start a short simulator run and check that the displayed values change.
- If the dashboard is stale, refresh it once to distinguish a browser/live-update issue from missing persisted telemetry.

A container marked healthy only confirms its configured health check. It does not prove that the complete telemetry path is working.

## 5. Troubleshooting

### Dashboard opens but no machines appear

Check that the backend and PostgreSQL containers are running, then refresh the dashboard. If the API is reachable but there are no machines, publish a short simulator run and check again.

### Simulator runs but the dashboard does not update

Check the telemetry path in this order:

1. Confirm the simulator is using `--transport mqtt` and the expected broker address.
2. Confirm Mosquitto is running.
3. Check whether the backend is running and healthy.
4. Refresh the dashboard to reload persisted state.

Avoid restarting every service at once. If the issue remains, inspect the backend and simulator logs around the same time window.

### MQTT clients repeatedly connect and disconnect

A connection log proves that a client reached the broker; it does not prove that telemetry was published or consumed. Check the simulator output for advancing sequence numbers, then verify whether new rows are being stored.

### No new database rows

The key distinction is whether the simulator is still publishing. If its sequence numbers stop advancing, restart only the simulator. If sequences advance but PostgreSQL remains unchanged, investigate broker delivery and backend subscription/consumer logs.

### Jaeger reports export timeouts

Trace export can fail independently of telemetry ingestion. If the dashboard and database are working, treat this as an observability issue rather than restarting the whole application. Traces are useful for diagnosis but are not required for a successful demo.

### A service is unhealthy

Use `docker compose ps` first, then inspect logs for only the affected service:

```powershell
docker compose logs --tail 80 backend
docker compose logs --tail 80 mosquitto
docker compose logs --tail 80 postgres
```

Replace the service name as needed. Avoid sharing local `.env` contents or API keys in screenshots and issue reports.

## 6. Data and analytics notes

Telemetry events are stored with machine identity, run identity, sequence, event timestamp and ingestion timestamp. A run groups events from a particular simulator execution. Sequence numbers are useful for spotting gaps within a run; they should not be compared across different runs as if they were one continuous counter.

The simulator's fault labels describe generated scenarios. Bearing-wear and overheating patterns are synthetic and should not be presented as validated physical failure signatures.

The analytics components include statistical baselines and an Isolation Forest workflow. Model evaluation should use separate runs and include both normal and fault windows in the relevant splits. A high score on generated data does not establish real-world predictive-maintenance accuracy.

For deeper detail, see:

- [Telemetry schema](telemetry-schema.md)
- [Storage](storage.md)
- [Statistical baselines](statistical-baselines.md)
- [Isolation Forest](isolation-forest.md)
- [Model evaluation](model-evaluation.md)
- [Prediction and alert contract](prediction-alert-contract.md)
- [Analytics feature engineering](analytics-feature-engineering.md)

## 7. Development checks

Run the simulator tests:

```powershell
python -m unittest discover -s simulator/tests -v
```

For the frontend:

```powershell
cd frontend
npm install
npm run build
```

For backend and integration checks, follow the commands in the repository's CI workflow. CI is the shared baseline for changes; for local demo work, focus on tests related to the files you changed plus a quick end-to-end dashboard check.

## 8. Project layout

| Path | Purpose |
|---|---|
| `simulator/` | Python machine models, telemetry generation and MQTT publishing |
| `backend/` | Go API, ingestion, migrations and server-side logic |
| `frontend/` | React dashboard |
| `scripts/` | Evaluation, prediction and operational helper scripts |
| `deploy/` and Compose files | Local services and observability configuration |
| `docs/` | Architecture, data contracts, analytics and testing notes |

## Scope

LapseSense is a portfolio and learning project. It is designed to demonstrate an end-to-end telemetry and predictive-maintenance workflow using virtual machines. It is not certified, safety-rated or suitable for controlling real industrial equipment.
