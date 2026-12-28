"""Tests for the LapseSense simulator command-line fleet configuration."""

import unittest

from lapsesense_sim.__main__ import build_parser, create_machines


class FleetConfigurationTests(unittest.TestCase):
    def parse(self, *arguments):
        return build_parser().parse_args(list(arguments))

    def test_single_machine_preserves_existing_machine_id(self):
        args = self.parse("--machine-id", "PRESS-07", "--seed", "10")
        machines = create_machines(args)

        self.assertEqual([machine.machine_id for machine in machines], ["PRESS-07"])

    def test_fleet_ids_are_stable_and_sequences_are_independent(self):
        args = self.parse("--machine-count", "3", "--seed", "20")
        machines = create_machines(args)

        self.assertEqual(
            [machine.machine_id for machine in machines],
            ["MACHINE-001", "MACHINE-002", "MACHINE-003"],
        )
        first_events = [machine.update() for machine in machines]
        second_events = [machine.update() for machine in machines]

        self.assertEqual([event["sequence"] for event in first_events], [1, 1, 1])
        self.assertEqual([event["sequence"] for event in second_events], [2, 2, 2])
        self.assertEqual(
            len({event["run_id"] for event in first_events}),
            3,
        )
        self.assertEqual(
            len({event["event_id"] for event in first_events}),
            3,
        )

    def test_fleet_sensor_streams_are_reproducible(self):
        first = create_machines(self.parse("--machine-count", "2", "--seed", "42"))
        second = create_machines(self.parse("--machine-count", "2", "--seed", "42"))

        for first_machine, second_machine in zip(first, second):
            self.assertEqual(
                first_machine.update()["sensors"],
                second_machine.update()["sensors"],
            )

    def test_custom_prefix_is_applied(self):
        machines = create_machines(
            self.parse("--machine-count", "2", "--machine-id-prefix", "PUMP")
        )
        self.assertEqual(
            [machine.machine_id for machine in machines],
            ["PUMP-001", "PUMP-002"],
        )

    def test_fleet_size_is_bounded(self):
        for count in (0, 101):
            with self.subTest(count=count):
                with self.assertRaises(ValueError):
                    create_machines(self.parse("--machine-count", str(count)))


if __name__ == "__main__":
    unittest.main()
