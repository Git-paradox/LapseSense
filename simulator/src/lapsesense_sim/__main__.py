"""Command-line entry point for the LapseSense simulator."""

import argparse
import json
import sys
import time

from .dataset import export_labelled_dataset
from .factory import MachineProfile
from .machine import VirtualMachine
from .publisher import telemetry_topic


def build_parser():
    parser = argparse.ArgumentParser(
        description="LapseSense virtual industrial machine simulator"
    )
    parser.add_argument("--machine-id", default="MACHINE-001")
    parser.add_argument(
        "--machine-count",
        type=int,
        default=1,
        help="Number of virtual machines to simulate (default: 1)",
    )
    parser.add_argument(
        "--machine-id-prefix",
        default="MACHINE",
        help="Prefix used for generated fleet IDs, e.g. MACHINE-001",
    )
    parser.add_argument(
        "--fault",
        choices=["normal", "bearing_wear", "overheating"],
        default="normal",
    )
    parser.add_argument(
        "--count", type=int, default=0,
        help="Telemetry events per machine; 0 runs continuously (dataset mode requires a positive value)",
    )
    parser.add_argument("--interval", type=float, default=1.0)
    parser.add_argument(
        "--speed", type=float, default=1.0,
        help="Simulation speed multiplier; 2.0 runs twice as fast (default: 1.0)",
    )
    parser.add_argument(
        "--replay", action="store_true",
        help="Use deterministic run/event IDs and timestamps for repeatable output",
    )
    parser.add_argument(
        "--dataset-csv",
        default=None,
        metavar="PATH",
        help="Export a deterministic labelled CSV dataset instead of streaming telemetry",
    )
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
        help="Override the MQTT topic (single-machine runs only)",
    )
    parser.add_argument("--client-id", default="lapsesense-simulator")
    parser.add_argument("--qos", type=int, choices=[0, 1, 2], default=1)
    return parser


def create_machines(args):
    """Build a deterministic fleet with independent machine state and run IDs."""
    if args.machine_count < 1 or args.machine_count > 100:
        raise ValueError("--machine-count must be between 1 and 100")
    if args.machine_count == 1:
        machine_ids = [args.machine_id]
    else:
        if not args.machine_id_prefix or not args.machine_id_prefix.strip():
            raise ValueError("--machine-id-prefix must be non-empty")
        machine_ids = [
            f"{args.machine_id_prefix}-{index:03d}"
            for index in range(1, args.machine_count + 1)
        ]

    machines = []
    for index, machine_id in enumerate(machine_ids):
        seed = None if args.seed is None else args.seed + index
        if args.replay and seed is None:
            seed = 0
        machines.append(
            VirtualMachine(
                machine_id=machine_id,
                fault=args.fault,
                seed=seed,
                replay=args.replay,
                replay_interval=args.interval / args.speed,
            )
        )
    return machines


def main():
    parser = build_parser()
    args = parser.parse_args()

    if args.count < 0:
        parser.error("--count must be non-negative")
    if args.interval <= 0:
        parser.error("--interval must be positive")
    if args.speed <= 0:
        parser.error("--speed must be positive")
    if not 1 <= args.broker_port <= 65535:
        parser.error("--broker-port must be between 1 and 65535")
    if args.topic and args.machine_count != 1:
        parser.error("--topic can only be used with --machine-count 1")
    if args.dataset_csv and args.count < 1:
        parser.error("--dataset-csv requires --count greater than 0")
    if args.dataset_csv and args.transport != "stdout":
        parser.error("--dataset-csv cannot be combined with --transport=mqtt")

    if args.dataset_csv:
        if args.machine_count < 1 or args.machine_count > 100:
            parser.error("--machine-count must be between 1 and 100")
        if args.machine_count == 1:
            machine_ids = [args.machine_id]
        else:
            if not args.machine_id_prefix or not args.machine_id_prefix.strip():
                parser.error("--machine-id-prefix must be non-empty")
            machine_ids = [
                f"{args.machine_id_prefix}-{index:03d}"
                for index in range(1, args.machine_count + 1)
            ]
        profiles = [
            MachineProfile(machine_id=machine_id, fault=args.fault)
            for machine_id in machine_ids
        ]
        try:
            row_count = export_labelled_dataset(
                args.dataset_csv,
                profiles,
                ticks=args.count,
                seed=0 if args.seed is None else args.seed,
                replay_interval=args.interval / args.speed,
            )
        except (OSError, ValueError) as exc:
            print(f"Could not export dataset: {exc}", file=sys.stderr)
            return 1
        print(
            f"Exported {row_count} labelled rows for {len(profiles)} machines "
            f"across {args.count} ticks to {args.dataset_csv}",
            flush=True,
        )
        return 0

    try:
        machines = create_machines(args)
        topics = {
            machine.machine_id: args.topic or telemetry_topic(machine.machine_id)
            for machine in machines
        }
    except ValueError as exc:
        parser.error(str(exc))

    publishers = {}
    if args.transport == "mqtt":
        from .publisher import MQTTTelemetryPublisher

        try:
            for index, machine in enumerate(machines):
                publishers[machine.machine_id] = MQTTTelemetryPublisher(
                    host=args.broker_host,
                    port=args.broker_port,
                    topic=topics[machine.machine_id],
                    client_id=f"{args.client_id}-{index + 1}",
                    qos=args.qos,
                )
        except Exception as exc:
            for publisher in publishers.values():
                publisher.close()
            print(f"Could not connect to MQTT broker: {exc}", file=sys.stderr)
            return 1

    generated = 0
    try:
        while args.count == 0 or generated < args.count:
            for machine in machines:
                reading = machine.update()
                publisher = publishers.get(machine.machine_id)

                if publisher is None:
                    print(json.dumps(reading), flush=True)
                else:
                    publisher.publish(reading)
                    print(
                        f"Published {reading['machine_id']} "
                        f"sequence={reading['sequence']} "
                        f"event_id={reading['event_id']} "
                        f"to {topics[machine.machine_id]}",
                        flush=True,
                    )

            generated += 1
            if args.count == 0 or generated < args.count:
                time.sleep(args.interval / args.speed)
    except KeyboardInterrupt:
        pass
    finally:
        for publisher in publishers.values():
            publisher.close()

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
