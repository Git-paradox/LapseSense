"""Tests for leakage-aware rolling telemetry features."""

import csv
import tempfile
import unittest
from pathlib import Path

from lapsesense_sim.analytics import (
    FEATURE_COLUMNS,
    extract_csv_features,
    extract_rolling_features,
)


def event(machine, run, sequence, temperature, fault=""):
    return {
        "machine_id": machine,
        "run_id": run,
        "sequence": str(sequence),
        "timestamp": f"2000-01-01T00:00:{sequence:02d}Z",
        "operating_state": "RUNNING",
        "temperature_c": str(temperature),
        "vibration_mm_s": "2",
        "rpm": "1000",
        "load_percent": "50",
        "fault": fault,
    }


class RollingFeatureTests(unittest.TestCase):
    def test_calculates_rolling_statistics_and_trend(self):
        rows = [event("M1", "R1", 1, 10), event("M1", "R1", 2, 20), event("M1", "R1", 3, 30, "OVERHEATING")]
        features = extract_rolling_features(rows, window_size=2)

        self.assertEqual(len(features), 2)
        first = features[0]
        self.assertEqual(first["temperature_c_mean"], 15)
        self.assertEqual(first["temperature_c_variance"], 25)
        self.assertAlmostEqual(first["temperature_c_rms"], (250) ** 0.5)
        self.assertEqual(first["temperature_c_trend"], 10)
        self.assertEqual(first["fault"], "")
        self.assertEqual(features[1]["fault"], "OVERHEATING")
        self.assertEqual(first["window_start_sequence"], 1)
        self.assertEqual(first["window_end_sequence"], 2)

    def test_keeps_machine_and_run_windows_separate_and_sorts_sequences(self):
        rows = [
            event("M2", "R1", 2, 20),
            event("M1", "R2", 1, 100),
            event("M2", "R1", 1, 10),
            event("M1", "R1", 1, 5),
            event("M1", "R1", 2, 7),
        ]
        features = extract_rolling_features(rows, window_size=2)
        self.assertEqual(
            [(item["machine_id"], item["run_id"]) for item in features],
            [("M1", "R1"), ("M2", "R1")],
        )
        self.assertEqual(features[0]["temperature_c_trend"], 2)
        self.assertEqual(features[1]["temperature_c_trend"], 10)

    def test_stride_and_incomplete_windows(self):
        rows = [event("M1", "R1", i, i) for i in range(1, 6)]
        features = extract_rolling_features(rows, window_size=3, stride=2)
        self.assertEqual(
            [(item["window_start_sequence"], item["window_end_sequence"]) for item in features],
            [(1, 3), (3, 5)],
        )

    def test_fault_is_label_only_not_a_feature(self):
        rows = [event("M1", "R1", 1, 10, "OVERHEATING"), event("M1", "R1", 2, 20, "OVERHEATING")]
        feature = extract_rolling_features(rows, window_size=2)[0]
        self.assertEqual(feature["fault"], "OVERHEATING")
        self.assertNotIn("fault_mean", feature)
        self.assertNotIn("fault", [column for column in FEATURE_COLUMNS if column.endswith("_mean")])

    def test_frequency_features_detect_known_sine_frequency(self):
        import math

        rows = []
        for index in range(8):
            row = event("M1", "R1", index + 1, 30)
            row["vibration_mm_s"] = 2 + math.sin(2 * math.pi * index / 8)
            rows.append(row)
        feature = extract_rolling_features(rows, window_size=8, sample_rate_hz=8)[0]
        self.assertAlmostEqual(feature["vibration_dominant_frequency_hz"], 1.0)
        self.assertGreater(feature["vibration_spectral_centroid_hz"], 0)
        self.assertGreater(feature["vibration_spectral_energy"], 0)

    def test_frequency_features_are_zero_for_short_windows(self):
        feature = extract_rolling_features(
            [event("M1", "R1", 1, 10), event("M1", "R1", 2, 11)], window_size=2
        )[0]
        self.assertEqual(feature["vibration_dominant_frequency_hz"], 0.0)
        self.assertEqual(feature["vibration_spectral_centroid_hz"], 0.0)
        self.assertEqual(feature["vibration_spectral_energy"], 0.0)

    def test_rejects_invalid_inputs(self):
        with self.assertRaises(ValueError):
            extract_rolling_features([], window_size=0)
        with self.assertRaises(ValueError):
            extract_rolling_features([], window_size=1, stride=0)
        with self.assertRaisesRegex(ValueError, "sample_rate_hz"):
            extract_rolling_features([], window_size=1, sample_rate_hz=0)
        with self.assertRaises(ValueError):
            extract_rolling_features([event("M1", "R1", 1, "nan")], window_size=1)
        with self.assertRaises(ValueError):
            extract_rolling_features([event("M1", "R1", 1, 1), event("M1", "R1", 1, 2)], window_size=1)

    def test_csv_export_writes_feature_header_and_rows(self):
        with tempfile.TemporaryDirectory() as directory:
            source = Path(directory) / "input.csv"
            target = Path(directory) / "features.csv"
            with source.open("w", newline="", encoding="utf-8") as file:
                writer = csv.DictWriter(file, fieldnames=list(event("M1", "R1", 1, 1)))
                writer.writeheader()
                writer.writerows([event("M1", "R1", 1, 10), event("M1", "R1", 2, 20)])
            count = extract_csv_features(source, target, window_size=2)
            self.assertEqual(count, 1)
            with target.open(newline="", encoding="utf-8") as file:
                reader = csv.DictReader(file)
                rows = list(reader)
            self.assertEqual(reader.fieldnames, list(FEATURE_COLUMNS))
            self.assertEqual(len(rows), 1)
            self.assertEqual(rows[0]["temperature_c_mean"], "15.0")


if __name__ == "__main__":
    unittest.main()
