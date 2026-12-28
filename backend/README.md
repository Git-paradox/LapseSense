# LapseSense Go Backend

The Go backend currently runs the MQTT ingestion consumer and a read-only HTTP API in one process.

## Requirements

- Go 1.23+
- Docker Desktop with Docker Compose

## Start infrastructure

From the repository root:

```powershell
docker compose up -d postgres mosquitto
```

Apply the schema migration once to a fresh database:

```powershell
docker compose exec -T postgres psql -U lapsesense -d lapsesense -v ON_ERROR_STOP=1 < backend/migrations/000001_initial_telemetry.sql
```

## Run the backend

From the repository root:

```powershell
cd backend
go mod tidy
go test -race ./...
go run ./cmd/ingestor
```

The service connects to PostgreSQL, subscribes to MQTT and starts the HTTP API on `127.0.0.1:8080`.

## Configuration

- `DATABASE_URL`: PostgreSQL connection string. Defaults to the local Compose database.
- `MQTT_BROKER_URL`: defaults to `tcp://127.0.0.1:1883`.
- `MQTT_TOPIC`: defaults to `lapsesense/v1/machines/+/telemetry`.
- `MQTT_CLIENT_ID`: defaults to `lapsesense-go-ingestor`.
- `HTTP_ADDR`: defaults to `127.0.0.1:8080`.

## HTTP API

### Liveness

`GET /healthz`

Returns HTTP 200 when the process is responding. It does not check dependencies.

### Readiness

`GET /readyz`

Returns HTTP 200 when PostgreSQL responds to a ping, otherwise HTTP 503.

### List machines

`GET /api/v1/machines`

Returns registered machines with creation time, last-seen time and persisted event count.

### Live telemetry stream

`GET /api/v1/machines/{machineID}/stream`

Opens a Server-Sent Events connection for one machine. Each newly persisted MQTT event is sent as a JSON `data` frame. The stream sends a keep-alive comment every 20 seconds and closes when the client disconnects. Events are broadcast in-process only; reconnecting clients should reload history to fill any gap. A slow subscriber may miss frames if its bounded buffer fills, so SSE is a live update channel rather than a durable event log.

### Read telemetry history

`GET /api/v1/machines/{machineID}/telemetry`

Query parameters:

- `from`: optional RFC3339 start timestamp, inclusive. Defaults to 24 hours before the current time.
- `to`: optional RFC3339 end timestamp, exclusive. Defaults to the current time.
- `limit`: optional integer from 1 to 500. Defaults to 100.

Results are ordered newest first. The response includes the applied range, limit and result count. Requests with invalid timestamps, reversed ranges or invalid limits receive HTTP 400.

Examples:

```powershell
curl.exe http://127.0.0.1:8080/healthz
curl.exe http://127.0.0.1:8080/readyz
curl.exe http://127.0.0.1:8080/api/v1/machines
curl.exe "http://127.0.0.1:8080/api/v1/machines/MACHINE-001/telemetry?limit=50"
curl.exe "http://127.0.0.1:8080/api/v1/machines/MACHINE-001/telemetry?from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00Z"
```

The API is intentionally read-only and bound to localhost by default. Browser CORS requests are restricted to the local Vite development and preview origins (localhost and 127.0.0.1 on ports 5173 and 4173). Authentication, authorization, pagination cursors and remote deployment hardening are not yet implemented; do not expose it publicly.

## Tests

From the backend directory:

```powershell
go test -race -count=1 ./...
```

The storage integration test runs when `TEST_DATABASE_URL` is configured and the initial migration has been applied. API handler tests use a fake storage implementation and do not require PostgreSQL.

## Current limitations

All machine telemetry is simulated. The `fault` field is simulator ground truth, not an ML prediction. Live SSE delivery is in-process and best-effort; PostgreSQL remains the source of truth.
