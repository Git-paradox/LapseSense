#!/usr/bin/env python3
"""Run a repeatable MQTT ingestion + concurrent HTTP read load/soak test."""

from __future__ import annotations

import argparse
import concurrent.futures
import json
import math
import os
import statistics
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from datetime import datetime, timezone


def percentile(values: list[float], quantile: float) -> float | None:
    """Return a nearest-rank percentile, or None when no samples exist."""
    if not values:
        return None
    ordered = sorted(values)
    index = max(0, math.ceil(quantile * len(ordered)) - 1)
    return ordered[index]


def request_json(url: str, token: str, timeout: float) -> tuple[int, float, dict | None]:
    request = urllib.request.Request(
        url,
        headers={"Authorization": f"Bearer {token}", "Accept": "application/json"},
    )
    started = time.perf_counter()
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            body = response.read()
            elapsed = (time.perf_counter() - started) * 1000
            return response.status, elapsed, json.loads(body) if body else {}
    except urllib.error.HTTPError as error:
        elapsed = (time.perf_counter() - started) * 1000
        return error.code, elapsed, None
    except (urllib.error.URLError, TimeoutError, OSError, json.JSONDecodeError):
        elapsed = (time.perf_counter() - started) * 1000
        return 0, elapsed, None


def api_worker(
    api_url: str,
    token: str,
    machine_ids: list[str],
    timeout: float,
    stop: threading.Event,
    samples: list[float],
    statuses: list[int],
    lock: threading.Lock,
) -> None:
    """Exercise inventory and telemetry read paths until the publisher exits."""
    index = 0
    while not stop.is_set():
        path = "/api/v1/machines?limit=50"
        if machine_ids:
            machine_id = machine_ids[index % len(machine_ids)]
            path = f"/api/v1/machines/{urllib.parse.quote(machine_id, safe='')}/telemetry?limit=20"
        status, elapsed, _ = request_json(api_url + path, token, timeout)
        with lock:
            samples.append(elapsed)
            statuses.append(status)
        index += 1


def read_machine_counts(
    api_url: str, token: str, machine_ids: list[str], timeout: float
) -> tuple[dict[str, int], list[int]]:
    counts: dict[str, int] = {}
    statuses: list[int] = []
    for machine_id in machine_ids:
        url = (
            api_url
            + "/api/v1/machines/"
            + urllib.parse.quote(machine_id, safe="")
            + "/telemetry?limit=1"
        )
        status, _, payload = request_json(url, token, timeout)
        statuses.append(status)
        if status != 200 or payload is None:
            counts[machine_id] = 0
            continue
        meta = payload.get("meta", {})
        counts[machine_id] = int(meta.get("total", 0))
    return counts, statuses


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Publish a synthetic MQTT fleet while applying concurrent authenticated API reads."
    )
    parser.add_argument("--api-url", default="http://127.0.0.1:8080")
    parser.add_argument("--operator-api-key", default=os.getenv("OPERATOR_API_KEY", ""))
    parser.add_argument("--mqtt-host", default="127.0.0.1")
    parser.add_argument("--mqtt-port", type=int, default=1883)
    parser.add_argument("--duration-seconds", type=int, default=60,
                        help="Target wall-clock duration; actual duration follows simulator ticks.")
    parser.add_argument("--interval-seconds", type=float, default=0.25,
                        help="Simulator tick interval per machine.")
    parser.add_argument("--machine-count", type=int, default=5)
    parser.add_argument("--concurrency", type=int, default=8,
                        help="Concurrent HTTP read workers.")
    parser.add_argument("--timeout-seconds", type=float, default=5.0)
    parser.add_argument("--output", default="",
                        help="Optional JSON report path.")
    args = parser.parse_args()
    if not args.operator_api_key:
        parser.error("set OPERATOR_API_KEY or pass --operator-api-key")
    if args.duration_seconds < 1 or args.duration_seconds > 86400:
        parser.error("--duration-seconds must be between 1 and 86400")
    if not 0.05 <= args.interval_seconds <= 60:
        parser.error("--interval-seconds must be between 0.05 and 60")
    if not 1 <= args.machine_count <= 100:
        parser.error("--machine-count must be between 1 and 100")
    if not 1 <= args.concurrency <= 128:
        parser.error("--concurrency must be between 1 and 128")
    if not 0.1 <= args.timeout_seconds <= 60:
        parser.error("--timeout-seconds must be between 0.1 and 60")
    if not 1 <= args.mqtt_port <= 65535:
        parser.error("--mqtt-port must be between 1 and 65535")
    return args


def main() -> int:
    args = parse_args()
    prefix = "LOAD" + uuid.uuid4().hex[:8].upper()
    machine_ids = [f"{prefix}-{index:03d}" for index in range(1, args.machine_count + 1)]
    ticks = max(1, math.ceil(args.duration_seconds / args.interval_seconds))
    expected_events = ticks * args.machine_count
    api_url = args.api_url.rstrip("/")
    stop = threading.Event()
    lock = threading.Lock()
    samples: list[float] = []
    statuses: list[int] = []
    started_at = datetime.now(timezone.utc).isoformat()
    started = time.perf_counter()

    before_counts, before_statuses = read_machine_counts(
        api_url, args.operator_api_key, machine_ids, args.timeout_seconds
    )
    if any(status not in (200, 404) for status in before_statuses):
        print("Could not query baseline telemetry counts; check API URL, readiness, and operator key.", file=sys.stderr)
        return 2

    simulator_command = [
        sys.executable, "-m", "lapsesense_sim",
        "--transport", "mqtt",
        "--broker-host", args.mqtt_host,
        "--broker-port", str(args.mqtt_port),
        "--machine-count", str(args.machine_count),
        "--machine-id-prefix", prefix,
        "--fault", "normal",
        "--count", str(ticks),
        "--interval", str(args.interval_seconds),
        "--seed", "42",
    ]

    pool = concurrent.futures.ThreadPoolExecutor(max_workers=args.concurrency)
    workers = [
        pool.submit(api_worker, api_url, args.operator_api_key, machine_ids,
                    args.timeout_seconds, stop, samples, statuses, lock)
        for _ in range(args.concurrency)
    ]
    simulator_result: subprocess.CompletedProcess[str] | None = None
    try:
        simulator_result = subprocess.run(
            simulator_command, check=False, capture_output=True, text=True
        )
    finally:
        stop.set()
        for worker in workers:
            worker.result(timeout=args.timeout_seconds + 2)
        pool.shutdown(wait=True)

    elapsed = time.perf_counter() - started
    after_counts, after_statuses = read_machine_counts(
        api_url, args.operator_api_key, machine_ids, args.timeout_seconds
    )
    persisted_events = sum(after_counts.values()) - sum(before_counts.values())
    all_statuses = statuses + after_statuses
    successful_requests = sum(status == 200 for status in all_statuses)
    failed_requests = len(all_statuses) - successful_requests
    report = {
        "schema_version": 1,
        "started_at": started_at,
        "duration_seconds": round(elapsed, 3),
        "scenario": "normal synthetic fleet over MQTT with concurrent authenticated API reads",
        "machine_count": args.machine_count,
        "ticks_per_machine": ticks,
        "expected_events": expected_events,
        "persisted_events": persisted_events,
        "ingestion_events_per_second": round(persisted_events / elapsed, 3) if elapsed else 0,
        "api": {
            "concurrency": args.concurrency,
            "requests": len(all_statuses),
            "successful_requests": successful_requests,
            "failed_requests": failed_requests,
            "latency_ms": {
                "p50": percentile(samples, 0.50),
                "p95": percentile(samples, 0.95),
                "p99": percentile(samples, 0.99),
                "max": max(samples) if samples else None,
            },
            "status_counts": {str(code): all_statuses.count(code) for code in sorted(set(all_statuses))},
        },
        "machine_event_counts": after_counts,
        "simulator_exit_code": simulator_result.returncode if simulator_result else None,
    }
    rendered = json.dumps(report, indent=2)
    print(rendered)
    if args.output:
        with open(args.output, "w", encoding="utf-8") as output:
            output.write(rendered + "\n")
    if simulator_result and simulator_result.returncode != 0:
        print(simulator_result.stderr[-4000:], file=sys.stderr)
        return simulator_result.returncode
    if persisted_events != expected_events or failed_requests:
        print("Load test failed: event count mismatch or one or more API requests failed.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
