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
- The current analytics runner does not automatically post predictions to this
  endpoint. A producer/worker integration is a subsequent increment.
- Severity is supplied by the prediction producer; the API validates the
  allowed vocabulary but does not invent a severity from an arbitrary score.
