# LapseSense Telemetry Schema — Version 1

Each simulator output line is one JSON telemetry event.

## Example

```json
{
  "machine_id": "MACHINE-001",
  "timestamp": "2026-12-28T05:30:00+00:00",
  "sequence": 1,
  "operating_state": "RUNNING",
  "sensors": {
    "temperature_c": 64.2,
    "vibration_mm_s": 2.8,
    "rpm": 1450.0,
    "load_percent": 72.5
  },
  "fault": null
}
```

## Fields

| Field | Type | Meaning |
|---|---|---|
| machine_id | string | Stable identifier of the virtual machine |
| timestamp | ISO 8601 string | Time at which the reading was generated |
| sequence | integer | Per-machine incrementing event counter |
| operating_state | string | Current operating state; initially RUNNING |
| sensors | object | Numeric sensor measurements |
| fault | string or null | Simulator-injected fault label (ground truth) |

## Sensor fields

- `temperature_c`: simulated motor temperature in degrees Celsius.
- `vibration_mm_s`: simulated vibration velocity in millimetres per second.
- `rpm`: simulated rotational speed in revolutions per minute.
- `load_percent`: simulated operating load as a percentage.

## Fault labels

- `null`: no fault injected.
- `BEARING_WEAR`: progressive vibration degradation is injected.
- `OVERHEATING`: a higher temperature equilibrium is injected.

## Ground truth versus prediction

The `fault` field is ground truth produced by the simulator. It describes the scenario that was deliberately injected. It is not an anomaly detector output.

A future analytics component must publish its own prediction separately, including model/version metadata and a confidence or score where appropriate. Keeping these concepts separate allows us to evaluate precision, recall, false positives, and detection delay.

## MQTT transport

When MQTT transport is enabled, the JSON event is published as the message payload. The default topic is:

`lapsesense/machines/telemetry`

The default Quality of Service is QoS 1 (at-least-once delivery). Consumers should therefore be prepared to handle a repeated event. The per-machine `sequence` field can help detect duplicates and gaps.

## Versioning

This is the initial schema. Before introducing breaking changes, we'll define a versioning strategy and update the simulator, backend, analytics service, and documentation together.
