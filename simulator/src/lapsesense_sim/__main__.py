"""Command-line entry point for the LapseSense simulator."""

import argparse
import json
import sys
import time

from .machine import VirtualMachine
from .publisher import telemetry_topic


def build_parser():
    parser = argparse.ArgumentParser(
        description="LapseSense virtual industrial machine simulator"
    )
    parser.add_argument("--machine-id", default="MACHINE-001")
    parser.add_argument(
        "--fault",
        choices=["normal", "bearing_wear", "overheating"],
        default="normal",
    )
    parser.add_argument(
        "--count", type=int, default=0,
        help="Number of readings; 0 runs continuously",
    )
    parser.add_argument("--interval", type=float, default=1.0)
    parser.add_argument("--seed", type=int, default=None)
    parser.add_argument(
        "--transport",
        choices=["stdout", "mqtt"],
        default="stdout",
        help="Where telemetry is sent (default: stdout)",
    )
    parser.add_argument("--broker-host", default="127.0.0.1")
    parser.add_argument("--broker-port", type=int, default=1883)
    parser.add_argument(
        "--topic",
        default=None,
        help="Override the machine-specific MQTT topic",
    )
    parser.add_argument("--client-id", default="lapsesense-simulator")
    parser.add_argument("--qos", type=int, choices=[0, 1, 2], default=1)
    return parser


def main():
    parser = build_parser()
    args = parser.parse_args()

    if args.count < 0:
        parser.error("--count must be non-negative")
    if args.interval <= 0:
        parser.error("--interval must be positive")
    if not 1 <= args.broker_port <= 65535:
        parser.error("--broker-port must be between 1 and 65535")

    try:
        topic = args.topic or telemetry_topic(args.machine_id)
    except ValueError as exc:
        parser.error(str(exc))

    machine = VirtualMachine(
        machine_id=args.machine_id,
        fault=args.fault,
        seed=args.seed,
    )

    publisher = None
    if args.transport == "mqtt":
        from .publisher import MQTTTelemetryPublisher

        try:
            publisher = MQTTTelemetryPublisher(
                host=args.broker_host,
                port=args.broker_port,
                topic=topic,
                client_id=args.client_id,
                qos=args.qos,
            )
        except Exception as exc:
            print(f"Could not connect to MQTT broker: {exc}", file=sys.stderr)
            return 1

    generated = 0
    try:
        while args.count == 0 or generated < args.count:
            reading = machine.update()

            if publisher is None:
                print(json.dumps(reading), flush=True)
            else:
                publisher.publish(reading)
                print(
                    f"Published {reading['machine_id']} "
                    f"sequence={reading['sequence']} event_id={reading['event_id']} "
                    f"to {topic}",
                    flush=True,
                )

            generated += 1
            if args.count == 0 or generated < args.count:
                time.sleep(args.interval)
    except KeyboardInterrupt:
        pass
    finally:
        if publisher is not None:
            publisher.close()

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
