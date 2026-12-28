"""Transparent per-operating-state statistical anomaly baselines.

Only normal-labelled feature windows are accepted during fitting. This is a
simple reference detector, not a trained predictive-maintenance model.
"""

import math
from datetime import datetime, timezone
from collections import defaultdict
from typing import Iterable, Mapping

from .analytics import SENSOR_COLUMNS

FEATURE_SUFFIXES = (
    "_mean", "_variance", "_rms", "_trend",
    "_dominant_frequency_hz", "_spectral_centroid_hz", "_spectral_energy",
)
DEFAULT_THRESHOLD = 3.0
SCALE_FLOOR = 1e-9


def _numeric(value: object, field: str) -> float:
    try:
        number = float(value)
    except (TypeError, ValueError) as exc:
        raise ValueError(f"{field} must be numeric") from exc
    if not math.isfinite(number):
        raise ValueError(f"{field} must be finite")
    return number


def _feature_names(row: Mapping[str, object]) -> tuple[str, ...]:
    return tuple(
        f"{sensor}{suffix}"
        for sensor in SENSOR_COLUMNS
        for suffix in FEATURE_SUFFIXES
        if f"{sensor}{suffix}" in row
    )


class StatisticalBaseline:
    """Per-state z-score baseline with auditable feature contributions."""

    def __init__(self, threshold: float = DEFAULT_THRESHOLD) -> None:
        self.threshold = _numeric(threshold, "threshold")
        if self.threshold <= 0:
            raise ValueError("threshold must be positive")
        self._baselines: dict[str, dict[str, tuple[float, float]]] = {}
        self._feature_names: tuple[str, ...] = ()
        self._metadata: dict[str, object] | None = None

    @property
    def operating_states(self) -> tuple[str, ...]:
        return tuple(sorted(self._baselines))

    @property
    def metadata(self) -> dict[str, object]:
        """Return a JSON-safe snapshot describing the fitted baseline."""
        if self._metadata is None:
            raise RuntimeError("fit the baseline before requesting model metadata")
        return {
            **self._metadata,
            "features": list(self._metadata["features"]),
            "training_samples_by_state": dict(self._metadata["training_samples_by_state"]),
        }

    def fit(
        self,
        rows: Iterable[Mapping[str, object]],
        min_samples: int = 5,
    ) -> "StatisticalBaseline":
        """Fit feature means/stddevs using normal windows only, grouped by state."""
        if min_samples < 2:
            raise ValueError("min_samples must be at least 2")

        grouped: dict[str, list[Mapping[str, object]]] = defaultdict(list)
        feature_names: tuple[str, ...] | None = None
        for index, row in enumerate(rows, start=1):
            if "fault" not in row or "operating_state_end" not in row:
                raise ValueError(f"row {index} is missing fault or operating_state_end")
            if str(row["fault"] or "").strip():
                continue
            state = str(row["operating_state_end"]).strip()
            if not state:
                raise ValueError(f"row {index} has an empty operating state")
            names = _feature_names(row)
            if not names:
                raise ValueError(f"row {index} has no supported sensor features")
            if feature_names is None:
                feature_names = names
            elif names != feature_names:
                raise ValueError("feature columns must be consistent across rows")
            for name in names:
                _numeric(row[name], name)
            grouped[state].append(row)

        if not grouped:
            raise ValueError("no normal-labelled windows available for fitting")

        fitted: dict[str, dict[str, tuple[float, float]]] = {}
        for state, state_rows in grouped.items():
            if len(state_rows) < min_samples:
                raise ValueError(
                    f"state {state} has {len(state_rows)} normal windows; "
                    f"requires at least {min_samples}"
                )
            state_baseline: dict[str, tuple[float, float]] = {}
            for name in feature_names or ():
                values = [_numeric(row[name], name) for row in state_rows]
                mean = sum(values) / len(values)
                variance = sum((value - mean) ** 2 for value in values) / len(values)
                scale = max(math.sqrt(variance), SCALE_FLOOR)
                state_baseline[name] = (mean, scale)
            fitted[state] = state_baseline

        self._baselines = fitted
        self._feature_names = feature_names or ()
        self._metadata = {
            "model_name": "statistical_baseline",
            "model_version": "1.0.0",
            "trained_at": datetime.now(timezone.utc).isoformat(),
            "training_samples": sum(len(state_rows) for state_rows in grouped.values()),
            "training_samples_by_state": {
                state: len(state_rows) for state, state_rows in sorted(grouped.items())
            },
            "features": list(self._feature_names),
            "parameters": {"threshold": self.threshold, "scale_floor": SCALE_FLOOR},
        }
        return self

    def score(self, rows: Iterable[Mapping[str, object]]) -> list[dict[str, object]]:
        """Score windows; report max absolute z-score and its feature."""
        if not self._baselines:
            raise RuntimeError("fit the baseline before scoring")
        results: list[dict[str, object]] = []
        for index, row in enumerate(rows, start=1):
            if "operating_state_end" not in row:
                raise ValueError(f"row {index} is missing operating_state_end")
            state = str(row["operating_state_end"]).strip()
            if state not in self._baselines:
                raise ValueError(f"no fitted baseline for operating state {state!r}")

            contributions: dict[str, float] = {}
            for name in self._feature_names:
                if name not in row:
                    raise ValueError(f"row {index} is missing feature {name}")
                value = _numeric(row[name], name)
                mean, scale = self._baselines[state][name]
                contributions[name] = abs(value - mean) / scale

            top_feature = max(contributions, key=contributions.get)
            anomaly_score = contributions[top_feature]
            result = dict(row)
            result.update(
                {
                    "anomaly_score": anomaly_score,
                    "is_anomaly": anomaly_score >= self.threshold,
                    "top_feature": top_feature,
                    "top_feature_z_score": contributions[top_feature],
                    "feature_contributions": contributions,
                    "model": self._metadata["model_name"],
                    "model_version": self._metadata["model_version"],
                    "model_metadata": self.metadata,
                }
            )
            results.append(result)
        return results
