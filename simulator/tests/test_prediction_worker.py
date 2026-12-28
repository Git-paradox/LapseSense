"""Tests for prediction API payload construction and worker safety guards."""

import unittest
from datetime import datetime, timezone

from lapsesense_sim.prediction_worker import (
    PredictionWorkerError,
    _prediction_id,
    _require_both_labels,
    _severity,
    build_prediction_payload,
)


class PredictionPayloadTests(unittest.TestCase):
    def setUp(self):
        self.row = {
            "machine_id": "MOTOR-001",
            "run_id": "018f3e2a-7b4c-7d91-8e6f-1234567890cd",
            "window_end_sequence": 24,
            "timestamp_end": "2026-12-28T12:00:00Z",
            "anomaly_score": 0.8,
            "top_feature": "vibration_mm_s_rms",
            "top_feature_contribution": 0.35,
            "feature_contributions": {"vibration_mm_s_rms": 0.35},
            "fault": "BEARING_WEAR",
        }
        self.metadata = {"training_samples": 120, "features": ["vibration_mm_s_rms"]}

    def test_payload_matches_api_contract_and_excludes_ground_truth(self):
        payload = build_prediction_payload(
            self.row, 0.4, "isolation_forest", "1.0.0", self.metadata
        )
        self.assertTrue(payload["is_anomaly"])
        self.assertEqual(payload["severity"], "high")
        self.assertEqual(payload["machine_id"], "MOTOR-001")
        self.assertEqual(payload["run_id"], self.row["run_id"])
        self.assertEqual(payload["predicted_at"], "2026-12-28T12:00:00Z")
        self.assertEqual(payload["top_feature"], "vibration_mm_s_rms")
        self.assertNotIn("fault", payload)
        self.assertEqual(payload["model_metadata"], self.metadata)

    def test_normal_prediction_has_null_severity(self):
        payload = build_prediction_payload(
            self.row, 0.9, "statistical_baseline", "1.0.0", self.metadata
        )
        self.assertFalse(payload["is_anomaly"])
        self.assertIsNone(payload["severity"])

    def test_prediction_identity_is_stable_and_scoped_to_model_and_window(self):
        first = _prediction_id("isolation_forest", "1.0.0", self.row)
        self.assertEqual(first, _prediction_id("isolation_forest", "1.0.0", self.row))
        self.assertNotEqual(first, _prediction_id("statistical_baseline", "1.0.0", self.row))
        changed = {**self.row, "window_end_sequence": 26}
        self.assertNotEqual(first, _prediction_id("isolation_forest", "1.0.0", changed))

    def test_severity_bands(self):
        self.assertEqual(_severity(1.6, 1.0), "high")
        self.assertEqual(_severity(1.2, 1.0), "medium")
        self.assertEqual(_severity(1.05, 1.0), "low")

    def test_rejects_nonfinite_scores_and_invalid_timestamps(self):
        with self.assertRaises(PredictionWorkerError):
            build_prediction_payload(
                {**self.row, "anomaly_score": float("nan")},
                0.4, "isolation_forest", "1.0.0", self.metadata,
            )
        with self.assertRaises(PredictionWorkerError):
            build_prediction_payload(
                {**self.row, "timestamp_end": "not-a-time"},
                0.4, "isolation_forest", "1.0.0", self.metadata,
            )

    def test_validation_and_test_splits_must_be_mixed(self):
        _require_both_labels(
            [{"fault": ""}, {"fault": "BEARING_WEAR"}], "validation"
        )
        with self.assertRaisesRegex(PredictionWorkerError, "both normal and fault"):
            _require_both_labels([{"fault": ""}, {"fault": ""}], "test")


if __name__ == "__main__":
    unittest.main()
