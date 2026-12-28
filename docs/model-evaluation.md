# Held-out model evaluation

The simulator evaluation helpers are in `lapsesense_sim.evaluation`.

## Select a threshold on validation runs

First split feature windows with `split_by_run`. Fit the detector on training
runs, score validation and test runs, and use only validation labels to choose
a threshold:

```python
from lapsesense_sim.modeling import IsolationForestDetector, split_by_run
from lapsesense_sim.evaluation import (
    binary_metrics,
    detection_delay,
    select_f1_threshold,
)

splits = split_by_run(feature_rows, seed=42)
detector = IsolationForestDetector(random_state=42).fit(splits["train"])
validation = detector.score(splits["validation"])
choice = select_f1_threshold(validation)
threshold = choice["threshold"]

test = detector.score(splits["test"])
for row in test:
    row["is_anomaly"] = row["anomaly_score"] >= threshold

metrics = binary_metrics(test)
delays = detection_delay(test)
```

## Metric definitions

- Precision = TP / (TP + FP).
- Recall = TP / (TP + FN).
- F1 = harmonic mean of precision and recall.
- False-alarm rate = FP / (FP + TN), measured over normal-labelled windows.
- Detection delay is the first flagged window minus the first labelled fault
  window in each contiguous fault episode, averaged over detected episodes.
  Missed episodes are counted separately and are not silently assigned a delay.

Classification metrics are window-level. Detection delay is episode-level.
When timestamps parse, delay is reported in seconds; otherwise sequence ticks
are used. A window-level false-alarm rate is not an event-level alarm rate.

## Evaluation discipline and limitations

Never select a threshold using test labels. Keep all windows from one simulator
run in one split. Report the chosen threshold and validation metrics alongside
held-out test metrics. These measurements characterize synthetic simulator
data only; they do not establish real-world predictive-maintenance accuracy.


## Reproducible report

Install the ML extra and run the checked-in evaluation workflow from the
repository root:

```bash
python -m pip install -e "./simulator[ml]"
python scripts/run_model_evaluation.py --seed 42 --output reports/model-evaluation.json
```

The runner builds a deterministic 30-machine virtual fleet with balanced
normal, bearing-wear, and overheating scenarios. It extracts eight-sample
rolling windows, splits by run ID, fits both detectors on training runs,
selects each detector's F1 threshold using validation labels, and reports
metrics on untouched test runs. The JSON output includes the seed, feature and
split configuration, per-model thresholds, validation metrics, held-out test
metrics, detection delay, model versions, and limitations.

The report is generated locally and is not committed as a result artifact;
rerun the command to regenerate it. Changing the seed changes the deterministic
simulation and run split. The script fails rather than reporting misleading
metrics if validation or test data does not contain both normal and fault
windows.


## Diagnosis response grounding checks

The diagnosis response evaluator is a separate safety-oriented check from model
classification metrics. It audits whether candidate claims cite source IDs or
model fields present in the supplied diagnosis context, rejects prohibited
root-cause and physical-condition claim categories, validates simulator-only
provenance, and fails closed for stale, invalid, missing, or future timestamps.

This is a structural check only. It does not establish natural-language
entailment and must not be presented as a guarantee against hallucinations.
