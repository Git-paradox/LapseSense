"""Tests for deterministic labelled dataset export."""

import csv
import tempfile
import unittest
from pathlib import Path

from lapsesense_sim.dataset import DATASET_COLUMNS, export_labelled_dataset
from lapsesense_sim.factory import MachineProfile


class LabelledDatasetTests(unittest.TestCase):
    def test_exports_one_row_per_machine_per_tick_with_ground_truth(self):
        profiles = [
            MachineProfile("MACHINE-001"),
            MachineProfile("MACHINE-002", fault="overheating", fault_start_tick=2),
        ]
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "dataset.csv"
            rows = export_labelled_dataset(output, profiles, ticks=4, seed=7)

            with output.open(newline="", encoding="utf-8") as csv_file:
                reader = csv.DictReader(csv_file)
                records = list(reader)

        self.assertEqual(rows, 8)
        self.assertEqual(reader.fieldnames, list(DATASET_COLUMNS))
        self.assertEqual(len(records), 8)
        self.assertEqual(
            [row["sequence"] for row in records if row["machine_id"] == "MACHINE-001"],
            ["1", "2", "3", "4"],
        )
        self.assertEqual(
            [row["fault"] for row in records if row["machine_id"] == "MACHINE-001"],
            ["", "", "", ""],
        )
        self.assertEqual(
            [row["fault"] for row in records if row["machine_id"] == "MACHINE-002"],
            ["", "OVERHEATING", "OVERHEATING", "OVERHEATING"],
        )

    def test_same_configuration_produces_identical_csv(self):
        profiles = [
            MachineProfile("MACHINE-001", fault="bearing_wear", fault_start_tick=2),
            MachineProfile("MACHINE-002"),
        ]
        with tempfile.TemporaryDirectory() as directory:
            first = Path(directory) / "first.csv"
            second = Path(directory) / "second.csv"
            export_labelled_dataset(first, profiles, ticks=5, seed=42, replay_interval=0.5)
            export_labelled_dataset(second, profiles, ticks=5, seed=42, replay_interval=0.5)
            self.assertEqual(first.read_bytes(), second.read_bytes())

    def test_machine_run_ids_are_distinct(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "dataset.csv"
            export_labelled_dataset(
                output,
                [MachineProfile("MACHINE-001"), MachineProfile("MACHINE-002")],
                ticks=1,
            )
            with output.open(newline="", encoding="utf-8") as csv_file:
                records = list(csv.DictReader(csv_file))
        self.assertNotEqual(records[0]["run_id"], records[1]["run_id"])

    def test_rejects_invalid_tick_count_and_interval(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "dataset.csv"
            with self.assertRaises(ValueError):
                export_labelled_dataset(output, [MachineProfile("MACHINE-001")], 0)
            with self.assertRaises(ValueError):
                export_labelled_dataset(
                    output, [MachineProfile("MACHINE-001")], 1, replay_interval=0
                )
        with self.assertRaises(ValueError):
            export_labelled_dataset("unused.csv", [], 1)


if __name__ == "__main__":
    unittest.main()
