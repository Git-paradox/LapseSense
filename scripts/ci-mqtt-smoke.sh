#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BACKEND_DIR="$ROOT_DIR/backend"
LOG_FILE="$(mktemp)"
INGESTOR_BIN="$(mktemp)"
INGESTOR_PID=""
export OPERATOR_API_KEY="ci-operator-key-7f0d9c2a"
export ANALYTICS_API_KEY="ci-analytics-key-3b8e1d6c"

cleanup() {
  if [[ -n "$INGESTOR_PID" ]] && kill -0 "$INGESTOR_PID" 2>/dev/null; then
    kill "$INGESTOR_PID" 2>/dev/null || true
    wait "$INGESTOR_PID" 2>/dev/null || true
  fi
  docker compose -f "$ROOT_DIR/docker-compose.yml" down --remove-orphans
  rm -f "$LOG_FILE" "$INGESTOR_BIN"
}
trap cleanup EXIT

echo "Starting Mosquitto and PostgreSQL..."
docker compose -f "$ROOT_DIR/docker-compose.yml" up -d --wait mosquitto postgres

echo "Applying PostgreSQL schema..."
docker compose -f "$ROOT_DIR/docker-compose.yml" exec -T postgres \
  psql -U lapsesense -d lapsesense -v ON_ERROR_STOP=1 \
  < "$BACKEND_DIR/migrations/000001_initial_telemetry.sql"

echo "Building Go ingestor..."
(
  cd "$BACKEND_DIR"
  go build -o "$INGESTOR_BIN" ./cmd/ingestor
)

echo "Starting Go ingestor..."
(
  cd "$BACKEND_DIR"
  DATABASE_URL="postgres://lapsesense:lapsesense_dev_only@127.0.0.1:5432/lapsesense?sslmode=disable" \
  OPERATOR_API_KEY="ci-operator-key-7f0d9c2a" \
  ANALYTICS_API_KEY="ci-analytics-key-3b8e1d6c" \
  MQTT_BROKER_URL="tcp://127.0.0.1:1883" "$INGESTOR_BIN"
) >"$LOG_FILE" 2>&1 &
INGESTOR_PID=$!

echo "Waiting for the Go ingestor subscription..."
for attempt in $(seq 1 30); do
  if grep -Fq 'subscribed to MQTT topic' "$LOG_FILE"; then
    break
  fi
  if ! kill -0 "$INGESTOR_PID" 2>/dev/null; then
    cat "$LOG_FILE"
    echo "Go ingestor exited before subscribing." >&2
    exit 1
  fi
  sleep 1
done

  if ! grep -Fq 'subscribed to MQTT topic' "$LOG_FILE"; then
  cat "$LOG_FILE"
  echo "Timed out waiting for Go ingestor subscription." >&2
  exit 1
fi

echo "Publishing telemetry from two virtual machines..."
(
  cd "$ROOT_DIR"
  python -m lapsesense_sim --transport mqtt --machine-id MACHINE-001 --count 3 --interval 0.05 --seed 101
  python -m lapsesense_sim --transport mqtt --machine-id MACHINE-002 --count 3 --interval 0.05 --seed 202
)

echo "Waiting for six telemetry events to be persisted..."
for attempt in $(seq 1 20); do
  persisted_count="$(docker compose -f "$ROOT_DIR/docker-compose.yml" exec -T postgres \
    psql -U lapsesense -d lapsesense -Atc \
    "SELECT COUNT(*) FROM telemetry_events WHERE machine_id IN ('MACHINE-001', 'MACHINE-002');" 2>/dev/null || true)"
  if [[ "$persisted_count" == "6" ]]; then
    break
  fi
  sleep 1
done

persisted_count="$(docker compose -f "$ROOT_DIR/docker-compose.yml" exec -T postgres \
  psql -U lapsesense -d lapsesense -Atc \
  "SELECT COUNT(*) FROM telemetry_events WHERE machine_id IN ('MACHINE-001', 'MACHINE-002');")"
if [[ "$persisted_count" != "6" ]]; then
  cat "$LOG_FILE"
  echo "Expected 6 persisted telemetry events, got $persisted_count." >&2
  exit 1
fi

for machine_id in MACHINE-001 MACHINE-002; do
  machine_count="$(docker compose -f "$ROOT_DIR/docker-compose.yml" exec -T postgres \
    psql -U lapsesense -d lapsesense -Atc \
    "SELECT COUNT(*) FROM telemetry_events WHERE machine_id = '$machine_id';")"
  if [[ "$machine_count" != "3" ]]; then
    cat "$LOG_FILE"
    echo "Expected 3 persisted events for $machine_id, got $machine_count." >&2
    exit 1
  fi
done

echo "PostgreSQL-backed MQTT smoke test passed: 6 events persisted across 2 machines."

echo "Waiting for the authenticated HTTP API..."
for attempt in $(seq 1 30); do
  if curl --silent --fail http://127.0.0.1:8080/healthz >/dev/null; then
    break
  fi
  sleep 1
done
if ! curl --silent --fail http://127.0.0.1:8080/healthz >/dev/null; then
  cat "$LOG_FILE"
  echo "Go HTTP API did not become ready." >&2
  exit 1
fi

echo "Running a bounded MQTT/API load benchmark..."
(
  cd "$ROOT_DIR"
  python scripts/run_load_soak_test.py \
    --api-url http://127.0.0.1:8080 \
    --mqtt-host 127.0.0.1 \
    --duration-seconds 5 \
    --machine-count 2 \
    --interval-seconds 0.25 \
    --concurrency 2 \
    --request-interval-seconds 2 \
    --timeout-seconds 3 \
    --output /tmp/lapsesense-ci-load-smoke.json
)
echo "Bounded MQTT/API load benchmark passed."
