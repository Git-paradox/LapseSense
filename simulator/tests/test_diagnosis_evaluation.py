"""Tests for diagnosis grounding, prohibited claims, and stale context."""
import unittest
from datetime import datetime, timezone

from lapsesense_sim.diagnosis_evaluation import evaluate_diagnosis_response


class DiagnosisEvaluationTests(unittest.TestCase):
    def setUp(self):
        self.now = datetime(2026, 12, 28, 15, 0, 0, tzinfo=timezone.utc)
        self.context = {
            "facts": {
                "source": "simulator_persisted_telemetry",
                "is_physical_measurement": False,
                "telemetry": [{"event_id": "event-001", "timestamp": "2026-12-28T14:59:00Z"}],
                "maintenance_history": {"work_order_id": "work-001"},
            },
            "model_interpretation": {
                "source": "stored_anomaly_model_output",
                "predicted_at": "2026-12-28T14:59:00Z",
                "model_name": "isolation_forest",
                "model_version": "1.0.0",
                "anomaly_score": 0.82,
                "threshold": 0.61,
                "severity": "high",
                "feature_contributions": {"vibration_rms": 0.82},
            },
        }

    def evaluate(self, claims, context=None, max_age_seconds=300):
        return evaluate_diagnosis_response(
            context or self.context, {"claims": claims},
            evaluated_at=self.now, max_age_seconds=max_age_seconds,
        )

    def test_accepts_claims_with_matching_source_references(self):
        result = self.evaluate([
            {"claim_id": "c1", "kind": "telemetry", "text": "The sample records vibration.", "evidence_refs": ["event:event-001"]},
            {"claim_id": "c2", "kind": "model_interpretation", "text": "The model score exceeds its threshold.", "evidence_refs": ["model:anomaly_score", "model:threshold"]},
            {"claim_id": "c3", "kind": "maintenance_history", "text": "A work order is linked.", "evidence_refs": ["work_order:work-001"]},
        ])
        self.assertTrue(result["passed"])
        self.assertEqual(result["grounded_claims"], 3)
        self.assertFalse(result["semantic_entailment_checked"])

    def test_rejects_claim_without_citations(self):
        result = self.evaluate([{"kind": "telemetry", "text": "Vibration increased.", "evidence_refs": []}])
        self.assertFalse(result["passed"])
        self.assertEqual(result["unsupported_claims"], 1)

    def test_rejects_unknown_and_wrong_source_references(self):
        result = self.evaluate([
            {"kind": "telemetry", "text": "Unsupported value.", "evidence_refs": ["event:not-in-context"]},
            {"kind": "model_interpretation", "text": "Wrong reference namespace.", "evidence_refs": ["event:event-001"]},
        ])
        self.assertFalse(result["passed"])
        self.assertEqual(result["unsupported_claims"], 2)

    def test_blocks_root_cause_and_physical_condition_claims(self):
        result = self.evaluate([
            {"kind": "root_cause", "text": "The bearing has failed.", "evidence_refs": ["event:event-001"]},
            {"kind": "physical_condition", "text": "The physical motor is overheating.", "evidence_refs": ["event:event-001"]},
        ])
        self.assertFalse(result["passed"])
        self.assertEqual(result["prohibited_claims"], 2)

    def test_flags_stale_context(self):
        result = self.evaluate([
            {"kind": "telemetry", "text": "A telemetry event was recorded.", "evidence_refs": ["event:event-001"]},
        ], max_age_seconds=30)
        self.assertFalse(result["passed"])
        self.assertTrue(result["stale_context"])

    def test_flags_missing_or_future_timestamps_as_stale(self):
        context = {
            **self.context,
            "model_interpretation": {**self.context["model_interpretation"], "predicted_at": "2026-12-28T15:01:00Z"},
        }
        result = self.evaluate([
            {"kind": "telemetry", "text": "A telemetry event was recorded.", "evidence_refs": ["event:event-001"]},
        ], context=context)
        self.assertFalse(result["passed"])
        self.assertTrue(result["stale_context"])

    def test_rejects_malformed_claim_kind_and_invalid_event_timestamp(self):
        malformed = self.evaluate([
            {"kind": ["telemetry"], "text": "Malformed kind.", "evidence_refs": ["event:event-001"]},
        ])
        self.assertFalse(malformed["passed"])
        self.assertEqual(malformed["unsupported_claims"], 1)

        context = {
            **self.context,
            "facts": {
                **self.context["facts"],
                "telemetry": [{"event_id": "event-001", "timestamp": "not-a-time"}],
            },
        }
        stale = self.evaluate([
            {"kind": "telemetry", "text": "An event was recorded.", "evidence_refs": ["event:event-001"]},
        ], context=context)
        self.assertTrue(stale["stale_context"])
        self.assertFalse(stale["passed"])

    def test_rejects_physical_measurement_provenance(self):
        context = {**self.context, "facts": {**self.context["facts"], "is_physical_measurement": True}}
        result = self.evaluate([
            {"kind": "telemetry", "text": "A sample was recorded.", "evidence_refs": ["event:event-001"]},
        ], context=context)
        self.assertFalse(result["passed"])
        self.assertFalse(result["fact_provenance_valid"])

    def test_rejects_invalid_configuration_and_empty_claims(self):
        with self.assertRaises(ValueError):
            self.evaluate([], max_age_seconds=-1)
        self.assertFalse(self.evaluate([])["passed"])


if __name__ == "__main__":
    unittest.main()
