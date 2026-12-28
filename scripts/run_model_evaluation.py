"""Generate a deterministic held-out evaluation report for both detectors.

Run from the repository root after installing simulator[ml].
"""

import argparse
import csv
import json
import tempfile
from pathlib import Path

from lapsesense_sim.analytics import extract_rolling_features
from lapsesense_sim.dataset import export_labelled_dataset
from lapsesense_sim.evaluation import binary_metrics, detection_delay, select_f1_threshold
from lapsesense_sim.factory import MachineProfile
from lapsesense_sim.modeling import IsolationForestDetector, split_by_run
from lapsesense_sim.baselines import StatisticalBaseline


def build_profiles() -> list[MachineProfile]:
    """Create a fixed, balanced fleet with normal and injected-fault runs."""
    profiles = []
    for index in range(30):
        if index < 20:
            fault = "normal"
        elif index < 25:
            fault = "bearing_wear"
        else:
            fault = "overheating"
        profiles.append(
            MachineProfile(
                machine_id=f"MACHINE-{index:02d}",
                fault=fault,
                operating_schedule=("RUNNING",),
                fault_start_tick=25,
            )
        )
    return profiles


def _score_detector(name, detector, splits):
    validation = detector.score(splits["validation"])
    choice = select_f1_threshold(validation)
    threshold = float(choice["threshold"])

    test = detector.score(splits["test"])
    for row in test:
        row["is_anomaly"] = float(row["anomaly_score"]) >= threshold

    return {
        "model": name,
        "model_version": detector.metadata["model_version"],
        "threshold": threshold,
        "threshold_objective": choice["objective"],
        "validation": choice["validation_metrics"],
        "test": binary_metrics(test),
        "detection_delay": detection_delay(test),
        "training_samples": detector.metadata["training_samples"],
        "features": detector.metadata["features"],
    }


def generate_report(seed: int = 42) -> dict[str, object]:
    """Generate reproducible data, split by run, calibrate, and evaluate."""
    with tempfile.TemporaryDirectory(prefix="lapsesense-eval-") as temporary:
        dataset_path = Path(temporary) / "telemetry.csv"
        export_labelled_dataset(
            dataset_path,
            build_profiles(),
            ticks=64,
            seed=seed,
            replay_interval=1.0,
        )
        with dataset_path.open(newline="", encoding="utf-8") as dataset_file:
            feature_rows = extract_rolling_features(
                csv.DictReader(dataset_file),
                window_size=8,
                stride=2,
                sample_rate_hz=1.0,
            )

    splits = split_by_run(feature_rows, seed=seed)
    for name in ("validation", "test"):
        labels = {bool(str(row.get("fault", "")).strip()) for row in splits[name]}
        if labels != {False, True}:
            raise ValueError(f"{name} split must contain normal and fault windows")

    baseline = StatisticalBaseline().fit(splits["train"])
    isolation_forest = IsolationForestDetector(random_state=seed).fit(splits["train"])

    return {
        "report_version": "1.0.0",
        "dataset": {
            "source": "deterministic virtual factory simulation",
            "seed": seed,
            "machines": 30,
            "ticks_per_machine": 64,
            "window_size": 8,
            "stride": 2,
            "sample_rate_hz": 1.0,
            "feature_windows": len(feature_rows),
            "ground_truth": "fault labels are simulator-injected targets, not model inputs",
        },
        "split": {
            "strategy": "run_id grouped; no run appears in more than one split",
            "seed": seed,
            "runs": {
                name: len({str(row["run_id"]) for row in rows})
                for name, rows in splits.items()
            },
            "windows": {name: len(rows) for name, rows in splits.items()},
        },
        "models": [
            _score_detector("statistical_baseline", baseline, splits),
            _score_detector("isolation_forest", isolation_forest, splits),
        ],
        "limitations": [
            "Results describe only this deterministic synthetic simulator scenario.",
            "A fixed seed and scenario improve reproducibility but do not establish generalisation to physical machines.",
            "Thresholds are selected using validation labels; test labels are used only for final metrics.",
            "Precision, recall, F1, and false-alarm rate are window-level; detection delay is episode-level.",
            "Fault types and operating conditions are limited to the scenarios configured by this report.",
        ],
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument(
        "--output",
        type=Path,
        default=Path("reports/model-evaluation.json"),
        help="destination JSON report (default: reports/model-evaluation.json)",
    )
    args = parser.parse_args()

    report = generate_report(seed=args.seed)
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(
        json.dumps(report, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )
    print(f"Wrote held-out evaluation report to {args.output}")
    for model in report["models"]:
        metrics = model["test"]
        print(
            f"{model['model']}: precision={metrics['precision']:.3f}, "
            f"recall={metrics['recall']:.3f}, f1={metrics['f1']:.3f}, "
            f"false_alarm_rate={metrics['false_alarm_rate']:.3f}"
        )


if __name__ == "__main__":
    main()
