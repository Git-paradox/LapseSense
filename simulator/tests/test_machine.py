"""Unit tests for LapseSense virtual machine behaviour."""

import json
import unittest

from forgesense_sim.machine import VirtualMachine


class VirtualMachineTests(unittest.TestCase):
    def test_sequence_increments(self):
        machine = VirtualMachine("MACHINE-001", seed=10)
        first = machine.update()
        second = machine.update()

        self.assertEqual(first["sequence"], 1)
        self.assertEqual(second["sequence"], 2)

    def test_telemetry_contract(self):
        machine = VirtualMachine("MACHINE-001", seed=10)
        reading = machine.update()

        self.assertEqual(
            set(reading),
            {
                "machine_id",
                "timestamp",
                "sequence",
                "operating_state",
                "sensors",
                "fault",
            },
        )
        self.assertEqual(
            set(reading["sensors"]),
            {
                "temperature_c",
                "vibration_mm_s",
                "rpm",
                "load_percent",
            },
        )
        json.dumps(reading)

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
