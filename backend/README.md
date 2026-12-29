# LapseSense Go Backend

The Go backend runs the MQTT telemetry consumer and HTTP API in one process. It persists telemetry, broadcasts best-effort live updates, accepts model predictions, and exposes a persistent alert workflow API.

## Requirements

- Go 1.26.12+ (the CI and container build use this patched toolchain)
- Docker Desktop with Docker Compose

## Start infrastructure and apply migrations

From the repository root:

```powershell
docker compose up -d postgres mosquitto
```

On a fresh database, apply all four migrations in order:

```powershell
Get-Content -Raw .\backend\migrations\000001_initial_telemetry.sql | docker compose exec -T postgres psql -U lapsesense -d lapsesense -v ON_ERROR_STOP=1
Get-Content -Raw .\backend\migrations\000002_anomaly_predictions.sql | docker compose exec -T postgres psql -U lapsesense -d lapsesense -v ON_ERROR_STOP=1
Get-Content -Raw .\backend\migrations\000003_alert_lifecycle.sql | docker compose exec -T postgres psql -U lapsesense -d lapsesense -v ON_ERROR_STOP=1
Get-Content -Raw .\backend\migrations\000004_maintenance_work_orders.sql | docker compose exec -T postgres psql -U lapsesense -d lapsesense -v ON_ERROR_STOP=1
```

Do not reapply migrations on every start. The first migration creates machine, run and telemetry tables; the second creates durable model-prediction storage; the third adds alert status and assignment; the fourth adds alert-linked maintenance work orders.

## Run the backend

From the repository root, generate independent local API keys and keep them in this shell:

```powershell
$env:OPERATOR_API_KEY = python -c "import secrets; print(secrets.token_urlsafe(32))"
$env:ANALYTICS_API_KEY = python -c "import secrets; print(secrets.token_urlsafe(32))"
cd backend
go test -race ./...
go run ./cmd/ingestor
```

Copy the operator value into `frontend/.env.local` as `VITE_OPERATOR_API_KEY`. Keep the analytics value in the shell used to run the prediction worker. Never commit either value.

## Run the containerized observability stack

After applying the PostgreSQL migrations, generate local credentials in PowerShell and start the backend, Prometheus, and Grafana:

```powershell
$env:OPERATOR_API_KEY = python -c "import secrets; print(secrets.token_urlsafe(32))"
$env:ANALYTICS_API_KEY = python -c "import secrets; print(secrets.token_urlsafe(32))"
$env:GRAFANA_ADMIN_PASSWORD = python -c "import secrets; print(secrets.token_urlsafe(24))"
docker compose up -d --build backend prometheus grafana
docker compose ps
```

Open the API at http://127.0.0.1:8080, Prometheus at http://127.0.0.1:9090, Grafana at http://127.0.0.1:3000, and Jaeger at http://127.0.0.1:16686. Sign in to Grafana as admin using the generated GRAFANA_ADMIN_PASSWORD. The provisioned LapseSense - Backend Overview dashboard shows HTTP request rate by route, average request duration, HTTP 5xx rate, and backend scrape health. Prometheus scrapes backend:8080 over the internal Compose network. All published ports are bound to host loopback.

HTTP server spans are exported over OTLP gRPC to Jaeger. PostgreSQL spans are created by the pgx instrumentation, and MQTT persistence is represented by a processing span. W3C Trace Context is extracted from incoming HTTP requests. Request logs include trace and span IDs when a valid span exists. The health, readiness, and metrics endpoints are excluded from tracing to avoid noisy low-value spans. No authorization headers, request bodies, or SQL parameter values are deliberately added as span attributes. Backend restarts reset its counters; Prometheus retains samples already scraped in its named volume. This stack is for local development and demonstration only.

## Configuration

- `DATABASE_URL`: PostgreSQL connection string. Defaults to the local Compose database.
- `MQTT_BROKER_URL`: defaults to `tcp://127.0.0.1:1883`.
- `MQTT_TOPIC`: defaults to `lapsesense/v1/machines/+/telemetry`.
- `MQTT_CLIENT_ID`: defaults to `lapsesense-go-ingestor`.
- `HTTP_ADDR`: defaults to `127.0.0.1:8080`.
- `OPERATOR_API_KEY`: required bearer credential for dashboard reads and operator workflow changes.
- `ANALYTICS_API_KEY`: required, distinct bearer credential for machine inventory/telemetry reads and prediction submission.
- `API_RATE_LIMIT_PER_MINUTE`: API request refill rate per source IP; defaults to `120`.
- `API_RATE_LIMIT_BURST`: initial token-bucket burst per source IP; defaults to `30`.\n- `OTEL_SERVICE_NAME`: OpenTelemetry service identity; defaults to `lapsesense-backend`.\n- `OTEL_EXPORTER_OTLP_ENDPOINT`: OTLP gRPC collector host and port. Empty disables exporting; Compose sets `jaeger:4317`.

## HTTP API

| Method and path | Purpose |
|---|---|
| `GET /healthz` | Process liveness |
| `GET /readyz` | PostgreSQL readiness |\n| `GET /metrics` | Prometheus-compatible HTTP request metrics (local-only) |
| `GET /api/v1/machines` | Searchable, paginated machine inventory and event counts |
| `GET /api/v1/machines/{machineID}/telemetry` | Time-filtered, paginated telemetry history |
| `GET /api/v1/machines/{machineID}/stream` | Per-machine Server-Sent Events |
| `POST /api/v1/predictions` | Persist a model prediction |
| `GET /api/v1/alerts` | Filtered, paginated anomalous predictions and workflow state |
| `PATCH /api/v1/alerts/{predictionID}` | Update alert status and assignee |
| `POST /api/v1/work-orders` | Create or retrieve the one work order linked to an anomaly alert |
| `GET /api/v1/work-orders` | Filtered, paginated work orders |
| `PATCH /api/v1/work-orders/{workOrderID}` | Update work order status and technician assignment |

### Telemetry history

`GET /api/v1/machines/{machineID}/telemetry`

- `from`: optional RFC3339 start timestamp, inclusive; defaults to 24 hours ago.
- `to`: optional RFC3339 end timestamp, exclusive; defaults to now.
- `limit`: 1–500; defaults to 100.

Results are newest first.

### Live telemetry stream

`GET /api/v1/machines/{machineID}/stream`

Each newly persisted MQTT event is sent as a JSON SSE `data` frame. A keep-alive comment is sent every 20 seconds. Events are broadcast in-process only; reconnecting clients should reload history to fill any gap. A slow subscriber may miss frames if its bounded buffer fills, so SSE is not a durable event log.

### Submit model predictions

`POST /api/v1/predictions`

Accepts a JSON prediction containing stable `prediction_id`, `machine_id`, `run_id`, `predicted_at`, `model_name`, `model_version`, `anomaly_score`, `threshold`, and `is_anomaly`. Optional fields retain feature contributions and model metadata. Anomalies require a producer-supplied severity (`low`, `medium`, or `high`); normal predictions must have `severity: null`.

New predictions return HTTP 201. Repeated prediction IDs return HTTP 200 with `inserted: false`, making retries idempotent. The machine and run must already exist in telemetry storage. Request bodies are limited to 64 KiB and unknown fields are rejected.

### List alerts

`GET /api/v1/alerts`

Returns only records whose model producer set `is_anomaly: true`, newest first.

- `machine_id`: optional machine filter.
- `limit`: 1–200; defaults to 100.

Alerts include model identity, score, threshold, severity, stored explanation metadata, workflow status and assignee. Status can be `open`, `acknowledged`, or `resolved`. `assigned_to` is an optional operator label (maximum 120 characters); send an empty string to clear it. The endpoint requires the operator bearer key; see the authentication and security posture notes below.

Machine inventory accepts `search` (case-insensitive machine ID substring), `page` (default 1), and `limit` (1–200, default 50). Work-order listing accepts `machine_id`, `status`, and `priority` filters, plus `page` (default 1) and `limit` (1–200, default 100). Both return the same pagination metadata.

See [the prediction and alert contract](../docs/prediction-alert-contract.md) for the complete request shape and examples. Work orders can be created only from stored anomalous predictions; each alert can have at most one work order. Status is `open`, `in_progress`, `completed`, or `cancelled`. Completion timestamps are set and cleared consistently when work orders move between states.

## Examples

```powershell
curl.exe http://127.0.0.1:8080/healthz
curl.exe http://127.0.0.1:8080/readyz
curl.exe http://127.0.0.1:8080/api/v1/machines -H "Authorization: Bearer $env:OPERATOR_API_KEY"
curl.exe "http://127.0.0.1:8080/api/v1/machines/MACHINE-001/telemetry?limit=50" -H "Authorization: Bearer $env:OPERATOR_API_KEY"
curl.exe "http://127.0.0.1:8080/api/v1/alerts?machine_id=MACHINE-001&limit=25" -H "Authorization: Bearer $env:OPERATOR_API_KEY"
curl.exe -X PATCH http://127.0.0.1:8080/api/v1/alerts/018f3e2a-7b4c-7d91-8e6f-1234567890ab -H "Authorization: Bearer $env:OPERATOR_API_KEY" -H "Content-Type: application/json" -d "{\"status\":\"acknowledged\",\"assigned_to\":\"operator@example.test\"}"
```

The API applies a per-source-IP token bucket to `/api/v1/` requests (default refill 120 requests/minute, burst 30), configurable with `API_RATE_LIMIT_PER_MINUTE` and `API_RATE_LIMIT_BURST`; health/readiness probes and CORS preflight are exempt. Excess requests receive HTTP 429 and a `Retry-After` header. Forwarding headers are not trusted, so deployments behind a proxy must provide a future trusted-client-IP configuration rather than relying on client-supplied `X-Forwarded-For`. Request headers are capped at 16 KiB. Prediction JSON bodies are capped at 64 KiB; alert and work-order mutation bodies are capped at 8 KiB and oversized bodies receive HTTP 413. The API is intentionally bound to localhost by default. CORS permits only the local Vite development and preview origins. List endpoints use bounded offset pagination; concurrent inserts can shift later pages, so clients should refresh when consistency matters. `/healthz` and `/readyz` are public. All `/api/v1/` routes require a bearer key: the operator key can read data and manage alerts/work orders, while the analytics key can read machine inventory/telemetry and submit predictions only. Unknown or missing keys receive HTTP 401; a valid key without the required role receives HTTP 403. This API-key scheme is a local-development baseline, not a substitute for a production identity provider, key rotation, TLS, or audit controls. Do not expose it to a LAN or public network. See [the security threat model](../docs/security/threat-model.md) for current risks and remediation gates.

## Tests

From the backend directory:

```powershell
go test -race -count=1 ./...
```

PostgreSQL integration tests run when `TEST_DATABASE_URL` is configured and both migrations have been applied. API handler tests use a fake storage implementation and do not require PostgreSQL.

## Current limitations

All machine telemetry is simulated. The `fault` field is simulator ground truth, not an ML prediction. The analytics prediction worker can read persisted telemetry and submit held-out model predictions through the prediction API. SSE delivery is in-process and best-effort; PostgreSQL remains the source of truth.
