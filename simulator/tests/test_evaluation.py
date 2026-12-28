"""Tests for held-out evaluation metrics and threshold calibration."""

import unittest

from lapsesense_sim.evaluation import binary_metrics, detection_delay, select_f1_threshold


class EvaluationTests(unittest.TestCase):
    def test_binary_metrics_and_zero_denominators(self):
        rows = [
            {"fault": "OVERHEATING", "is_anomaly": True},
            {"fault": "BEARING_WEAR", "is_anomaly": False},
            {"fault": "", "is_anomaly": True},
            {"fault": "", "is_anomaly": False},
        ]
        metrics = binary_metrics(rows)
        self.assertEqual((metrics["true_positive"], metrics["false_positive"]), (1, 1))
        self.assertEqual((metrics["true_negative"], metrics["false_negative"]), (1, 1))
        self.assertEqual(metrics["precision"], 0.5)
        self.assertEqual(metrics["recall"], 0.5)
        self.assertEqual(metrics["f1"], 0.5)
        self.assertEqual(metrics["false_alarm_rate"], 0.5)
        self.assertEqual(binary_metrics([
            {"fault": "", "is_anomaly": False}
        ])["precision"], 0.0)

    def test_threshold_is_selected_from_validation_scores(self):
        validation = [
            {"fault": "", "anomaly_score": 0.1},
            {"fault": "", "anomaly_score": 0.2},
            {"fault": "FAULT", "anomaly_score": 0.8},
            {"fault": "FAULT", "anomaly_score": 0.9},
        ]
        result = select_f1_threshold(validation)
        self.assertEqual(result["threshold"], 0.8)
        self.assertEqual(result["validation_metrics"]["f1"], 1.0)
        self.assertEqual(result["objective"], "f1")

    def test_threshold_rejects_empty_or_nonfinite_scores(self):
        with self.assertRaises(ValueError):
            select_f1_threshold([])
        with self.assertRaisesRegex(ValueError, "finite"):
            select_f1_threshold([{"fault": "", "anomaly_score": float("nan")}])

    def test_detection_delay_counts_episodes_and_misses(self):
        rows = [
            {"machine_id": "M1", "run_id": "R1", "window_end_sequence": 1, "fault": "", "is_anomaly": False},
            {"machine_id": "M1", "run_id": "R1", "window_end_sequence": 2, "fault": "FAULT", "is_anomaly": False},
            {"machine_id": "M1", "run_id": "R1", "window_end_sequence": 3, "fault": "FAULT", "is_anomaly": True},
            {"machine_id": "M1", "run_id": "R1", "window_end_sequence": 4, "fault": "", "is_anomaly": False},
            {"machine_id": "M1", "run_id": "R1", "window_end_sequence": 5, "fault": "FAULT", "is_anomaly": False},
        ]
        result = detection_delay(rows)
        self.assertEqual(result["fault_episodes"], 2)
        self.assertEqual(result["detected_episodes"], 1)
        self.assertEqual(result["missed_episodes"], 1)
        self.assertEqual(result["mean_detection_delay"], 1.0)

    def test_detection_delay_uses_timestamps_when_available(self):
        rows = [
            {"run_id": "R1", "machine_id": "M1", "sequence": 1, "timestamp": "2026-01-01T00:00:00Z", "fault": "FAULT", "is_anomaly": False},
            {"run_id": "R1", "machine_id": "M1", "sequence": 2, "timestamp": "2026-01-01T00:00:03Z", "fault": "FAULT", "is_anomaly": True},
        ]
        result = detection_delay(rows)
        self.assertEqual(result["mean_detection_delay"], 3.0)


if __name__ == "__main__":
    unittest.main()
