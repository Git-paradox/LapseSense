"""Tests for operating modes and deterministic factory schedules."""

import unittest

from lapsesense_sim.factory import MachineProfile, VirtualFactory
from lapsesense_sim.machine import VirtualMachine


class OperatingModeTests(unittest.TestCase):
    def test_machine_emits_requested_operating_state(self):
        machine = VirtualMachine("MOTOR-01", seed=7)
        for state in ("WARMING_UP", "RUNNING", "IDLE", "SHUTDOWN"):
            with self.subTest(state=state):
                event = machine.update(operating_state=state)
                self.assertEqual(event["operating_state"], state)

    def test_shutdown_reduces_load_and_speed(self):
        machine = VirtualMachine("MOTOR-02", seed=7)
        machine.update("RUNNING")
        machine.update("RUNNING")
        event = machine.update("SHUTDOWN")
        self.assertLess(event["sensors"]["load_percent"], 70)
        self.assertLess(event["sensors"]["rpm"], 1450)

    def test_unknown_operating_state_is_rejected(self):
        machine = VirtualMachine("MOTOR-03")
        with self.assertRaises(ValueError):
            machine.update("BROKEN")

    def test_factory_follows_each_profile_schedule(self):
        factory = VirtualFactory(
            [
                MachineProfile(
                    "MOTOR-01",
                    operating_schedule=("WARMING_UP", "RUNNING", "IDLE", "SHUTDOWN"),
                ),
                MachineProfile(
                    "MOTOR-02",
                    operating_schedule=("RUNNING", "RUNNING", "IDLE"),
                ),
            ],
            seed=19,
        )

        first = [factory.step() for _ in range(4)]
        self.assertEqual(
            [step[0]["operating_state"] for step in first],
            ["WARMING_UP", "RUNNING", "IDLE", "SHUTDOWN"],
        )
        self.assertEqual(
            [step[1]["operating_state"] for step in first],
            ["RUNNING", "RUNNING", "IDLE", "RUNNING"],
        )

    def test_factory_applies_fault_windows_per_machine(self):
        factory = VirtualFactory(
            [
                MachineProfile(
                    "MOTOR-01",
                    fault="overheating",
                    fault_start_tick=2,
                    fault_duration_ticks=2,
                ),
                MachineProfile("MOTOR-02", fault="bearing_wear"),
            ],
            seed=31,
        )
        events = [factory.step() for _ in range(4)]
        self.assertEqual(
            [step[0]["fault"] for step in events],
            [None, "OVERHEATING", "OVERHEATING", None],
        )
        self.assertEqual(
            [step[1]["fault"] for step in events],
            ["BEARING_WEAR"] * 4,
        )

    def test_factory_rejects_empty_or_invalid_schedule(self):
        with self.assertRaises(ValueError):
            VirtualFactory([MachineProfile("MOTOR-01", operating_schedule=())])
        with self.assertRaises(ValueError):
            VirtualFactory(
                [MachineProfile("MOTOR-01", operating_schedule=("RUNNING", "BROKEN"))]
            )


if __name__ == "__main__":
    unittest.main()
