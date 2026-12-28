"""Stateful virtual industrial motor used by the LapseSense simulator."""

import random
import uuid
from datetime import datetime, timezone


class VirtualMachine:
    """Generate synthetic telemetry for one virtual industrial motor."""

    VALID_FAULTS = {"normal", "bearing_wear", "overheating"}

    def __init__(self, machine_id, fault="normal", seed=None, run_id=None):
        if not machine_id or not machine_id.strip():
            raise ValueError("machine_id must be a non-empty string")
        if fault not in self.VALID_FAULTS:
            raise ValueError(
                f"fault must be one of: {', '.join(sorted(self.VALID_FAULTS))}"
            )

        self.machine_id = machine_id
        self.run_id = run_id or str(uuid.uuid4())
        self.fault = fault
        self.random = random.Random(seed)
        self.temperature = 62.0
        self.vibration = 2.0
        self.rpm = 1450.0
        self.load = 70.0
        self.sequence = 0
        self.fault_progress = 0

    def update(self):
        """Advance the simulation and create one uniquely identified event."""
        self.sequence += 1
        self.load += self.random.gauss(0, 1.5)
        self.load = max(40.0, min(95.0, self.load))

        target_rpm = 1500.0 - (self.load * 0.7)
        self.rpm += (target_rpm - self.rpm) * 0.15
        self.rpm += self.random.gauss(0, 2.0)

        target_temperature = 35.0 + (self.load * 0.42)
        if self.fault == "overheating":
            target_temperature += 18.0
            injected_fault = "OVERHEATING"
        elif self.fault == "bearing_wear":
            target_temperature += 3.0
            injected_fault = "BEARING_WEAR"
        else:
            injected_fault = None

        self.temperature += (target_temperature - self.temperature) * 0.08
        self.temperature += self.random.gauss(0, 0.25)

        self.vibration += (2.0 - self.vibration) * 0.2
        self.vibration += self.random.gauss(0, 0.12)
        if self.fault == "bearing_wear":
            self.fault_progress += 1
            self.vibration += 0.015 * self.fault_progress

        return {
            "schema_version": 1,
            "event_id": str(uuid.uuid4()),
            "run_id": self.run_id,
            "machine_id": self.machine_id,
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "sequence": self.sequence,
            "operating_state": "RUNNING",
            "sensors": {
                "temperature_c": round(self.temperature, 2),
                "vibration_mm_s": round(self.vibration, 3),
                "rpm": round(self.rpm, 2),
                "load_percent": round(self.load, 2),
            },
            "fault": injected_fault,
        }
