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
