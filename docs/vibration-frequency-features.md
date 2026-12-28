# Vibration frequency features

Rolling feature extraction now includes three frequency-domain descriptors for
vibration: dominant frequency (Hz), spectral centroid (Hz), and normalized
spectral energy. They are computed from each machine/run window independently.

The implementation uses a demeaned Hann-windowed one-sided discrete Fourier
transform and excludes the DC bin from frequency estimates. The sampling rate
is supplied as `sample_rate_hz` and defaults to 1 Hz; set it to the actual
simulator sampling frequency when known. Frequency resolution is
`sample_rate_hz / window_size`, and the Nyquist limit is half the sample rate.
Windows shorter than four samples return zero frequency descriptors because
they are too short for a useful estimate.

Example:

```python
from lapsesense_sim.analytics import extract_rolling_features

features = extract_rolling_features(
    telemetry_rows,
    window_size=64,
    stride=16,
    sample_rate_hz=10.0,
)
```

These descriptors are intended for simulated vibration streams and exploratory
analysis. They do not establish physical bearing-defect frequencies or
real-world diagnostic performance. Use a sampling rate and window length that
match the signal being studied.
