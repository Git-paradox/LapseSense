import json
import tempfile
import unittest
from pathlib import Path

from scripts.validate_load_soak_report import validate_report


def sample_report():
    return {
        "schema_version": 1,
        "started_at": "2026-12-30T00:00:00+00:00",
        "duration_seconds": 10.0,
        "scenario": "synthetic test",
        "machine_count": 2,
        "ticks_per_machine": 5,
        "expected_events": 10,
        "persisted_events": 10,
        "ingestion_events_per_second": 1.0,
        "api": {
            "requests": 4,
            "successful_requests": 4,
            "failed_requests": 0,
            "status_counts": {"200": 4},
            "latency_ms": {"p50": 1.0, "p95": 2.0, "p99": 2.0, "max": 2.0},
        },
        "machine_event_counts": {"LOAD-A": 5, "LOAD-B": 5},
        "simulator_exit_code": 0,
    }


class LoadSoakReportValidationTest(unittest.TestCase):
    def test_accepts_complete_passing_report(self):
        self.assertEqual(validate_report(sample_report()), [])

    def test_rejects_missing_fields(self):
        report = sample_report()
        del report["started_at"]
        self.assertIn("missing required fields: started_at", validate_report(report))

    def test_rejects_event_count_mismatch(self):
        report = sample_report()
        report["persisted_events"] = 9
        self.assertIn("persisted event count does not match expected event count",
                      validate_report(report))

    def test_rejects_inconsistent_status_totals(self):
        report = sample_report()
        report["api"]["status_counts"] = {"200": 3}
        self.assertIn("api.status_counts total must equal api.requests",
                      validate_report(report))

    def test_rejects_failed_api_requests(self):
        report = sample_report()
        report["api"]["failed_requests"] = 1
        report["api"]["successful_requests"] = 3
        report["api"]["status_counts"] = {"200": 3, "429": 1}
        self.assertIn("one or more API requests failed", validate_report(report))

    def test_rejects_non_object_root(self):
        self.assertEqual(validate_report([]), ["report root must be a JSON object"])


if __name__ == "__main__":
    unittest.main()
