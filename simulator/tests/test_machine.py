"""Unit tests for LapseSense virtual machine behaviour."""

import json
import unittest
import uuid
from pathlib import Path

from lapsesense_sim.machine import VirtualMachine


class VirtualMachineTests(unittest.TestCase):
    def test_sequence_and_event_identity(self):
        machine = VirtualMachine("MACHINE-001", seed=10)
        first = machine.update()
        second = machine.update()

        self.assertEqual(first["sequence"], 1)
        self.assertEqual(second["sequence"], 2)
        self.assertNotEqual(first["event_id"], second["event_id"])
        self.assertEqual(first["run_id"], second["run_id"])
        self.assertEqual(first["schema_version"], 1)
        uuid.UUID(first["event_id"])
        uuid.UUID(first["run_id"])

    def test_telemetry_matches_shared_contract_fixture(self):
        fixture_path = (
            Path(__file__).parents[2]
            / "contracts"
            / "telemetry"
            / "v1"
            / "valid-event.json"
        )
        fixture = json.loads(fixture_path.read_text(encoding="utf-8"))
        machine = VirtualMachine(
            fixture["machine_id"],
            run_id=fixture["run_id"],
            seed=10,
        )
        reading = machine.update()

        self.assertEqual(set(reading), set(fixture))
        self.assertEqual(reading["schema_version"], fixture["schema_version"])
        self.assertEqual(reading["run_id"], fixture["run_id"])
        self.assertEqual(reading["machine_id"], fixture["machine_id"])
        self.assertEqual(reading["sequence"], fixture["sequence"])
        self.assertEqual(set(reading["sensors"]), set(fixture["sensors"]))
        json.dumps(reading, allow_nan=False)

    def test_normal_fault_label_is_none(self):
        machine = VirtualMachine("MACHINE-001", seed=10)
        self.assertIsNone(machine.update()["fault"])

    def test_bearing_wear_fault_label(self):
        machine = VirtualMachine("MACHINE-001", fault="bearing_wear", seed=10)
        self.assertEqual(machine.update()["fault"], "BEARING_WEAR")

    def test_overheating_fault_label(self):
        machine = VirtualMachine("MACHINE-001", fault="overheating", seed=10)
        self.assertEqual(machine.update()["fault"], "OVERHEATING")

    def test_bearing_wear_increases_vibration(self):
        normal = VirtualMachine("NORMAL", seed=25)
        worn = VirtualMachine("WORN", fault="bearing_wear", seed=25)

        normal_values = [normal.update()["sensors"]["vibration_mm_s"] for _ in range(40)]
        worn_values = [worn.update()["sensors"]["vibration_mm_s"] for _ in range(40)]

        self.assertGreater(worn_values[-1], normal_values[-1])

    def test_bearing_wear_vibration_remains_bounded_over_long_run(self):
        normal = VirtualMachine("NORMAL-LONG", seed=101)
        worn = VirtualMachine("WORN-LONG", fault="bearing_wear", seed=101)
        worn_values = []

        for _ in range(10000):
            normal_reading = normal.update()
            worn_reading = worn.update()
            normal_vibration = normal_reading["sensors"]["vibration_mm_s"]
            worn_vibration = worn_reading["sensors"]["vibration_mm_s"]

            self.assertGreaterEqual(worn_vibration, 0.0)
            self.assertLessEqual(worn_vibration, 100.0)
            worn_values.append(worn_vibration)

        self.assertGreater(worn_values[-1], normal_vibration)
        self.assertLess(max(worn_values), 25.0)
        self.assertLess(worn_values[-1], 25.0)

    def test_fault_can_start_after_a_normal_warmup(self):
        machine = VirtualMachine(
            "DELAYED", fault="overheating", fault_start_tick=4, seed=25
        )
        labels = [machine.update()["fault"] for _ in range(5)]
        self.assertEqual(labels, [None, None, None, "OVERHEATING", "OVERHEATING"])

    def test_fault_can_stop_after_a_bounded_window(self):
        machine = VirtualMachine(
            "BOUNDED",
            fault="bearing_wear",
            fault_start_tick=2,
            fault_duration_ticks=3,
            seed=25,
        )
        labels = [machine.update()["fault"] for _ in range(6)]
        self.assertEqual(
            labels,
            [None, "BEARING_WEAR", "BEARING_WEAR", "BEARING_WEAR", None, None],
        )

    def test_invalid_fault_window_is_rejected(self):
        with self.assertRaises(ValueError):
            VirtualMachine("BAD", fault_start_tick=0)
        with self.assertRaises(ValueError):
            VirtualMachine("BAD", fault_duration_ticks=0)

    def test_overheating_raises_temperature(self):
        normal = VirtualMachine("NORMAL", seed=25)
        overheating = VirtualMachine("HOT", fault="overheating", seed=25)

        for _ in range(40):
            normal_reading = normal.update()
            hot_reading = overheating.update()

        self.assertGreater(
            hot_reading["sensors"]["temperature_c"],
            normal_reading["sensors"]["temperature_c"],
        )

    def test_same_seed_reproduces_sensor_values(self):
        first = VirtualMachine("MACHINE-001", seed=42)
        second = VirtualMachine("MACHINE-001", seed=42)

        for _ in range(10):
            first_reading = first.update()
            second_reading = second.update()
            self.assertEqual(first_reading["sensors"], second_reading["sensors"])

    def test_invalid_machine_id_and_fault_are_rejected(self):
        with self.assertRaises(ValueError):
            VirtualMachine(" ")

        with self.assertRaises(ValueError):
            VirtualMachine("MACHINE-001", fault="unknown")


if __name__ == "__main__":
    unittest.main()
