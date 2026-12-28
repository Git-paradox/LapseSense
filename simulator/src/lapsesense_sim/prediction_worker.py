"""Score persisted telemetry windows and submit idempotent predictions to LapseSense."""

from __future__ import annotations

import argparse
import json
import math
import os
import uuid
from datetime import datetime, timedelta, timezone
from typing import Any
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import Request, urlopen

from .analytics import extract_rolling_features
from .baselines import StatisticalBaseline
from .evaluation import binary_metrics, select_f1_threshold
from .modeling import IsolationForestDetector, split_by_run

PREDICTION_NAMESPACE = uuid.UUID("b58b8a6a-4c31-5f5f-9e90-0a21e3c7c2d1")


class PredictionWorkerError(RuntimeError):
    """Raised when persisted telemetry cannot safely produce predictions."""


def _request_json(api_url: str, path: str, *, params: dict[str, str] | None = None,
                  payload: dict[str, Any] | None = None, timeout: float = 15.0,
                  api_key: str | None = None) -> dict[str, Any]:
    url = api_url.rstrip("/") + path
    if params:
        url += "?" + urlencode(params)
    data = None if payload is None else json.dumps(payload, allow_nan=False).encode("utf-8")
    request = Request(
        url,
        data=data,
        headers={"Accept": "application/json",
                 **({"Content-Type": "application/json"} if data else {}),
                 **({"Authorization": f"Bearer {api_key}"} if api_key else {})},
        method="POST" if data is not None else "GET",
    )
    try:
        with urlopen(request, timeout=timeout) as response:
            decoded = json.loads(response.read().decode("utf-8"))
    except HTTPError as exc:
        detail = exc.read(2048).decode("utf-8", errors="replace")
        raise PredictionWorkerError(f"API request {path} returned HTTP {exc.code}: {detail}") from exc
    except (URLError, TimeoutError, OSError) as exc:
        raise PredictionWorkerError(f"API request {path} failed: {exc}") from exc
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise PredictionWorkerError(f"API request {path} returned invalid JSON") from exc
    if not isinstance(decoded, dict):
        raise PredictionWorkerError(f"API request {path} returned an unexpected response")
    return decoded


def fetch_persisted_feature_rows(api_url: str, lookback_hours: float = 168.0,
                                 machine_id: str = "", window_size: int = 8,
                                 stride: int = 2, sample_rate_hz: float = 1.0,
                                 api_key: str | None = None
                                 ) -> list[dict[str, object]]:
    """Fetch persisted telemetry and extract features independently per machine/run."""
    if not math.isfinite(lookback_hours) or lookback_hours <= 0:
        raise ValueError("lookback_hours must be positive and finite")
    now = datetime.now(timezone.utc)
    from_time = (now - timedelta(hours=lookback_hours)).isoformat().replace("+00:00", "Z")
    to_time = now.isoformat().replace("+00:00", "Z")

    machines: list[dict[str, Any]] = []
    page = 1
    while True:
        result = _request_json(api_url, "/api/v1/machines",
                               params={"search": machine_id, "page": str(page), "limit": "200"}, api_key=api_key)
        data, meta = result.get("data"), result.get("meta", {})
        if not isinstance(data, list) or not isinstance(meta, dict):
            raise PredictionWorkerError("machine API response is missing data or pagination metadata")
        machines.extend(item for item in data if isinstance(item, dict))
        if page >= int(meta.get("total_pages", 0)):
            break
        page += 1

    if machine_id:
        machines = [item for item in machines
                    if str(item.get("machine_id", "")).casefold() == machine_id.casefold()]
        if not machines:
            raise PredictionWorkerError(f"machine {machine_id!r} was not found")
    if not machines:
        raise PredictionWorkerError("no persisted machines were found")

    events: list[dict[str, object]] = []
    for machine in machines:
        current_machine = str(machine.get("machine_id", "")).strip()
        if not current_machine:
            continue
        page = 1
        while True:
            result = _request_json(
                api_url, f"/api/v1/machines/{current_machine}/telemetry",
                params={"from": from_time, "to": to_time, "page": str(page), "limit": "500"}, api_key=api_key,
            )
            data, meta = result.get("data"), result.get("meta", {})
            if not isinstance(data, list) or not isinstance(meta, dict):
                raise PredictionWorkerError(
                    f"telemetry API response for {current_machine} is missing data or metadata"
                )
            for event in data:
                if not isinstance(event, dict):
                    continue
                sensors = event.get("sensors")
                if not isinstance(sensors, dict):
                    raise PredictionWorkerError(f"telemetry event for {current_machine} has invalid sensors")
                events.append({
                    "machine_id": current_machine,
                    "run_id": event.get("run_id", ""),
                    "sequence": event.get("sequence"),
                    "timestamp": event.get("timestamp", ""),
                    "operating_state": event.get("operating_state", ""),
                    "temperature_c": sensors.get("temperature_c"),
                    "vibration_mm_s": sensors.get("vibration_mm_s"),
                    "rpm": sensors.get("rpm"),
                    "load_percent": sensors.get("load_percent"),
                    "fault": event.get("fault") or "",
                })
            if page >= int(meta.get("total_pages", 0)):
                break
            page += 1

    if not events:
        raise PredictionWorkerError("no persisted telemetry was found in the selected time range")
    return extract_rolling_features(events, window_size, stride, sample_rate_hz)


def _require_both_labels(rows: list[dict[str, object]], split_name: str) -> None:
    labels = {bool(str(row.get("fault", "") or "").strip()) for row in rows}
    if labels != {False, True}:
        raise PredictionWorkerError(
            f"{split_name} runs must contain both normal and fault windows; "
            "collect more diverse persisted simulator runs before publishing"
        )


def _severity(score: float, threshold: float) -> str:
    if threshold > 0 and score >= threshold * 1.5:
        return "high"
    if threshold > 0 and score >= threshold * 1.15:
        return "medium"
    return "low"


def _prediction_id(model_name: str, model_version: str, row: dict[str, object]) -> str:
    identity = "|".join((model_name, model_version, str(row["machine_id"]),
                         str(row["run_id"]), str(row["window_end_sequence"])))
    return str(uuid.uuid5(PREDICTION_NAMESPACE, identity))


def build_prediction_payload(scored_row: dict[str, object], threshold: float,
                             model_name: str, model_version: str,
                             model_metadata: dict[str, object]) -> dict[str, object]:
    """Build the prediction API payload; simulator ground truth is never included."""
    score = float(scored_row["anomaly_score"])
    if not math.isfinite(score) or not math.isfinite(threshold):
        raise PredictionWorkerError("model produced a non-finite score or threshold")
    is_anomaly = score >= threshold
    contributions = scored_row.get("feature_contributions", {})
    if not isinstance(contributions, dict):
        raise PredictionWorkerError("model feature contributions are invalid")
    clean_contributions = {str(key): float(value) for key, value in contributions.items()}
    if any(not math.isfinite(value) for value in clean_contributions.values()):
        raise PredictionWorkerError("model produced non-finite feature contributions")
    top_feature = scored_row.get("top_feature")
    top_contribution = scored_row.get("top_feature_contribution",
                                      scored_row.get("top_feature_z_score"))
    timestamp = str(scored_row.get("timestamp_end", ""))
    try:
        predicted_at = datetime.fromisoformat(timestamp.replace("Z", "+00:00"))
    except ValueError as exc:
        raise PredictionWorkerError("feature window has an invalid timestamp_end") from exc
    if predicted_at.tzinfo is None:
        predicted_at = predicted_at.replace(tzinfo=timezone.utc)

    return {
        "prediction_id": _prediction_id(model_name, model_version, scored_row),
        "machine_id": str(scored_row["machine_id"]),
        "run_id": str(scored_row["run_id"]),
        "predicted_at": predicted_at.astimezone(timezone.utc).isoformat().replace("+00:00", "Z"),
        "model_name": model_name,
        "model_version": model_version,
        "anomaly_score": score,
        "threshold": threshold,
        "is_anomaly": is_anomaly,
        "severity": _severity(score, threshold) if is_anomaly else None,
        "top_feature": str(top_feature) if top_feature else None,
        "top_feature_contribution": float(top_contribution) if top_contribution is not None else None,
        "feature_contributions": clean_contributions,
        "model_metadata": model_metadata,
    }


def run_prediction_worker(api_url: str, *, lookback_hours: float = 168.0,
                          machine_id: str = "", seed: int = 42,
                          model_choice: str = "both", api_key: str | None = None) -> dict[str, object]:
    """Train, validate, score held-out runs, and idempotently post predictions."""
    rows = fetch_persisted_feature_rows(api_url, lookback_hours, machine_id, api_key=api_key)
    splits = split_by_run(rows, seed=seed)
    _require_both_labels(splits["validation"], "validation")
    _require_both_labels(splits["test"], "test")

    detectors: list[tuple[str, object]] = []
    if model_choice in ("both", "statistical_baseline"):
        detectors.append(("statistical_baseline", StatisticalBaseline().fit(splits["train"])))
    if model_choice in ("both", "isolation_forest"):
        detectors.append(("isolation_forest", IsolationForestDetector(random_state=seed).fit(splits["train"])))

    summary: dict[str, object] = {
        "feature_windows": len(rows),
        "runs": len({str(row["run_id"]) for row in rows}),
        "published": 0,
        "already_present": 0,
        "models": [],
    }
    for model_name, detector in detectors:
        validation = detector.score(splits["validation"])
        choice = select_f1_threshold(validation)
        threshold = float(choice["threshold"])
        test = detector.score(splits["test"])
        for item in test:
            item["is_anomaly"] = float(item["anomaly_score"]) >= threshold
        metadata = detector.metadata
        summary["models"].append({
            "model": model_name,
            "model_version": str(metadata["model_version"]),
            "threshold": threshold,
            "validation_f1": choice["validation_metrics"]["f1"],
            "held_out_test": binary_metrics(test),
        })
        for item in test:
            payload = build_prediction_payload(item, threshold, model_name,
                                               str(metadata["model_version"]), metadata)
            response = _request_json(api_url, "/api/v1/predictions", payload=payload, api_key=api_key)
            result = response.get("data", {})
            if not isinstance(result, dict):
                raise PredictionWorkerError("prediction API response is missing data")
            if result.get("inserted") is True:
                summary["published"] = int(summary["published"]) + 1
            elif result.get("inserted") is False:
                summary["already_present"] = int(summary["already_present"]) + 1
            else:
                raise PredictionWorkerError("prediction API response did not confirm idempotent insert")
    return summary


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Train on persisted telemetry and publish held-out anomaly predictions."
    )
    parser.add_argument("--api-url", default="http://127.0.0.1:8080")
    parser.add_argument("--lookback-hours", type=float, default=168.0)
    parser.add_argument("--machine-id", default="", help="optional exact machine ID")
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--model", choices=("both", "statistical_baseline", "isolation_forest"),
                        default="both")
    args = parser.parse_args()
    api_key = os.environ.get("ANALYTICS_API_KEY", "")
    if not api_key.strip():
        parser.error("ANALYTICS_API_KEY must be set to submit authenticated predictions")
    summary = run_prediction_worker(args.api_url, lookback_hours=args.lookback_hours,
                                    machine_id=args.machine_id, seed=args.seed,
                                    model_choice=args.model, api_key=api_key)
    print(json.dumps(summary, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
