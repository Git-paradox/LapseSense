"""Tests for normal-only statistical anomaly baselines."""

import unittest

from lapsesense_sim.baselines import StatisticalBaseline


def row(value, fault="", state="RUNNING"):
    return {
        "operating_state_end": state,
        "fault": fault,
        "temperature_c_mean": value,
        "temperature_c_variance": 1.0,
        "vibration_mm_s_mean": 2.0,
        "vibration_mm_s_variance": 0.5,
        "rpm_mean": 1000.0,
        "rpm_variance": 4.0,
        "load_percent_mean": 50.0,
        "load_percent_variance": 2.0,
    }


class StatisticalBaselineTests(unittest.TestCase):
    def test_fit_uses_only_normal_windows_and_scores_outlier(self):
        training = [row(20), row(20.1), row(19.9), row(20.05), row(19.95), row(999, "OVERHEATING")]
        baseline = StatisticalBaseline(threshold=3).fit(training, min_samples=5)
        metadata = baseline.metadata
        self.assertEqual(metadata["model_name"], "statistical_baseline")
        self.assertEqual(metadata["model_version"], "1.0.0")
        self.assertEqual(metadata["training_samples"], 5)
        self.assertEqual(metadata["training_samples_by_state"], {"RUNNING": 5})

        scored = baseline.score([row(20), row(25, "OVERHEATING")])
        self.assertFalse(scored[0]["is_anomaly"])
        self.assertTrue(scored[1]["is_anomaly"])
        self.assertEqual(scored[1]["top_feature"], "temperature_c_mean")
        self.assertGreater(scored[1]["anomaly_score"], 3)
        self.assertEqual(scored[1]["model"], "statistical_baseline")
        self.assertEqual(scored[1]["model_version"], "1.0.0")
        self.assertEqual(scored[1]["model_metadata"], metadata)
        self.assertIn("temperature_c_mean", scored[1]["feature_contributions"])
        self.assertEqual(scored[1]["feature_contributions"]["temperature_c_mean"], scored[1]["top_feature_z_score"])

    def test_baselines_are_separate_per_operating_state(self):
        training = [
            row(20, state="RUNNING"),
            row(20.1, state="RUNNING"),
            row(19.9, state="RUNNING"),
            row(20.05, state="RUNNING"),
            row(19.95, state="RUNNING"),
            row(40, state="IDLE"),
            row(40.1, state="IDLE"),
            row(39.9, state="IDLE"),
            row(40.05, state="IDLE"),
            row(39.95, state="IDLE"),
        ]
        baseline = StatisticalBaseline().fit(training)
        scored = baseline.score([row(40, state="IDLE")])
        self.assertFalse(scored[0]["is_anomaly"])
        self.assertEqual(baseline.operating_states, ("IDLE", "RUNNING"))

    def test_rejects_insufficient_or_missing_normal_training_data(self):
        with self.assertRaisesRegex(ValueError, "requires at least"):
            StatisticalBaseline().fit([row(1), row(2)], min_samples=3)
        with self.assertRaisesRegex(ValueError, "no normal-labelled"):
            StatisticalBaseline().fit([row(1, "BEARING_WEAR")])

    def test_rejects_unfitted_unknown_state_and_nonfinite_values(self):
        baseline = StatisticalBaseline()
        with self.assertRaises(RuntimeError):
            baseline.score([row(1)])
        with self.assertRaisesRegex(RuntimeError, "fit the baseline"):
            _ = baseline.metadata
        baseline.fit([row(1), row(1.1), row(0.9), row(1.05), row(0.95)])
        with self.assertRaisesRegex(ValueError, "no fitted baseline"):
            baseline.score([row(1, state="IDLE")])
        with self.assertRaisesRegex(ValueError, "finite"):
            baseline.score([row(float("nan"))])

    def test_threshold_must_be_positive(self):
        with self.assertRaises(ValueError):
            StatisticalBaseline(threshold=0)


if __name__ == "__main__":
    unittest.main()
