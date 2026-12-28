"""Held-out classification metrics and validation-only threshold selection.

Ground-truth fault labels are targets only. Thresholds must be selected on
validation runs and metrics reported on untouched test runs.
"""

import math
from datetime import datetime
from typing import Iterable, Mapping


def _is_fault(row: Mapping[str, object], target_key: str) -> bool:
    value = row.get(target_key, "")
    if isinstance(value, bool):
        return value
    return bool(str(value or "").strip())


def _prediction(row: Mapping[str, object], prediction_key: str) -> bool:
    value = row.get(prediction_key)
    if isinstance(value, bool):
        return value
    raise ValueError(f"{prediction_key} must be a boolean")


def binary_metrics(
    rows: Iterable[Mapping[str, object]],
    target_key: str = "fault",
    prediction_key: str = "is_anomaly",
) -> dict[str, int | float]:
    """Calculate window-level precision, recall, F1, and false-alarm rate."""
    materialized = list(rows)
    if not materialized:
        raise ValueError("at least one labelled prediction row is required")

    tp = fp = tn = fn = 0
    for index, row in enumerate(materialized, start=1):
        if target_key not in row:
            raise ValueError(f"row {index} is missing target {target_key}")
        actual = _is_fault(row, target_key)
        predicted = _prediction(row, prediction_key)
        if actual and predicted:
            tp += 1
        elif predicted:
            fp += 1
        elif actual:
            fn += 1
        else:
            tn += 1

    precision = tp / (tp + fp) if tp + fp else 0.0
    recall = tp / (tp + fn) if tp + fn else 0.0
    f1 = 2 * precision * recall / (precision + recall) if precision + recall else 0.0
    false_alarm_rate = fp / (fp + tn) if fp + tn else 0.0
    return {
        "samples": len(materialized),
        "true_positive": tp,
        "false_positive": fp,
        "true_negative": tn,
        "false_negative": fn,
        "precision": precision,
        "recall": recall,
        "f1": f1,
        "false_alarm_rate": false_alarm_rate,
    }


def select_f1_threshold(
    validation_rows: Iterable[Mapping[str, object]],
    score_key: str = "anomaly_score",
    target_key: str = "fault",
) -> dict[str, object]:
    """Choose an inclusive score threshold using validation rows only.

    Ties in F1 prefer fewer false positives, then the higher (more conservative)
    threshold. The returned metrics describe validation data, not test data.
    """
    rows = list(validation_rows)
    if not rows:
        raise ValueError("validation rows are required for threshold selection")

    scores: list[float] = []
    for index, row in enumerate(rows, start=1):
        if score_key not in row or target_key not in row:
            raise ValueError(f"row {index} is missing {score_key} or {target_key}")
        try:
            score = float(row[score_key])
        except (TypeError, ValueError) as exc:
            raise ValueError(f"row {index} score must be numeric") from exc
        if not math.isfinite(score):
            raise ValueError(f"row {index} score must be finite")
        scores.append(score)

    candidates = sorted(set(scores))
    candidates.append(math.nextafter(max(scores), math.inf))
    best: tuple[float, int, float, dict[str, int | float]] | None = None
    for threshold in candidates:
        predicted_rows = [
            {
                **row,
                "is_anomaly": float(row[score_key]) >= threshold,
            }
            for row in rows
        ]
        metrics = binary_metrics(predicted_rows, target_key=target_key)
        candidate = (float(metrics["f1"]), -int(metrics["false_positive"]), threshold, metrics)
        if best is None or candidate[:3] > best[:3]:
            best = candidate

    assert best is not None
    return {
        "threshold": best[2],
        "objective": "f1",
        "validation_metrics": best[3],
        "samples": len(rows),
    }


def _parse_timestamp(value: object) -> datetime | None:
    if value is None or not str(value).strip():
        return None
    try:
        return datetime.fromisoformat(str(value).replace("Z", "+00:00"))
    except ValueError:
        return None


def detection_delay(
    rows: Iterable[Mapping[str, object]],
    target_key: str = "fault",
    prediction_key: str = "is_anomaly",
) -> dict[str, int | float | None]:
    """Measure first detection delay for contiguous fault-window episodes.

    Rows are grouped by machine/run and ordered by window_end_sequence (or
    sequence). Delay uses timestamp_end/timestamp when both timestamps parse;
    otherwise it uses sequence ticks. Missed episodes are counted separately
    and excluded from the mean of detected-episode delays.
    """
    grouped: dict[tuple[str, str], list[Mapping[str, object]]] = {}
    for index, row in enumerate(rows, start=1):
        if target_key not in row:
            raise ValueError(f"row {index} is missing target {target_key}")
        if "run_id" not in row:
            raise ValueError(f"row {index} is missing run_id")
        key = (str(row.get("machine_id", "")), str(row["run_id"]))
        grouped.setdefault(key, []).append(row)

    delays: list[float] = []
    missed = 0
    episodes = 0
    for group_rows in grouped.values():
        def order_key(row: Mapping[str, object]) -> tuple[int, str]:
            raw = row.get("window_end_sequence", row.get("sequence", 0))
            try:
                sequence = int(raw)
            except (TypeError, ValueError):
                sequence = 0
            return sequence, str(row.get("timestamp_end", row.get("timestamp", "")))

        ordered = sorted(group_rows, key=order_key)
        index = 0
        while index < len(ordered):
            if not _is_fault(ordered[index], target_key):
                index += 1
                continue
            start = index
            while index < len(ordered) and _is_fault(ordered[index], target_key):
                index += 1
            episode = ordered[start:index]
            episodes += 1
            detected = next((row for row in episode if _prediction(row, prediction_key)), None)
            if detected is None:
                missed += 1
                continue

            first = episode[0]
            start_time = _parse_timestamp(first.get("timestamp_end", first.get("timestamp")))
            detected_time = _parse_timestamp(detected.get("timestamp_end", detected.get("timestamp")))
            if start_time is not None and detected_time is not None:
                delays.append(max(0.0, (detected_time - start_time).total_seconds()))
            else:
                start_sequence = int(first.get("window_end_sequence", first.get("sequence", 0)))
                detected_sequence = int(detected.get("window_end_sequence", detected.get("sequence", 0)))
                delays.append(float(max(0, detected_sequence - start_sequence)))

    return {
        "fault_episodes": episodes,
        "detected_episodes": len(delays),
        "missed_episodes": missed,
        "mean_detection_delay": sum(delays) / len(delays) if delays else None,
        "delay_unit": "seconds when timestamps parse; otherwise sequence ticks",
    }
