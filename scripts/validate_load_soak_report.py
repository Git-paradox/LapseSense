#!/usr/bin/env python3
"""Validate a LapseSense load/soak JSON report and print a concise result."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path


def validate_report(report: object) -> list[str]:
    errors: list[str] = []
    if not isinstance(report, dict):
        return ["report root must be a JSON object"]

    required = {
        "schema_version", "started_at", "duration_seconds", "scenario",
        "machine_count", "ticks_per_machine", "expected_events",
        "persisted_events", "ingestion_events_per_second",
        "api", "machine_event_counts", "simulator_exit_code",
    }
    missing = sorted(required - report.keys())
    if missing:
        return [f"missing required fields: {', '.join(missing)}"]

    if report["schema_version"] != 1:
        errors.append("schema_version must be 1")
    for field in ("duration_seconds", "ingestion_events_per_second"):
        if not isinstance(report[field], (int, float)) or isinstance(report[field], bool) or report[field] < 0:
            errors.append(f"{field} must be a non-negative number")
    for field in ("machine_count", "ticks_per_machine", "expected_events", "persisted_events"):
        if not isinstance(report[field], int) or isinstance(report[field], bool) or report[field] < 0:
            errors.append(f"{field} must be a non-negative integer")

    api = report["api"]
    if not isinstance(api, dict):
        errors.append("api must be an object")
    else:
        for field in ("requests", "successful_requests", "failed_requests"):
            if not isinstance(api.get(field), int) or isinstance(api.get(field), bool) or api[field] < 0:
                errors.append(f"api.{field} must be a non-negative integer")
        statuses = api.get("status_counts")
        if not isinstance(statuses, dict) or any(
            not str(code).isdigit() or not isinstance(count, int) or isinstance(count, bool) or count < 0
            for code, count in statuses.items()
        ):
            errors.append("api.status_counts must map numeric status codes to non-negative integers")
        elif isinstance(api.get("requests"), int) and sum(statuses.values()) != api["requests"]:
            errors.append("api.status_counts total must equal api.requests")
        if all(isinstance(api.get(key), int) and not isinstance(api.get(key), bool)
               for key in ("requests", "successful_requests", "failed_requests")):
            if api["successful_requests"] + api["failed_requests"] != api["requests"]:
                errors.append("successful_requests + failed_requests must equal requests")
        latency = api.get("latency_ms")
        if not isinstance(latency, dict) or any(
            latency.get(key) is not None and (
                not isinstance(latency[key], (int, float)) or isinstance(latency[key], bool) or latency[key] < 0
            ) for key in ("p50", "p95", "p99", "max")
        ):
            errors.append("api.latency_ms must contain non-negative numeric percentiles or null")

    machine_counts = report["machine_event_counts"]
    if not isinstance(machine_counts, dict) or any(
        not isinstance(value, int) or isinstance(value, bool) or value < 0
        for value in machine_counts.values()
    ):
        errors.append("machine_event_counts must map machine IDs to non-negative integer counts")

    if not errors:
        if report["expected_events"] != report["machine_count"] * report["ticks_per_machine"]:
            errors.append("expected_events does not match machine_count × ticks_per_machine")
        if report["persisted_events"] != sum(machine_counts.values()):
            errors.append("persisted_events does not equal the sum of machine_event_counts")
        if report["persisted_events"] != report["expected_events"]:
            errors.append("persisted event count does not match expected event count")
        if api["failed_requests"] != 0:
            errors.append("one or more API requests failed")
        if report["simulator_exit_code"] != 0:
            errors.append("simulator_exit_code must be 0")
    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("report", type=Path, help="JSON report produced by run_load_soak_test.py")
    args = parser.parse_args()
    try:
        report = json.loads(args.report.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        print(f"Invalid report file: {error}", file=sys.stderr)
        return 2

    errors = validate_report(report)
    if errors:
        print("FAIL: load/soak report did not pass validation")
        for error in errors:
            print(f"- {error}")
        return 1

    api = report["api"]
    latency = api["latency_ms"]
    print("PASS: load/soak report is structurally valid and meets acceptance checks")
    print(f"Events: {report['persisted_events']}/{report['expected_events']} | "
          f"duration: {report['duration_seconds']}s | "
          f"ingestion: {report['ingestion_events_per_second']} events/s")
    print(f"API: {api['successful_requests']}/{api['requests']} successful | "
          f"latency p50/p95/p99: {latency['p50']}/{latency['p95']}/{latency['p99']} ms")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
