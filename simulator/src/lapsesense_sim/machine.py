"""Stateful virtual industrial motor used by the LapseSense simulator."""

import random
import uuid
from datetime import datetime, timedelta, timezone


class VirtualMachine:
    """Generate synthetic telemetry for one virtual industrial motor."""

    VALID_FAULTS = {"normal", "bearing_wear", "overheating"}
    OPERATING_STATES = {"WARMING_UP", "RUNNING", "IDLE", "SHUTDOWN"}

    def __init__(
        self,
        machine_id,
        fault="normal",
        seed=None,
        run_id=None,
        fault_start_tick=1,
        fault_duration_ticks=None,
        replay=False,
        replay_interval=1.0,
    ):
        if not machine_id or not machine_id.strip():
            raise ValueError("machine_id must be a non-empty string")
        if fault not in self.VALID_FAULTS:
            raise ValueError(
                f"fault must be one of: {', '.join(sorted(self.VALID_FAULTS))}"
            )
        if replay_interval <= 0:
            raise ValueError("replay_interval must be positive")

        self.machine_id = machine_id
        self.replay = replay
        self.replay_interval = replay_interval
        if replay and run_id is None:
            identity = f"lapsesense:{machine_id}:seed:{seed if seed is not None else 0}"
            run_id = str(uuid.uuid5(uuid.NAMESPACE_URL, identity))
        self.run_id = run_id or str(uuid.uuid4())
        if fault_start_tick < 1:
            raise ValueError("fault_start_tick must be at least 1")
        if fault_duration_ticks is not None and fault_duration_ticks < 1:
            raise ValueError("fault_duration_ticks must be at least 1")

        self.fault = fault
        self.fault_start_tick = fault_start_tick
        self.fault_duration_ticks = fault_duration_ticks
        self.random = random.Random(seed)
        self.temperature = 25.0
        self.vibration = 0.4
        self.rpm = 0.0
        self.load = 0.0
        self.sequence = 0
        self.fault_progress = 0

    def update(self, operating_state="RUNNING"):
        """Advance one tick in the requested operating state and emit an event."""
        if operating_state not in self.OPERATING_STATES:
            raise ValueError(
                "operating_state must be one of: "
                + ", ".join(sorted(self.OPERATING_STATES))
            )

        self.sequence += 1
        targets = {
            "WARMING_UP": (30.0, 900.0, 32.0),
            "RUNNING": (70.0, 1450.0, 64.4),
            "IDLE": (15.0, 350.0, 31.3),
            "SHUTDOWN": (0.0, 0.0, 25.0),
        }
        target_load, target_rpm, target_temperature = targets[operating_state]

        self.load += (target_load - self.load) * 0.2
        self.load += self.random.gauss(0, 0.5 if operating_state != "SHUTDOWN" else 0.1)
        self.load = max(0.0, min(100.0, self.load))

        self.rpm += (target_rpm - self.rpm) * 0.2
        self.rpm += self.random.gauss(0, 1.0 if operating_state != "SHUTDOWN" else 0.2)
        self.rpm = max(0.0, self.rpm)

        fault_active = self.fault != "normal" and self.sequence >= self.fault_start_tick
        if self.fault_duration_ticks is not None:
            fault_active = fault_active and (
                self.sequence < self.fault_start_tick + self.fault_duration_ticks
            )

        if fault_active and self.fault == "overheating":
            target_temperature += 18.0
            injected_fault = "OVERHEATING"
        elif fault_active and self.fault == "bearing_wear":
            target_temperature += 3.0
            injected_fault = "BEARING_WEAR"
        else:
            injected_fault = None

        self.temperature += (target_temperature - self.temperature) * 0.08
        self.temperature += self.random.gauss(0, 0.15)

        if fault_active and self.fault == "bearing_wear" and operating_state != "SHUTDOWN":
            self.fault_progress += 1

        vibration_target = 0.4 if operating_state == "SHUTDOWN" else 2.0
        if self.fault == "bearing_wear" and operating_state != "SHUTDOWN":
            # Model wear as a gradual rise toward a finite degraded operating level.
            # The previous per-tick additive term caused unbounded linear growth.
            vibration_target += min(18.0, self.fault_progress * 0.02)
        self.vibration += (vibration_target - self.vibration) * 0.2
        self.vibration += self.random.gauss(0, 0.05)
        self.vibration = max(0.0, min(100.0, self.vibration))

        if self.replay:
            event_id = str(
                uuid.uuid5(
                    uuid.NAMESPACE_URL,
                    f"lapsesense:{self.run_id}:{self.machine_id}:{self.sequence}",
                )
            )
            timestamp = (
                datetime(2000, 1, 1, tzinfo=timezone.utc)
                + timedelta(seconds=(self.sequence - 1) * self.replay_interval)
            ).isoformat()
        else:
            event_id = str(uuid.uuid4())
            timestamp = datetime.now(timezone.utc).isoformat()

        return {
            "schema_version": 1,
            "event_id": event_id,
            "run_id": self.run_id,
            "machine_id": self.machine_id,
            "timestamp": timestamp,
            "sequence": self.sequence,
            "operating_state": operating_state,
            "sensors": {
                "temperature_c": round(self.temperature, 2),
                "vibration_mm_s": round(self.vibration, 3),
                "rpm": round(self.rpm, 2),
                "load_percent": round(self.load, 2),
            },
            "fault": injected_fault,
        }
