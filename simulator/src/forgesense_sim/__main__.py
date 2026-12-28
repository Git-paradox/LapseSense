"""Command-line entry point for the LapseSense simulator."""

import argparse
import json
import time

from .machine import VirtualMachine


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
        "--count",
        type=int,
        default=0,
        help="Number of readings; 0 runs continuously",
    )
    parser.add_argument("--interval", type=float, default=1.0)
    parser.add_argument("--seed", type=int, default=None)
    return parser


def main():
    parser = build_parser()
    args = parser.parse_args()

    if args.count < 0:
        parser.error("--count must be non-negative")
    if args.interval <= 0:
        parser.error("--interval must be positive")

    machine = VirtualMachine(
        machine_id=args.machine_id,
        fault=args.fault,
        seed=args.seed,
    )

    generated = 0
    try:
        while args.count == 0 or generated < args.count:
            print(json.dumps(machine.update()), flush=True)
            generated += 1
            if args.count == 0 or generated < args.count:
                time.sleep(args.interval)
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
