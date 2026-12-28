"""Tests for repeatable simulator replay behaviour."""

import unittest
from datetime import datetime

from lapsesense_sim.__main__ import build_parser, create_machines
from lapsesense_sim.machine import VirtualMachine


class ReplayTests(unittest.TestCase):
    def test_replay_reproduces_complete_events(self):
        parser = build_parser()
        args = parser.parse_args(
            ["--machine-count", "2", "--seed", "42", "--replay"]
        )
        first = create_machines(args)
        second = create_machines(args)

        first_events = [machine.update() for machine in first]
        second_events = [machine.update() for machine in second]

        self.assertEqual(first_events, second_events)
        self.assertEqual(
            len({event["run_id"] for event in first_events}), 2
        )

    def test_replay_timestamps_follow_configured_tick_interval(self):
        machine = VirtualMachine(
            "MACHINE-001", seed=3, replay=True, replay_interval=0.25
        )
        first = machine.update()
        second = machine.update()

        first_time = datetime.fromisoformat(first["timestamp"])
        second_time = datetime.fromisoformat(second["timestamp"])
        self.assertEqual((second_time - first_time).total_seconds(), 0.25)

    def test_normal_runs_keep_unique_event_identity(self):
        first = VirtualMachine("MACHINE-001", seed=9)
        second = VirtualMachine("MACHINE-001", seed=9)

        self.assertNotEqual(first.update()["event_id"], second.update()["event_id"])

    def test_speed_option_defaults_to_realtime_multiplier(self):
        args = build_parser().parse_args([])
        self.assertEqual(args.speed, 1.0)
        self.assertFalse(args.replay)

    def test_replay_without_seed_uses_deterministic_default(self):
        args = build_parser().parse_args(["--replay"])
        first = create_machines(args)[0].update()
        second = create_machines(args)[0].update()
        self.assertEqual(first, second)


if __name__ == "__main__":
    unittest.main()
