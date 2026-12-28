"""Deterministic CSV export of simulator telemetry with ground-truth labels."""

import csv
from pathlib import Path
from typing import Iterable

from .factory import MachineProfile, VirtualFactory


DATASET_COLUMNS = (
    "schema_version",
    "event_id",
    "run_id",
    "machine_id",
    "timestamp",
    "sequence",
    "operating_state",
    "temperature_c",
    "vibration_mm_s",
    "rpm",
    "load_percent",
    "fault",
)


def export_labelled_dataset(
    path: str | Path,
    profiles: Iterable[MachineProfile],
    ticks: int,
    seed: int = 0,
    replay_interval: float = 1.0,
) -> int:
    """Write one labelled row per machine per tick and return the row count.

    Replay is always enabled so the same profiles, tick count, seed, and interval
    produce byte-for-byte identical CSV output. The fault column is simulator
    ground truth from the event, never a model prediction.
    """
    if ticks < 1:
        raise ValueError("ticks must be at least 1")
    if replay_interval <= 0:
        raise ValueError("replay_interval must be positive")

    configured = list(profiles)
    factory = VirtualFactory(
        configured,
        seed=seed,
        replay=True,
        replay_interval=replay_interval,
    )
    output_path = Path(path)
    row_count = 0

    with output_path.open("w", newline="", encoding="utf-8") as csv_file:
        writer = csv.DictWriter(csv_file, fieldnames=DATASET_COLUMNS)
        writer.writeheader()
        for _ in range(ticks):
            for event in factory.step():
                row = {
                    key: event[key]
                    for key in (
                        "schema_version",
                        "event_id",
                        "run_id",
                        "machine_id",
                        "timestamp",
                        "sequence",
                        "operating_state",
                    )
                }
                row.update(event["sensors"])
                row["fault"] = event["fault"] or ""
                writer.writerow(row)
                row_count += 1

    return row_count
