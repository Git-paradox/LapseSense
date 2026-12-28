"""Configurable multi-machine virtual factory orchestration."""

from dataclasses import dataclass
from typing import Iterable

from .machine import VirtualMachine


@dataclass(frozen=True)
class MachineProfile:
    """Configuration for one simulated machine in a virtual factory."""

    machine_id: str
    fault: str = "normal"
    operating_schedule: tuple[str, ...] = ("RUNNING",)
    fault_start_tick: int = 1
    fault_duration_ticks: int | None = None


class VirtualFactory:
    """Advance a collection of independent virtual machines together."""

    def __init__(
        self,
        profiles: Iterable[MachineProfile],
        seed: int | None = None,
        replay: bool = False,
        replay_interval: float = 1.0,
    ) -> None:
        configured = list(profiles)
        if not configured:
            raise ValueError("a virtual factory must contain at least one machine")

        machine_ids = [profile.machine_id for profile in configured]
        if len(machine_ids) != len(set(machine_ids)):
            raise ValueError("machine IDs in a virtual factory must be unique")

        valid_states = VirtualMachine.OPERATING_STATES
        for profile in configured:
            if not profile.operating_schedule:
                raise ValueError("operating schedules must not be empty")
            invalid = set(profile.operating_schedule) - valid_states
            if invalid:
                raise ValueError(
                    "unsupported operating states: " + ", ".join(sorted(invalid))
                )

        self.machines = [
            VirtualMachine(
                machine_id=profile.machine_id,
                fault=profile.fault,
                seed=None if seed is None else seed + index,
                fault_start_tick=profile.fault_start_tick,
                fault_duration_ticks=profile.fault_duration_ticks,
                replay=replay,
                replay_interval=replay_interval,
            )
            for index, profile in enumerate(configured)
        ]
        self.profiles = configured
        self.tick = 0

    def step(self) -> list[dict]:
        """Generate one event per machine using its next scheduled state."""
        events = []
        for machine, profile in zip(self.machines, self.profiles):
            state = profile.operating_schedule[
                self.tick % len(profile.operating_schedule)
            ]
            events.append(machine.update(operating_state=state))
        self.tick += 1
        return events
