# Isolation Forest and run-level evaluation preparation

Install the optional machine-learning dependency:

```bash
python -m pip install -e "./simulator[ml]"
```

## Split by complete simulator run

Use `lapsesense_sim.modeling.split_by_run` before fitting or tuning:

```python
from lapsesense_sim.modeling import split_by_run, IsolationForestDetector

splits = split_by_run(feature_rows, seed=42)
detector = IsolationForestDetector(random_state=42).fit(splits["train"])
scored = detector.score(splits["test"])
```

Every row from one `run_id` is assigned to exactly one split. The split helper
requires at least three distinct runs and produces non-empty train, validation,
and test partitions. Use validation runs for threshold/model choices; reserve
test runs for final evaluation.

## Detector semantics

The wrapper fits scikit-learn's Isolation Forest using normal-labelled training
windows only. The simulator's `fault` value is excluded from the feature matrix
and retained only as ground truth in scored output. Larger `anomaly_score`
values indicate more anomalous samples (the sign of scikit-learn's
`decision_function` is inverted). The output includes an anomaly flag and
explicit model name/version metadata. Each scored row also includes per-feature\nperturbation contributions: one feature at a time is replaced with its normal\ntraining median and the anomaly-score change is recorded. The largest absolute\nchange is identified as `top_feature`.

## Explanation caveats\n\nPerturbation contributions are diagnostic hints, not causal explanations.\nFeatures can be correlated, and changing one feature while holding all others\nfixed may create combinations that do not occur naturally. A positive\ncontribution means that feature increases the anomaly score relative to its\nmedian-replaced counterfactual; a negative value means it decreases the score.\n\n## Limitations

This increment provides the model primitive and leakage-safe run split, not a
complete evaluation report. Threshold calibration, precision/recall/F1,
false-alarm rate, event-level detection delay, and model persistence are next.
Anomaly labels from a fitted unsupervised model are not proof of a real machine
fault. Results remain limited to synthetic simulator data.
