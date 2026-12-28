"""Tests for run-grouped splits and optional Isolation Forest."""

import unittest

from lapsesense_sim.modeling import IsolationForestDetector, split_by_run


def row(run, value, fault=""):
    return {
        "run_id": run,
        "machine_id": f"M-{run}",
        "fault": fault,
        "temperature_c_mean": value,
        "temperature_c_variance": 1.0,
        "temperature_c_rms": value,
        "temperature_c_trend": 0.1,
        "vibration_mm_s_mean": 2.0,
        "vibration_mm_s_variance": 0.5,
        "vibration_mm_s_rms": 2.1,
        "vibration_mm_s_trend": 0.01,
        "rpm_mean": 1000.0,
        "rpm_variance": 4.0,
        "rpm_rms": 1000.1,
        "rpm_trend": 0.0,
        "load_percent_mean": 50.0,
        "load_percent_variance": 2.0,
        "load_percent_rms": 50.1,
        "load_percent_trend": 0.0,
    }


class RunSplitTests(unittest.TestCase):
    def test_splits_are_deterministic_and_never_share_runs(self):
        rows = [row(f"R{i}", float(i)) for i in range(10) for _ in range(3)]
        first = split_by_run(rows, seed=17)
        second = split_by_run(rows, seed=17)
        self.assertEqual(first, second)
        run_sets = [{item["run_id"] for item in first[name]} for name in first]
        self.assertFalse(run_sets[0] & run_sets[1])
        self.assertFalse(run_sets[0] & run_sets[2])
        self.assertFalse(run_sets[1] & run_sets[2])
        self.assertEqual(sum(map(len, first.values())), len(rows))

    def test_rejects_bad_fractions_and_too_few_runs(self):
        with self.assertRaises(ValueError):
            split_by_run([row("R1", 1), row("R2", 2)], seed=1)
        with self.assertRaises(ValueError):
            split_by_run([row(f"R{i}", i) for i in range(3)], 0.5, 0.2, 0.2)


class IsolationForestTests(unittest.TestCase):
    def test_requires_normal_training_and_fit_before_score(self):
        detector = IsolationForestDetector(n_estimators=20)
        with self.assertRaises(RuntimeError):
            detector.score([row("TEST", 1)])
        with self.assertRaisesRegex(RuntimeError, "fit the detector"):
            _ = detector.metadata
        with self.assertRaisesRegex(ValueError, "two normal"):
            detector.fit([row("R1", 100, "OVERHEATING")])

    def test_fit_score_and_preserve_fault_as_label(self):
        try:
            import sklearn  # noqa: F401
        except ImportError:
            self.skipTest("scikit-learn optional extra is not installed")

        training = [row(f"R{i}", 10 + (i % 5) * 0.01) for i in range(30)]
        # This extreme labelled example must not affect fitting.
        training.append(row("FAULT-RUN", 1000, "OVERHEATING"))
        detector = IsolationForestDetector(random_state=4, n_estimators=50).fit(training)
        results = detector.score([
            row("HELD-OUT", 10.02),
            row("HELD-OUT-FAULT", 1000, "OVERHEATING"),
        ])
        self.assertEqual(len(results), 2)
        self.assertTrue(all(item["model"] == "isolation_forest" for item in results))
        self.assertTrue(all(item["model_version"] == "1.0.0" for item in results))
        metadata = detector.metadata
        self.assertEqual(metadata["model_name"], "isolation_forest")
        self.assertEqual(metadata["training_samples"], 30)
        self.assertEqual(metadata["parameters"]["n_estimators"], 50)
        self.assertTrue(metadata["trained_at"].endswith("+00:00"))
        self.assertEqual(results[0]["model_metadata"], metadata)
        metadata["features"].append("tampered")
        self.assertNotIn("tampered", detector.metadata["features"])
        self.assertEqual(results[1]["fault"], "OVERHEATING")
        self.assertIn("temperature_c_mean", results[1]["feature_contributions"])
        self.assertIn(results[1]["top_feature"], results[1]["feature_contributions"])
        self.assertEqual(
            abs(results[1]["top_feature_contribution"]),
            max(abs(value) for value in results[1]["feature_contributions"].values()),
        )
        self.assertGreater(abs(results[1]["top_feature_contribution"]), 0)
        self.assertGreater(results[1]["anomaly_score"], results[0]["anomaly_score"])

    def test_validates_configuration_and_nonfinite_features(self):
        with self.assertRaises(ValueError):
            IsolationForestDetector(contamination=0.8)
        with self.assertRaises(ValueError):
            IsolationForestDetector(n_estimators=0)
        with self.assertRaises(ValueError):
            IsolationForestDetector().fit([row("R1", float("nan")), row("R2", 1)])


if __name__ == "__main__":
    unittest.main()
