# Analytics feature engineering — first increment

LapseSense begins analytics with deterministic, dependency-free feature extraction
before fitting any machine-learning model.

## Input and output

Input is the simulator's labelled CSV from
`lapsesense_sim.dataset.export_labelled_dataset`. Use the new
`lapsesense_sim.analytics.extract_csv_features` API:

```python
from lapsesense_sim.analytics import extract_csv_features

count = extract_csv_features(
    "factory.csv",
    "factory_features.csv",
    window_size=10,
    stride=1,
)
print(f"Generated {count} feature windows")
```

The extractor groups events by `(machine_id, run_id)`, sorts each group by
sequence, and never mixes different machines or simulator runs. It emits only
complete windows. `stride` controls how far the window advances.

For each sensor (`temperature_c`, `vibration_mm_s`, `rpm`, and
`load_percent`), the output includes mean, population variance, RMS, minimum,
maximum, and least-squares trend per sequence tick. Window metadata includes
machine/run identity, sequence and timestamp boundaries, window size, and the
final event's operating state.

## Ground-truth separation

The output `fault` column is the final event's simulator ground-truth label
and is a target/annotation only. It is never included in feature calculations.
For windows that cross a fault transition, the label reflects the final event
in the window. Future model predictions must use separate fields and must not
overwrite this label.

## Current limitations

- These are descriptive time-domain features, not frequency-domain features.
- Windows are fixed-size and currently do not account for missing sequence ticks.
- No model is trained and no predictive-performance claim is made.
- Variance is population variance; trend is ordinary least-squares slope over
  the sequence values.
