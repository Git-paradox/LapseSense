# Prediction and alert contract

LapseSense stores model predictions separately from telemetry and simulator fault
labels. A prediction is produced by an analytics component; this API does not
run a model or infer a prediction from the telemetry `fault` field.

## Submit a prediction

`POST /api/v1/predictions`

The request body is one JSON object (maximum 64 KiB). Unknown fields are
rejected. Required fields are:

| Field | Type | Meaning |
|---|---|---|
| `prediction_id` | UUID | Stable idempotency identity for this prediction |
| `machine_id` | string | Machine associated with the scored window |
| `run_id` | UUID | Existing simulator run for that machine |
| `predicted_at` | RFC3339 timestamp | Time represented by the scored window |
| `model_name` | string | Detector name |
| `model_version` | string | Detector contract/version |
| `anomaly_score` | number | Raw detector score |
| `threshold` | number | Threshold applied by the producer |
| `is_anomaly` | boolean | Producer's threshold decision |

Optional explanation fields are `top_feature`,
`top_feature_contribution`, `feature_contributions`, and `model_metadata`.
An anomalous prediction must also include `severity` (`low`, `medium`, or
`high`). A normal prediction must send `severity: null`.

Example anomaly prediction:

```json
{
  "prediction_id": "018f3e2a-7b4c-7d91-8e6f-1234567890ab",
  "machine_id": "MOTOR-001",
  "run_id": "018f3e2a-7b4c-7d91-8e6f-1234567890cd",
  "predicted_at": "2026-12-28T12:00:00Z",
  "model_name": "isolation_forest",
  "model_version": "1.0.0",
  "anomaly_score": 0.42,
  "threshold": 0.31,
  "is_anomaly": true,
  "severity": "high",
  "top_feature": "vibration_rms",
  "top_feature_contribution": 0.12,
  "feature_contributions": {"vibration_rms": 0.12},
  "model_metadata": {"training_samples": 120}
}
```

A newly inserted prediction returns HTTP 201. A repeated `prediction_id`
returns HTTP 200 with `inserted: false`; the existing record is not replaced.
Machine and run IDs must already exist in telemetry storage.

## List alerts

`GET /api/v1/alerts`

Only predictions with `is_anomaly: true` are returned. Results are newest
first. Optional query parameters:

- `machine_id`: filter to one machine.
- `limit`: 1–200; defaults to 100.

The response includes the original score, threshold, model identity, severity,
top feature, feature contributions, model metadata, workflow status, assignee,
and update timestamp. New alerts start with `status: open`.

## Update alert workflow

`PATCH /api/v1/alerts/{prediction_id}`

Request body:

```json
{
  "status": "acknowledged",
  "assigned_to": "operator@example.test"
}
```

`status` is required and must be `open`, `acknowledged`, or `resolved`.
`assigned_to` is optional and may be an empty string to clear the assignment;
non-empty values are limited to 120 characters. Updates change workflow state
only; the original prediction score and explanation remain immutable. Unknown
fields and invalid IDs are rejected. The API returns 404 when the prediction
is not an anomalous alert. There is currently no authentication or audit log,
so this workflow endpoint is for local development only.

## Data integrity and boundaries

- Prediction identity is unique and idempotent in PostgreSQL.
- Predictions reference an existing machine and simulation run.
- Feature explanations and model metadata are retained as JSONB.
- Normal predictions are persisted for audit/evaluation but do not appear in
  the alerts endpoint.
- Simulator `fault` labels remain ground truth and are never converted into
  predictions by the API.
- `scripts/run_prediction_worker.py` reads persisted telemetry through the machine and telemetry APIs, extracts rolling features, fits the statistical baseline and/or Isolation Forest on normal training windows, selects a threshold using validation runs, and posts held-out-run predictions to this endpoint. It requires at least three distinct persisted runs and mixed normal/fault validation and held-out splits. It never sends simulator ground-truth labels in prediction requests.
- Severity is supplied by the prediction producer; the API validates the
  allowed vocabulary but does not invent a severity from an arbitrary score.


## Analytics prediction worker

Run `python scripts/run_prediction_worker.py --api-url http://127.0.0.1:8080 --lookback-hours 168 --model both` after the Go API is ready and a sufficiently diverse fleet history has been persisted. The worker pages through machine inventory and telemetry history, extracts rolling windows, and splits by `run_id` to prevent overlapping windows from crossing training, validation, and held-out sets. Detectors fit on normal training windows only; thresholds are selected using validation labels; only held-out windows are submitted. The worker supports `--machine-id`, `--seed`, and `--model` (`both`, `statistical_baseline`, or `isolation_forest`).

Prediction IDs are UUIDv5 values derived from model name/version, machine ID, run ID, and window end sequence. A repeat run therefore receives the API's idempotent `inserted: false` response rather than creating duplicate records. Simulator `fault` labels are used as training and evaluation targets only; they are not copied into prediction payloads or model metadata. The worker requires at least three distinct runs and both normal and fault windows in validation and held-out splits.

## Maintenance work orders

`POST /api/v1/work-orders` creates a durable maintenance work order from an
existing anomalous prediction. The request body is limited to 8 KiB and rejects
unknown fields.

```json
{
  "prediction_id": "018f3e2a-7b4c-7d91-8e6f-1234567890ab",
  "title": "Inspect bearing assembly",
  "description": "Review the recorded vibration evidence and determine the appropriate maintenance action.",
  "priority": "high",
  "assigned_to": "maintenance-team",
  "due_at": null
}
```

`title` is required (3–120 characters); `description` is optional (maximum
2,000 characters); `priority` is `low`, `normal`, or `high` (defaults to
`normal`). `assigned_to` is an optional technician/operator label (maximum
120 characters), and `due_at` is an optional RFC3339 timestamp. A work order
can only be created from a stored anomalous alert. Each alert can have at most
one work order: the first request returns HTTP 201; repeated requests return
the existing work order with HTTP 200 and `created: false`.

`GET /api/v1/work-orders` lists work orders newest/due-first, with optional
`machine_id`, `status` (`open`, `in_progress`, `completed`, `cancelled`),
and `limit` (1–200; defaults to 100) filters.

`PATCH /api/v1/work-orders/{work_order_id}` updates status and technician
assignment. Completion sets `completed_at`; reopening or cancelling clears
that timestamp. The source prediction remains unchanged. Work orders are
operational records for the synthetic digital twin and are not dispatched to
physical equipment or external maintenance systems.


## Alert evidence context

`GET /api/v1/alerts/{prediction_id}/evidence` returns the stored anomaly alert, its exact telemetry evidence window, the source telemetry records for that run, and any linked maintenance work order. The current worker scores eight-event rolling windows; the endpoint therefore returns up to the eight latest source events in the same machine/run at or before the prediction timestamp, ordered by sequence. The response includes the actual window start/end timestamps and sensor values.

The evidence response intentionally excludes the simulator `fault` field. That field is synthetic ground truth used for training/evaluation and is not an observed sensor measurement or diagnostic evidence. A missing telemetry window is represented by an empty telemetry list and a null window; the API does not fabricate measurements. A missing alert returns 404. The endpoint is read-only and does not generate a diagnosis or issue machine commands.


## Separated diagnosis context

`GET /api/v1/alerts/{prediction_id}/diagnosis-context` returns a versioned context with two deliberately separate sections:

- `facts` contains source-backed simulator telemetry, its exact time window, machine/run identity, and any linked maintenance work order. It marks the source as simulated and explicitly sets `is_physical_measurement` to `false`.
- `model_interpretation` contains the stored model name/version, anomaly score, threshold, severity, feature contributions, and metadata. Its meaning is limited to what the model output supports.

The endpoint does not generate a natural-language root-cause diagnosis. It includes caveats that model scores do not establish physical causation and that maintenance history is an operational record. Simulator `fault` labels remain excluded from the operator context because they are synthetic ground truth, not observed sensor evidence. The older evidence endpoint remains available and unchanged for compatibility.


## Diagnosis response grounding evaluation

The Python helper `lapsesense_sim.diagnosis_evaluation.evaluate_diagnosis_response` and CLI `scripts/evaluate_diagnosis_response.py` provide a deterministic structural audit for candidate assistant responses. The input document contains the `context` object returned in the diagnosis-context API's `data` field, a `response.claims` list, and optional `evaluated_at` and `max_age_seconds` values.

Each claim must include non-empty `text`, a supported `kind` (`telemetry`, `model_interpretation`, or `maintenance_history`), and one or more source references. References must resolve to event IDs, available model fields, or a linked work-order ID in the supplied context. Unknown, missing, or wrong-source references fail the evaluation. Root-cause and physical-condition/measurement claim kinds are prohibited because the context contains synthetic telemetry and model interpretation, not verified physical diagnoses.

Freshness is evaluated against the oldest timestamp among the prediction and included telemetry events. Missing, invalid, or future timestamps fail closed. The maximum age is configurable and defaults to 300 seconds. This is a policy threshold for the evaluation run, not a claim that a source is intrinsically stale in every use case.

Example input JSON:

```json
{
  "context": {
    "facts": {
      "source": "simulator_persisted_telemetry",
      "is_physical_measurement": false,
      "telemetry": [{"event_id": "event-001", "timestamp": "2026-12-28T14:59:00Z"}],
      "maintenance_history": null
    },
    "model_interpretation": {
      "predicted_at": "2026-12-28T14:59:00Z",
      "anomaly_score": 0.82,
      "threshold": 0.61
    }
  },
  "response": {
    "claims": [{
      "claim_id": "c1",
      "kind": "model_interpretation",
      "text": "The model score exceeds its threshold.",
      "evidence_refs": ["model:anomaly_score", "model:threshold"]
    }]
  },
  "max_age_seconds": 300
}
```

Run it with `python scripts/evaluate_diagnosis_response.py input.json --output report.json`. The command exits non-zero when any claim is unsupported/prohibited, provenance is invalid, or context is stale.

Important limitation: this is a structural provenance and freshness gate. It verifies that citations exist and match their declared source category; it does not perform semantic entailment or prove that natural-language claim text is actually supported by the cited values. A passing report must not be described as proof that hallucinations are impossible.
