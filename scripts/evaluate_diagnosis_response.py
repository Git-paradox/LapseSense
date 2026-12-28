"""Evaluate a candidate diagnosis response against its source context.

Input JSON shape:
{
  "context": { ... diagnosis-context API response data ... },
  "response": { "claims": [ ... ] },
  "evaluated_at": "2026-12-28T15:00:00Z",
  "max_age_seconds": 300
}
"""
import argparse
import json
from datetime import datetime, timezone
from pathlib import Path

from lapsesense_sim.diagnosis_evaluation import evaluate_diagnosis_response


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path, help="JSON file containing context and candidate response")
    parser.add_argument("--output", type=Path, help="optional JSON report path")
    args = parser.parse_args()

    document = json.loads(args.input.read_text(encoding="utf-8"))
    evaluated_at = document.get("evaluated_at")
    if evaluated_at:
        instant = datetime.fromisoformat(str(evaluated_at).replace("Z", "+00:00"))
    else:
        instant = datetime.now(timezone.utc)
    report = evaluate_diagnosis_response(
        document["context"],
        document["response"],
        evaluated_at=instant,
        max_age_seconds=float(document.get("max_age_seconds", 300)),
    )
    rendered = json.dumps(report, indent=2, sort_keys=True) + "\n"
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(rendered, encoding="utf-8")
    print(rendered, end="")
    if not report["passed"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
