"""Leakage-aware rolling feature extraction for labelled telemetry datasets.

The simulator's fault field is carried through as a target label only. It is
never used to calculate sensor features.
"""

import csv
import math
from collections import defaultdict
from pathlib import Path
from typing import Iterable, Mapping

SENSOR_COLUMNS = ("temperature_c", "vibration_mm_s", "rpm", "load_percent")
IDENTITY_COLUMNS = ("machine_id", "run_id", "sequence", "timestamp", "fault")
METADATA_COLUMNS = (
    "machine_id",
    "run_id",
    "window_start_sequence",
    "window_end_sequence",
    "timestamp_start",
    "timestamp_end",
    "window_size",
    "operating_state_end",
    "fault",
)
STATISTICS = ("mean", "variance", "rms", "min", "max", "trend")
FREQUENCY_COLUMNS = (
    "vibration_dominant_frequency_hz",
    "vibration_spectral_centroid_hz",
    "vibration_spectral_energy",
)
FEATURE_COLUMNS = METADATA_COLUMNS + tuple(
    f"{sensor}_{stat}" for sensor in SENSOR_COLUMNS for stat in STATISTICS
) + FREQUENCY_COLUMNS


def _finite_number(value: object, field: str) -> float:
    try:
        number = float(value)
    except (TypeError, ValueError) as exc:
        raise ValueError(f"{field} must be numeric") from exc
    if not math.isfinite(number):
        raise ValueError(f"{field} must be finite")
    return number



def _vibration_frequency_features(
    values: list[float], sample_rate_hz: float
) -> tuple[float, float, float]:
    """Return dominant frequency, spectral centroid, and normalized energy.

    A demeaned Hann-windowed one-sided DFT is used. DC is excluded from the
    frequency estimates. Windows shorter than four samples return zeros because
    they do not provide a useful frequency estimate.
    """
    count = len(values)
    if count < 4:
        return 0.0, 0.0, 0.0

    mean = sum(values) / count
    windowed = [
        (value - mean) * (0.5 - 0.5 * math.cos(2 * math.pi * index / (count - 1)))
        for index, value in enumerate(values)
    ]
    magnitudes: list[tuple[float, float]] = []
    for frequency_bin in range(1, count // 2 + 1):
        real = sum(
            value * math.cos(2 * math.pi * frequency_bin * index / count)
            for index, value in enumerate(windowed)
        )
        imaginary = -sum(
            value * math.sin(2 * math.pi * frequency_bin * index / count)
            for index, value in enumerate(windowed)
        )
        magnitude = math.hypot(real, imaginary)
        frequency = frequency_bin * sample_rate_hz / count
        magnitudes.append((frequency, magnitude))

    total_magnitude = sum(magnitude for _, magnitude in magnitudes)
    dominant = max(magnitudes, key=lambda item: item[1])[0] if total_magnitude else 0.0
    centroid = (
        sum(frequency * magnitude for frequency, magnitude in magnitudes) / total_magnitude
        if total_magnitude else 0.0
    )
    energy = sum(value * value for value in windowed) / (count * count)
    return dominant, centroid, energy


def extract_rolling_features(
    rows: Iterable[Mapping[str, object]],
    window_size: int,
    stride: int = 1,
    sample_rate_hz: float = 1.0,
) -> list[dict[str, object]]:
    """Return complete rolling windows, independently per machine and run.

    Windows are ordered by sequence. The final event's fault value is the
    window target label; fault labels are deliberately excluded from features.
    Variance is population variance and trend is least-squares change per
    sequence tick. Incomplete trailing windows are omitted.
    """
    if window_size < 1:
        raise ValueError("window_size must be at least 1")
    if stride < 1:
        raise ValueError("stride must be at least 1")
    sample_rate_hz = _finite_number(sample_rate_hz, "sample_rate_hz")
    if sample_rate_hz <= 0:
        raise ValueError("sample_rate_hz must be positive")

    grouped: dict[tuple[str, str], list[dict[str, object]]] = defaultdict(list)
    required = set(IDENTITY_COLUMNS) | set(SENSOR_COLUMNS) | {"operating_state"}
    for row_number, source in enumerate(rows, start=2):
        missing = required - source.keys()
        if missing:
            raise ValueError(
                f"row {row_number} is missing columns: {', '.join(sorted(missing))}"
            )
        machine_id = str(source["machine_id"]).strip()
        run_id = str(source["run_id"]).strip()
        if not machine_id or not run_id:
            raise ValueError(f"row {row_number} has an empty machine_id or run_id")
        try:
            sequence = int(source["sequence"])
        except (TypeError, ValueError) as exc:
            raise ValueError(f"row {row_number} has an invalid sequence") from exc
        if sequence < 1:
            raise ValueError(f"row {row_number} sequence must be positive")

        event: dict[str, object] = {
            "machine_id": machine_id,
            "run_id": run_id,
            "sequence": sequence,
            "timestamp": str(source["timestamp"]),
            "operating_state": str(source["operating_state"]),
            "fault": str(source["fault"] or ""),
        }
        for sensor in SENSOR_COLUMNS:
            event[sensor] = _finite_number(source[sensor], sensor)
        grouped[(machine_id, run_id)].append(event)

    output: list[dict[str, object]] = []
    for (machine_id, run_id), events in sorted(grouped.items()):
        events.sort(key=lambda event: int(event["sequence"]))
        sequences = [int(event["sequence"]) for event in events]
        if len(sequences) != len(set(sequences)):
            raise ValueError(
                f"duplicate sequence for machine {machine_id} run {run_id}"
            )

        for start in range(0, len(events) - window_size + 1, stride):
            window = events[start : start + window_size]
            first, last = window[0], window[-1]
            result: dict[str, object] = {
                "machine_id": machine_id,
                "run_id": run_id,
                "window_start_sequence": first["sequence"],
                "window_end_sequence": last["sequence"],
                "timestamp_start": first["timestamp"],
                "timestamp_end": last["timestamp"],
                "window_size": window_size,
                "operating_state_end": last["operating_state"],
                "fault": last["fault"],
            }

            x_values = [float(event["sequence"]) for event in window]
            x_mean = sum(x_values) / len(x_values)
            x_variance = sum((value - x_mean) ** 2 for value in x_values)
            for sensor in SENSOR_COLUMNS:
                values = [float(event[sensor]) for event in window]
                mean = sum(values) / len(values)
                variance = sum((value - mean) ** 2 for value in values) / len(values)
                rms = math.sqrt(sum(value * value for value in values) / len(values))
                if x_variance == 0:
                    trend = 0.0
                else:
                    trend = sum(
                        (x - x_mean) * (value - mean)
                        for x, value in zip(x_values, values)
                    ) / x_variance
                result.update(
                    {
                        f"{sensor}_mean": mean,
                        f"{sensor}_variance": variance,
                        f"{sensor}_rms": rms,
                        f"{sensor}_min": min(values),
                        f"{sensor}_max": max(values),
                        f"{sensor}_trend": trend,
                    }
                )
            dominant, centroid, energy = _vibration_frequency_features(
                [float(event["vibration_mm_s"]) for event in window], sample_rate_hz
            )
            result.update(
                {
                    "vibration_dominant_frequency_hz": dominant,
                    "vibration_spectral_centroid_hz": centroid,
                    "vibration_spectral_energy": energy,
                }
            )
            output.append(result)
    return output


def extract_csv_features(
    input_path: str | Path,
    output_path: str | Path,
    window_size: int,
    stride: int = 1,
    sample_rate_hz: float = 1.0,
) -> int:
    """Read a labelled simulator CSV, write rolling features, and return rows."""
    with Path(input_path).open(newline="", encoding="utf-8") as source_file:
        reader = csv.DictReader(source_file)
        if reader.fieldnames is None:
            raise ValueError("input CSV must contain a header")
        features = extract_rolling_features(reader, window_size, stride, sample_rate_hz)

    destination = Path(output_path)
    with destination.open("w", newline="", encoding="utf-8") as output_file:
        writer = csv.DictWriter(output_file, fieldnames=FEATURE_COLUMNS)
        writer.writeheader()
        writer.writerows(features)
    return len(features)
