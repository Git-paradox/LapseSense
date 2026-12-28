# LapseSense Telemetry Contract — Version 1

Each simulator output line and MQTT message payload is one JSON telemetry event. The canonical cross-language fixture is [valid-event.json](../contracts/telemetry/v1/valid-event.json).

## Canonical event

The fixture defines the exact field names and representative values shared by the Python producer and Go consumer. The top-level fields are:

| Field | Type | Meaning |
|---|---|---|
| schema_version | integer | Contract version; currently `1` |
| event_id | UUID string | Unique identity for this generated event; unchanged when the same event is retried |
| run_id | UUID string | Identity of one simulator process/run |
| machine_id | string | Stable identifier of the virtual machine |
| timestamp | RFC 3339 timestamp | Event-generation time in UTC |
| sequence | positive integer | Incrementing counter within a machine and run |
| operating_state | string | `WARMING_UP`, `RUNNING`, `IDLE`, or `SHUTDOWN` |
| sensors | object | Numeric simulated sensor measurements |
| fault | string or null | Simulator-injected fault label (ground truth) |

## Identity and delivery semantics

- A simulator process creates one `run_id` at startup.
- Each generated event receives a new `event_id` and the next sequence number.
- A retry republishes the original serialized event. It must not generate a new `event_id` or sequence number.
- Sequence ordering is scoped to the pair `(machine_id, run_id)`. A new run starts its sequence at 1 without being mistaken for a duplicate of a previous run.
- MQTT QoS 1 provides at-least-once delivery. Duplicate delivery is expected to be possible.
- The Phase 1 in-memory consumer can identify duplicate event IDs during the current process lifetime. It does not provide durable idempotency across restarts. Phase 2 will enforce durable idempotency using PostgreSQL and a unique `event_id` constraint.

## MQTT topic

The versioned machine-specific topic is:

`lapsesense/v1/machines/{machine_id}/telemetry`

The Go consumer subscribes to:

`lapsesense/v1/machines/+/telemetry`

The topic's machine identifier must match the payload's `machine_id`.

## Sensor fields

- `temperature_c`: simulated motor temperature in degrees Celsius.
- `vibration_mm_s`: simulated vibration velocity in millimetres per second.
- `rpm`: simulated rotational speed in revolutions per minute.
- `load_percent`: simulated operating load as a percentage.

The accepted ranges are validation guardrails for this simulator contract, not claims about every real industrial machine.

## Deterministic replay

The simulator CLI supports a `--speed` multiplier to scale the wall-clock delay between ticks. For example, `--interval 1 --speed 2` emits one tick every 0.5 seconds; the default speed is 1.0. Simulation speed changes pacing, not the number or order of generated ticks.

Use `--replay` with a fixed machine configuration and seed to reproduce the complete generated event stream. Replay derives stable run and event UUIDs from the machine identity, seed, and sequence, and anchors timestamps at 2000-01-01T00:00:00Z with the configured simulated tick interval. If no seed is supplied in replay mode, seed 0 is used. Replay is intended for repeatable tests and dataset generation; do not use replay identities for independent production-like runs that need unique event IDs.

Without `--replay`, run IDs, event IDs, and timestamps retain their normal per-run behaviour.

## Labelled dataset export

The simulator can export a deterministic, multi-machine CSV dataset directly from virtual factory profiles. Each row is one machine event for one tick; the output contains schema and event identity, timestamp, sequence, operating state, flattened sensor fields, and the simulator's ground-truth fault label. An empty `fault` CSV cell means no fault was injected for that event. `BEARING_WEAR` and `OVERHEATING` identify active injected faults; these labels are not model predictions.

Example:

```bash
cd simulator
python -m lapsesense_sim --dataset-csv ./data/factory.csv --count 100 --machine-count 3 --fault bearing_wear --seed 42
```

The command writes 300 rows (100 ticks for each of 3 machines). The destination directory must already exist. Dataset export always uses deterministic replay, including when `--replay` is omitted, so the same profiles, tick count, seed, and interval produce byte-for-byte repeatable output. `--interval` and `--speed` define the simulated timestamp spacing; they do not add a wall-clock delay during export. The Python API is `export_labelled_dataset(path, profiles, ticks, seed=0, replay_interval=1.0)` in `lapsesense_sim.dataset`.

Use separate columns or records for future analytics predictions, including model/version metadata. Never overwrite the simulator's `fault` ground truth with a predicted class.

## Fault labels: ground truth, not prediction

- `null`: no fault injected.
- `BEARING_WEAR`: progressive vibration degradation is injected.
- `OVERHEATING`: a higher temperature equilibrium is injected.

Machine profiles can delay fault activation with `fault_start_tick` and bound it with `fault_duration_ticks`. Both are measured in that machine's one-based telemetry sequence. A missing duration means the injected fault remains active after its start tick. The emitted `fault` field is non-null only while the injection is active; bearing-wear progression accumulates only during active ticks.

The `fault` field is simulator ground truth. It is not an anomaly-detector output. Future analytics predictions must be represented separately with model/version metadata and a score or confidence value.

## Compatibility and validation

Consumers must reject unsupported schema versions, missing required fields, malformed identifiers, invalid timestamps, unknown JSON fields, oversized payloads, and out-of-range sensor values. Producers and consumers must be updated together for contract changes. Breaking changes require a new schema version and topic namespace.
