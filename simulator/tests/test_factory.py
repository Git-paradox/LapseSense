"""Tests for multi-machine virtual factory orchestration."""

import unittest
import uuid

from lapsesense_sim.factory import MachineProfile, VirtualFactory


class VirtualFactoryTests(unittest.TestCase):
    def test_step_generates_one_event_per_machine(self):
        factory = VirtualFactory(
            [
                MachineProfile("MACHINE-001"),
                MachineProfile("MACHINE-002", fault="overheating"),
            ],
            seed=100,
        )

        events = factory.step()

        self.assertEqual([event["machine_id"] for event in events],
                         ["MACHINE-001", "MACHINE-002"])
        self.assertEqual([event["sequence"] for event in events], [1, 1])
        self.assertEqual(events[1]["fault"], "OVERHEATING")

    def test_machines_have_independent_run_and_event_identity(self):
        factory = VirtualFactory(
            [MachineProfile("MACHINE-001"), MachineProfile("MACHINE-002")],
            seed=7,
        )

        events = factory.step()

        self.assertNotEqual(events[0]["run_id"], events[1]["run_id"])
        self.assertNotEqual(events[0]["event_id"], events[1]["event_id"])
        for event in events:
            uuid.UUID(event["run_id"])
            uuid.UUID(event["event_id"])

    def test_each_machine_advances_independently(self):
        factory = VirtualFactory(
            [MachineProfile("MACHINE-001"), MachineProfile("MACHINE-002")],
            seed=7,
        )

        first = factory.step()
        second = factory.step()

        self.assertEqual([event["sequence"] for event in first], [1, 1])
        self.assertEqual([event["sequence"] for event in second], [2, 2])
        self.assertEqual(first[0]["run_id"], second[0]["run_id"])
        self.assertEqual(first[1]["run_id"], second[1]["run_id"])

    def test_seed_reproduces_sensor_values_per_machine(self):
        profiles = [
            MachineProfile("MACHINE-001"),
            MachineProfile("MACHINE-002", fault="bearing_wear"),
        ]
        first = VirtualFactory(profiles, seed=42)
        second = VirtualFactory(profiles, seed=42)

        for _ in range(5):
            first_events = first.step()
            second_events = second.step()
            self.assertEqual(
                [event["sensors"] for event in first_events],
                [event["sensors"] for event in second_events],
            )

    def test_rejects_empty_factory_and_duplicate_machine_ids(self):
        with self.assertRaises(ValueError):
            VirtualFactory([])

        with self.assertRaises(ValueError):
            VirtualFactory(
                [MachineProfile("MACHINE-001"), MachineProfile("MACHINE-001")]
            )

    def test_rejects_invalid_fault_profile(self):
        with self.assertRaises(ValueError):
            VirtualFactory([MachineProfile("MACHINE-001", fault="unknown")])


if __name__ == "__main__":
    unittest.main()
