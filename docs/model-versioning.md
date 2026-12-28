# Model versions and prediction metadata

Both anomaly detectors attach a versioned model identity and a JSON-safe
metadata snapshot to each scored prediction. The same snapshot is available
from the fitted detector's `metadata` property.

## Metadata fields

The Isolation Forest metadata includes:
- `model_name` and semantic `model_version` (`1.0.0`).
- UTC `trained_at` timestamp.
- Count of normal-labelled training windows actually used.
- Ordered feature names.
- Training parameters: contamination, random state, and estimator count.
- scikit-learn version.

The statistical baseline records its model name/version, UTC training time,
normal training sample count (overall and per operating state), feature names,
threshold, and scale floor.

Each prediction retains `model` and `model_version` and adds a
`model_metadata` object. This makes exported prediction rows self-describing
and suitable for JSONL/JSON storage alongside the prediction. Metadata access
returns defensive copies so callers cannot mutate the fitted detector's record.

## Example

```python
scored = detector.score(test_features)
for prediction in scored:
    persist_prediction(prediction)  # store the full row, including model_metadata
```

The current version is a code-level model contract version, not a claim that a
serialized trained estimator is persisted or can be reloaded. Model artifact
storage and a durable prediction table remain separate future work. All
training and prediction measurements in this project are based on simulated
telemetry.
