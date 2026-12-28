#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BACKEND_DIR="$ROOT_DIR/backend"
LOG_FILE="$(mktemp)"
INGESTOR_PID=""

cleanup() {
  if [[ -n "$INGESTOR_PID" ]] && kill -0 "$INGESTOR_PID" 2>/dev/null; then
    kill "$INGESTOR_PID" 2>/dev/null || true
    wait "$INGESTOR_PID" 2>/dev/null || true
  fi
  docker compose -f "$ROOT_DIR/docker-compose.yml" down --remove-orphans
  rm -f "$LOG_FILE"
}
trap cleanup EXIT

echo "Starting local Mosquitto broker..."
docker compose -f "$ROOT_DIR/docker-compose.yml" up -d --wait mosquitto

echo "Starting Go ingestor..."
(
  cd "$BACKEND_DIR"
  MQTT_BROKER_URL="tcp://127.0.0.1:1883" go run ./cmd/ingestor
) >"$LOG_FILE" 2>&1 &
INGESTOR_PID=$!

echo "Waiting for the Go ingestor subscription..."
for attempt in $(seq 1 30); do
  if grep -q 'subscribed to MQTT topic "lapsesense/v1/machines/+/telemetry"' "$LOG_FILE"; then
    break
  fi
  if ! kill -0 "$INGESTOR_PID" 2>/dev/null; then
    cat "$LOG_FILE"
    echo "Go ingestor exited before subscribing." >&2
    exit 1
  fi
  sleep 1
done

if ! grep -q 'subscribed to MQTT topic "lapsesense/v1/machines/+/telemetry"' "$LOG_FILE"; then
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

echo "Waiting for six telemetry events to be accepted..."
for attempt in $(seq 1 20); do
  accepted_count="$(grep -c 'telemetry accepted event_id=' "$LOG_FILE" || true)"
  if [[ "$accepted_count" -ge 6 ]]; then
    break
  fi
  sleep 1
done

accepted_count="$(grep -c 'telemetry accepted event_id=' "$LOG_FILE" || true)"
if [[ "$accepted_count" -ne 6 ]]; then
  cat "$LOG_FILE"
  echo "Expected 6 accepted telemetry events, got $accepted_count." >&2
  exit 1
fi

for machine_id in MACHINE-001 MACHINE-002; do
  machine_count="$(grep -c "telemetry accepted event_id=.*machine=$machine_id " "$LOG_FILE" || true)"
  if [[ "$machine_count" -ne 3 ]]; then
    cat "$LOG_FILE"
    echo "Expected 3 accepted events for $machine_id, got $machine_count." >&2
    exit 1
  fi
done

echo "MQTT end-to-end smoke test passed: 6 events accepted across 2 machines."
