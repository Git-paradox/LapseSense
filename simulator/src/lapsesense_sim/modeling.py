"""Optional Isolation Forest anomaly detector and run-grouped data splitting.

Install with the simulator's [ml] extra. Ground-truth fault labels are targets
only and are never included in the detector's input feature matrix.
"""

import math
import random
from datetime import datetime, timezone
from typing import Iterable, Mapping

from .baselines import FEATURE_SUFFIXES
from .analytics import SENSOR_COLUMNS


def _features(rows: list[Mapping[str, object]]) -> tuple[tuple[str, ...], list[list[float]]]:
    if not rows:
        raise ValueError("at least one feature row is required")
    names = tuple(
        f"{sensor}{suffix}"
        for sensor in SENSOR_COLUMNS
        for suffix in FEATURE_SUFFIXES
        if f"{sensor}{suffix}" in rows[0]
    )
    if not names:
        raise ValueError("no supported sensor feature columns found")
    matrix: list[list[float]] = []
    for index, row in enumerate(rows, start=1):
        values = []
        for name in names:
            if name not in row:
                raise ValueError(f"row {index} is missing feature {name}")
            try:
                value = float(row[name])
            except (TypeError, ValueError) as exc:
                raise ValueError(f"row {index} feature {name} must be numeric") from exc
            if not math.isfinite(value):
                raise ValueError(f"row {index} feature {name} must be finite")
            values.append(value)
        matrix.append(values)
    return names, matrix


def split_by_run(
    rows: Iterable[Mapping[str, object]],
    train_fraction: float = 0.6,
    validation_fraction: float = 0.2,
    test_fraction: float = 0.2,
    seed: int = 42,
) -> dict[str, list[Mapping[str, object]]]:
    """Split rows by run_id so overlapping windows from a run never cross sets."""
    fractions = (train_fraction, validation_fraction, test_fraction)
    if any(not math.isfinite(value) or value <= 0 for value in fractions):
        raise ValueError("split fractions must be finite and positive")
    if not math.isclose(sum(fractions), 1.0, rel_tol=0, abs_tol=1e-9):
        raise ValueError("split fractions must sum to 1")

    materialized = list(rows)
    grouped: dict[str, list[Mapping[str, object]]] = {}
    for index, row in enumerate(materialized, start=1):
        run_id = str(row.get("run_id", "")).strip()
        if not run_id:
            raise ValueError(f"row {index} is missing run_id")
        grouped.setdefault(run_id, []).append(row)
    run_ids = sorted(grouped)
    if len(run_ids) < 3:
        raise ValueError("at least three distinct runs are required for three-way splitting")

    random.Random(seed).shuffle(run_ids)
    count = len(run_ids)
    train_count = max(1, int(count * train_fraction))
    validation_count = max(1, int(count * validation_fraction))
    if train_count + validation_count >= count:
        train_count = count - 2
        validation_count = 1

    assignments = {
        "train": run_ids[:train_count],
        "validation": run_ids[train_count : train_count + validation_count],
        "test": run_ids[train_count + validation_count :],
    }
    return {
        split: [row for run_id in ids for row in grouped[run_id]]
        for split, ids in assignments.items()
    }


class IsolationForestDetector:
    """Isolation Forest wrapper with explicit normal-only training semantics."""

    def __init__(
        self,
        contamination: str | float = "auto",
        random_state: int = 42,
        n_estimators: int = 200,
    ) -> None:
        if n_estimators < 1:
            raise ValueError("n_estimators must be positive")
        if contamination != "auto":
            try:
                value = float(contamination)
            except (TypeError, ValueError) as exc:
                raise ValueError("contamination must be 'auto' or a value in (0, 0.5]") from exc
            if not 0 < value <= 0.5:
                raise ValueError("contamination must be 'auto' or a value in (0, 0.5]")
            contamination = value
        self.contamination = contamination
        self.random_state = random_state
        self.n_estimators = n_estimators
        self._model = None
        self._feature_names: tuple[str, ...] = ()
        self._reference_values: list[float] = []
        self._metadata: dict[str, object] | None = None

    @property
    def metadata(self) -> dict[str, object]:
        """Return a JSON-safe snapshot describing the fitted model."""
        if self._metadata is None:
            raise RuntimeError("fit the detector before requesting model metadata")
        return {
            **self._metadata,
            "features": list(self._metadata["features"]),
            "parameters": dict(self._metadata["parameters"]),
            "software": dict(self._metadata["software"]),
        }

    def fit(self, rows: Iterable[Mapping[str, object]]) -> "IsolationForestDetector":
        """Fit only normal-labelled training windows."""
        materialized = list(rows)
        normal = [row for row in materialized if not str(row.get("fault", "") or "").strip()]
        if len(normal) < 2:
            raise ValueError("at least two normal-labelled training windows are required")
        names, matrix = _features(normal)
        try:
            import sklearn
            from sklearn.ensemble import IsolationForest
        except ImportError as exc:
            raise ImportError(
                "IsolationForestDetector requires the optional dependency; "
                "install lapsesense-simulator[ml]"
            ) from exc

        model = IsolationForest(
            n_estimators=self.n_estimators,
            contamination=self.contamination,
            random_state=self.random_state,
        )
        model.fit(matrix)
        self._model = model
        self._feature_names = names
        self._reference_values = [
            sorted(column)[len(column) // 2]
            for column in zip(*matrix)
        ]
        self._metadata = {
            "model_name": "isolation_forest",
            "model_version": "1.0.0",
            "trained_at": datetime.now(timezone.utc).isoformat(),
            "training_samples": len(normal),
            "features": list(names),
            "parameters": {
                "contamination": self.contamination,
                "random_state": self.random_state,
                "n_estimators": self.n_estimators,
            },
            "software": {"scikit_learn": sklearn.__version__},
        }
        return self

    def score(self, rows: Iterable[Mapping[str, object]]) -> list[dict[str, object]]:
        """Score rows; larger anomaly_score means more anomalous."""
        if self._model is None:
            raise RuntimeError("fit the detector before scoring")
        materialized = list(rows)
        if not materialized:
            return []
        names, matrix = _features(materialized)
        if names != self._feature_names:
            raise ValueError("scoring feature columns do not match fitted columns")

        # sklearn decision_function is higher for inliers; invert its sign.
        scores = [-float(value) for value in self._model.decision_function(matrix)]
        predictions = self._model.predict(matrix)
        results = []
        for row, values, score, prediction in zip(materialized, matrix, scores, predictions):
            contributions: dict[str, float] = {}
            for index, name in enumerate(names):
                counterfactual = list(values)
                counterfactual[index] = self._reference_values[index]
                reference_score = -float(self._model.decision_function([counterfactual])[0])
                contributions[name] = score - reference_score
            top_feature = max(contributions, key=lambda name: abs(contributions[name]))
            results.append({
                **dict(row),
                "anomaly_score": score,
                "is_anomaly": prediction == -1,
                "top_feature": top_feature,
                "top_feature_contribution": contributions[top_feature],
                "feature_contributions": contributions,
                "model": self._metadata["model_name"],
                "model_version": self._metadata["model_version"],
                "model_metadata": self.metadata,
            })
        return results
