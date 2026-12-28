#!/usr/bin/env python3
"""Repeatable MQTT ingestion and concurrent authenticated API load/soak test."""

from __future__ import annotations

import argparse
import concurrent.futures
import json
import math
import os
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
    if not values:
        return None
    ordered = sorted(values)
    return ordered[max(0, math.ceil(quantile * len(ordered)) - 1)]


def get_json(url: str, token: str, timeout: float) -> tuple[int, float, dict | None]:
    request = urllib.request.Request(url, headers={
        "Authorization": f"Bearer {token}", "Accept": "application/json"
    })
    started = time.perf_counter()
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            body = response.read()
            return response.status, (time.perf_counter() - started) * 1000, json.loads(body) if body else {}
    except urllib.error.HTTPError as error:
        return error.code, (time.perf_counter() - started) * 1000, None
    except (urllib.error.URLError, TimeoutError, OSError, json.JSONDecodeError):
        return 0, (time.perf_counter() - started) * 1000, None


def read_counts(api: str, token: str, ids: list[str], timeout: float) -> tuple[dict[str, int], list[int]]:
    counts, statuses = {}, []
    for machine_id in ids:
        path = "/api/v1/machines/" + urllib.parse.quote(machine_id, safe="") + "/telemetry?from=2000-01-01T00%3A00%3A00Z&limit=1"
        status, _, payload = get_json(api + path, token, timeout)
        statuses.append(status)
        counts[machine_id] = int(payload.get("meta", {}).get("total", 0)) if status == 200 and payload else 0
    return counts, statuses


def api_worker(api: str, token: str, ids: list[str], timeout: float,
               interval: float, stop: threading.Event, samples: list[float],
               statuses: list[int], lock: threading.Lock) -> None:
    index = 0
    while not stop.is_set():
        machine_id = ids[index % len(ids)]
        path = "/api/v1/machines/" + urllib.parse.quote(machine_id, safe="") + "/telemetry?limit=20"
        status, latency, _ = get_json(api + path, token, timeout)
        with lock:
            samples.append(latency)
            statuses.append(status)
        index += 1
        stop.wait(interval)


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--api-url", default="http://127.0.0.1:8080")
    parser.add_argument("--operator-api-key", default=os.getenv("OPERATOR_API_KEY", ""))
    parser.add_argument("--mqtt-host", default="127.0.0.1")
    parser.add_argument("--mqtt-port", type=int, default=1883)
    parser.add_argument("--duration-seconds", type=int, default=60)
    parser.add_argument("--interval-seconds", type=float, default=0.25)
    parser.add_argument("--machine-count", type=int, default=5)
    parser.add_argument("--concurrency", type=int, default=4)
    parser.add_argument("--request-interval-seconds", type=float, default=2.0)
    parser.add_argument("--timeout-seconds", type=float, default=5.0)
    parser.add_argument("--output", default="")
    args = parser.parse_args()
    if not args.operator_api_key:
        parser.error("set OPERATOR_API_KEY or pass --operator-api-key")
    if not 1 <= args.duration_seconds <= 86400:
        parser.error("--duration-seconds must be between 1 and 86400")
    if not 0.05 <= args.interval_seconds <= 60:
        parser.error("--interval-seconds must be between 0.05 and 60")
    if not 1 <= args.machine_count <= 100:
        parser.error("--machine-count must be between 1 and 100")
    if not 1 <= args.concurrency <= 128:
        parser.error("--concurrency must be between 1 and 128")
    if not 0.05 <= args.request_interval_seconds <= 60:
        parser.error("--request-interval-seconds must be between 0.05 and 60")
    if not 0.1 <= args.timeout_seconds <= 60:
        parser.error("--timeout-seconds must be between 0.1 and 60")
    if not 1 <= args.mqtt_port <= 65535:
        parser.error("--mqtt-port must be between 1 and 65535")
    return args


def main() -> int:
    args = parse_args()
    api = args.api_url.rstrip("/")
    prefix = "LOAD" + uuid.uuid4().hex[:8].upper()
    ids = [f"{prefix}-{i:03d}" for i in range(1, args.machine_count + 1)]
    ticks = max(1, math.ceil(args.duration_seconds / args.interval_seconds))
    expected = ticks * args.machine_count
    before, baseline_statuses = read_counts(api, args.operator_api_key, ids, args.timeout_seconds)
    if any(status not in (200, 404) for status in baseline_statuses):
        print("Baseline query failed; check API readiness and operator credentials.", file=sys.stderr)
        return 2

    command = [
        sys.executable, "-m", "lapsesense_sim", "--transport", "mqtt",
        "--broker-host", args.mqtt_host, "--broker-port", str(args.mqtt_port),
        "--machine-count", str(args.machine_count), "--machine-id-prefix", prefix,
        "--fault", "normal", "--count", str(ticks), "--interval", str(args.interval_seconds),
        "--seed", "42",
    ]
    stop, lock = threading.Event(), threading.Lock()
    samples: list[float] = []
    statuses: list[int] = []
    started_at, started = datetime.now(timezone.utc).isoformat(), time.perf_counter()
    pool = concurrent.futures.ThreadPoolExecutor(max_workers=args.concurrency)
    workers = [pool.submit(api_worker, api, args.operator_api_key, ids, args.timeout_seconds,
                           args.request_interval_seconds, stop, samples, statuses, lock)
               for _ in range(args.concurrency)]
    result = None
    try:
        result = subprocess.run(command, capture_output=True, text=True, check=False)
    finally:
        stop.set()
        for worker in workers:
            worker.result(timeout=args.timeout_seconds + 2)
        pool.shutdown(wait=True)

    settle_deadline = time.monotonic() + 30
    after, final_statuses = {}, []
    while time.monotonic() < settle_deadline:
        after, final_statuses = read_counts(api, args.operator_api_key, ids, args.timeout_seconds)
        if all(after.get(machine_id, 0) - before.get(machine_id, 0) >= ticks for machine_id in ids):
            break
        time.sleep(1)

    elapsed = time.perf_counter() - started
    persisted = sum(after.values()) - sum(before.values())
    all_statuses = statuses + final_statuses
    report = {
        "schema_version": 1,
        "started_at": started_at,
        "duration_seconds": round(elapsed, 3),
        "scenario": "normal synthetic MQTT fleet with concurrent authenticated telemetry reads",
        "machine_count": args.machine_count,
        "ticks_per_machine": ticks,
        "expected_events": expected,
        "persisted_events": persisted,
        "ingestion_events_per_second": round(persisted / elapsed, 3) if elapsed else 0,
        "api": {
            "concurrency": args.concurrency,
            "request_interval_seconds_per_worker": args.request_interval_seconds,
            "requests": len(all_statuses),
            "successful_requests": sum(code == 200 for code in all_statuses),
            "failed_requests": sum(code != 200 for code in all_statuses),
            "latency_ms": {
                "p50": percentile(samples, 0.50),
                "p95": percentile(samples, 0.95),
                "p99": percentile(samples, 0.99),
                "max": max(samples) if samples else None,
            },
            "status_counts": {str(code): all_statuses.count(code) for code in sorted(set(all_statuses))},
        },
        "machine_event_counts": after,
        "simulator_exit_code": result.returncode if result else None,
    }
    rendered = json.dumps(report, indent=2)
    print(rendered)
    if args.output:
        os.makedirs(os.path.dirname(os.path.abspath(args.output)), exist_ok=True)
        with open(args.output, "w", encoding="utf-8") as output:
            output.write(rendered + "\n")
    if result and result.returncode:
        print(result.stderr[-4000:], file=sys.stderr)
        return result.returncode
    if persisted != expected or any(code != 200 for code in all_statuses):
        print("Load test failed: event count mismatch or an API request failed.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
