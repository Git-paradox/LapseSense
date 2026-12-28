# LapseSense Go Ingestion Service

The first Go backend component subscribes to MQTT telemetry, validates each event against the LapseSense telemetry contract, and logs accepted readings.

## Requirements

- Go 1.23+
- Local Mosquitto broker (start it from the repository root with Docker Compose)

## Run

From the repository root:

```powershell
cd backend
go mod tidy
go run ./cmd/ingestor
```

The default configuration subscribes to `lapsesense/#` on `tcp://127.0.0.1:1883`.

Environment variables:

- `MQTT_BROKER_URL`: default `tcp://127.0.0.1:1883`
- `MQTT_TOPIC`: default `lapsesense/#`
- `MQTT_CLIENT_ID`: default `lapsesense-go-ingestor`

## Tests

From the `backend` directory:

```powershell
go test ./...
```

## Current scope

- MQTT subscription and reconnect configuration.
- JSON decoding and telemetry validation.
- Per-machine sequence gap, duplicate, and out-of-order detection.
- Structured human-readable log output.

Telemetry is not persisted yet. PostgreSQL storage and durable idempotency will be introduced in a later milestone. Sequence tracking is currently in-memory and resets when the process restarts.
