# Statistical anomaly baseline

The first LapseSense baseline is an interpretable per-operating-state z-score
detector. It establishes a reference before introducing Isolation Forest or
other machine-learning methods.

## Fit and score

```python
from lapsesense_sim.analytics import extract_csv_features
from lapsesense_sim.baselines import StatisticalBaseline

# Create feature windows from simulator data.
extract_csv_features("factory.csv", "features.csv", window_size=10)

# Load feature rows using csv.DictReader, then split by complete simulator run.
# Fit only on normal-labelled training windows; score held-out runs separately.
baseline = StatisticalBaseline(threshold=3.0).fit(training_rows, min_samples=30)
scored_rows = baseline.score(held_out_rows)
```

The implementation groups training windows by `operating_state_end`. For each
supported sensor feature (mean, variance, RMS, and trend), it calculates the
population mean and standard deviation from normal-labelled windows only.
Minimum and maximum are not used in this first baseline.

For each scored window, the detector calculates absolute z-scores and uses the
largest as `anomaly_score`. It returns `is_anomaly`, `top_feature`, and
`top_feature_z_score`, and a `feature_contributions` mapping containing the\nabsolute z-score for every feature so a result can be inspected. The default threshold is
3.0 and can be changed explicitly.

## Evaluation discipline

- Split by complete `run_id` before fitting or tuning; do not randomly split
  overlapping windows from the same run across training and test.
- Fit the baseline only on normal-labelled training windows.
- Keep fault labels out of feature calculations and use them only after scoring
  to evaluate detection.
- Select thresholds using validation runs, then report held-out results.
- Report false alarms per normal window/time as well as precision, recall, F1,
  and detection delay when a sequential evaluation harness is added.

## Limitations

This is a transparent statistical reference, not a production detector. It
assumes each selected feature is reasonably summarized by a mean and standard
deviation. Correlated features are not modelled jointly, overlapping windows
are not independent, and constant features use a small numerical scale floor.
No industrial accuracy or predictive-maintenance performance is claimed.
