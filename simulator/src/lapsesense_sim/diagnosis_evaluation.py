"""Structural grounding and freshness checks for candidate diagnosis responses.

This evaluator verifies provenance and citation discipline. It does not claim to
understand natural-language entailment or prove that a cited source supports
the exact wording of a claim.
"""
from __future__ import annotations

import math
from datetime import datetime, timezone
from typing import Mapping, Any

SUPPORTED_KINDS = {
    "telemetry": "event:",
    "model_interpretation": "model:",
    "maintenance_history": "work_order:",
}
PROHIBITED_KINDS = {"root_cause", "physical_measurement", "physical_condition"}


def _timestamp(value: object) -> datetime | None:
    if not isinstance(value, str) or not value.strip():
        return None
    try:
        parsed = datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError:
        return None
    if parsed.tzinfo is None:
        return None
    return parsed.astimezone(timezone.utc)


def _available_evidence(context: Mapping[str, Any]) -> set[str]:
    facts = context.get("facts")
    interpretation = context.get("model_interpretation")
    if not isinstance(facts, Mapping) or not isinstance(interpretation, Mapping):
        return set()
    refs: set[str] = set()
    telemetry = facts.get("telemetry")
    if isinstance(telemetry, list):
        for event in telemetry:
            if isinstance(event, Mapping) and isinstance(event.get("event_id"), str):
                refs.add("event:" + event["event_id"])
    for field in (
        "model_name", "model_version", "predicted_at", "anomaly_score",
        "threshold", "severity", "top_feature", "top_feature_contribution",
    ):
        if interpretation.get(field) is not None:
            refs.add("model:" + field)
    contributions = interpretation.get("feature_contributions")
    if isinstance(contributions, Mapping):
        for name in contributions:
            refs.add("model:feature_contributions:" + str(name))
    maintenance = facts.get("maintenance_history")
    if isinstance(maintenance, Mapping) and isinstance(maintenance.get("work_order_id"), str):
        refs.add("work_order:" + maintenance["work_order_id"])
    return refs


def evaluate_diagnosis_response(
    context: Mapping[str, Any],
    response: Mapping[str, Any],
    *,
    evaluated_at: datetime,
    max_age_seconds: float = 300.0,
) -> dict[str, Any]:
    """Evaluate claim citations, prohibited claims, provenance, and freshness.

    Each response claim must contain text, kind, and evidence_refs.
    References use event:<event_id>, model:<field>, or work_order:<work_order_id>.
    """
    if not math.isfinite(max_age_seconds) or max_age_seconds < 0:
        raise ValueError("max_age_seconds must be finite and non-negative")
    if evaluated_at.tzinfo is None:
        raise ValueError("evaluated_at must include a timezone")
    now = evaluated_at.astimezone(timezone.utc)
    facts = context.get("facts")
    interpretation = context.get("model_interpretation")
    if not isinstance(facts, Mapping) or not isinstance(interpretation, Mapping):
        raise ValueError("context must contain facts and model_interpretation objects")

    telemetry = facts.get("telemetry")
    timestamps: list[datetime] = []
    telemetry_count = len(telemetry) if isinstance(telemetry, list) else 0
    invalid_telemetry_timestamps = 0
    if isinstance(telemetry, list):
        for event in telemetry:
            parsed = _timestamp(event.get("timestamp")) if isinstance(event, Mapping) else None
            if parsed is None:
                invalid_telemetry_timestamps += 1
            else:
                timestamps.append(parsed)
    predicted_at = _timestamp(interpretation.get("predicted_at"))
    freshness_points = timestamps + ([predicted_at] if predicted_at else [])
    freshness_valid = (
        telemetry_count > 0
        and invalid_telemetry_timestamps == 0
        and len(timestamps) == telemetry_count
        and predicted_at is not None
    )
    if freshness_valid and any(point > now for point in timestamps + [predicted_at]):
        freshness_valid = False
    context_age = None
    if freshness_valid:
        context_age = (now - min(freshness_points)).total_seconds()
        freshness_valid = context_age >= 0
    stale = not freshness_valid or context_age is None or context_age > max_age_seconds

    claims = response.get("claims")
    if not isinstance(claims, list):
        raise ValueError("response.claims must be a list")
    available = _available_evidence(context)
    grounded = unsupported = prohibited = 0
    issues: list[dict[str, Any]] = []
    for index, claim in enumerate(claims):
        claim_id = str(claim.get("claim_id", index + 1)) if isinstance(claim, Mapping) else str(index + 1)
        if not isinstance(claim, Mapping):
            unsupported += 1
            issues.append({"claim_id": claim_id, "code": "invalid_claim", "detail": "claim must be an object"})
            continue
        claim_text = claim.get("text")
        kind = claim.get("kind")
        refs = claim.get("evidence_refs")
        if not isinstance(claim_text, str) or not claim_text.strip():
            unsupported += 1
            issues.append({"claim_id": claim_id, "code": "empty_claim", "detail": "claim text is required"})
            continue
        if isinstance(kind, str) and kind in PROHIBITED_KINDS:
            prohibited += 1
            issues.append({"claim_id": claim_id, "code": "prohibited_claim_kind", "detail": str(kind)})
            continue
        prefix = SUPPORTED_KINDS.get(kind) if isinstance(kind, str) else None
        if prefix is None or not isinstance(refs, list) or not refs:
            unsupported += 1
            issues.append({"claim_id": claim_id, "code": "missing_or_unsupported_evidence", "detail": "claim kind and at least one evidence reference are required"})
            continue
        invalid_refs = [
            ref for ref in refs
            if not isinstance(ref, str) or not ref.startswith(prefix) or ref not in available
        ]
        if invalid_refs:
            unsupported += 1
            issues.append({"claim_id": claim_id, "code": "unknown_or_mismatched_evidence", "detail": invalid_refs})
            continue
        grounded += 1

    provenance_valid = (
        facts.get("source") == "simulator_persisted_telemetry"
        and facts.get("is_physical_measurement") is False
    )
    if not provenance_valid:
        issues.append({"code": "invalid_fact_provenance", "detail": "facts must be labelled as simulator telemetry, not physical measurements"})
    passed = (
        len(claims) > 0 and grounded == len(claims) and unsupported == 0
        and prohibited == 0 and not stale and provenance_valid
    )
    return {
        "evaluation_version": "1.0.0",
        "passed": passed,
        "claims": len(claims),
        "grounded_claims": grounded,
        "unsupported_claims": unsupported,
        "prohibited_claims": prohibited,
        "stale_context": stale,
        "context_age_seconds": context_age,
        "max_age_seconds": max_age_seconds,
        "fact_provenance_valid": provenance_valid,
        "semantic_entailment_checked": False,
        "issues": issues,
    }
