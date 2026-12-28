"""Configurable multi-machine virtual factory orchestration."""

from dataclasses import dataclass
from typing import Iterable

from .machine import VirtualMachine


@dataclass(frozen=True)
class MachineProfile:
    """Configuration for one simulated machine in a virtual factory."""

    machine_id: str
    fault: str = "normal"


class VirtualFactory:
    """Advance a collection of independent virtual machines together."""

    def __init__(
        self,
        profiles: Iterable[MachineProfile],
        seed: int | None = None,
    ) -> None:
        configured = list(profiles)
        if not configured:
            raise ValueError("a virtual factory must contain at least one machine")

        machine_ids = [profile.machine_id for profile in configured]
        if len(machine_ids) != len(set(machine_ids)):
            raise ValueError("machine IDs in a virtual factory must be unique")

        self.machines = [
            VirtualMachine(
                machine_id=profile.machine_id,
                fault=profile.fault,
                seed=None if seed is None else seed + index,
            )
            for index, profile in enumerate(configured)
        ]

    def step(self) -> list[dict]:
        """Generate one telemetry event from every configured machine."""
        return [machine.update() for machine in self.machines]
