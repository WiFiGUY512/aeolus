"""Counts for the manager, and a few facts of each access point."""

from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass
from datetime import datetime
from typing import Any

from homeassistant.components.sensor import (
    SensorDeviceClass,
    SensorEntity,
    SensorEntityDescription,
    SensorStateClass,
)
from homeassistant.const import EntityCategory
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback
from homeassistant.util import dt as dt_util

from .coordinator import AeolusConfigEntry, AeolusCoordinator, AeolusData
from .entity import AeolusApEntity, AeolusManagerEntity


@dataclass(frozen=True, kw_only=True)
class ManagerSensor(SensorEntityDescription):
    """A number the manager's answers give."""

    value: Callable[[AeolusData], int | None]
    attrs: Callable[[AeolusData], dict[str, Any]] | None = None


@dataclass(frozen=True, kw_only=True)
class ApSensor(SensorEntityDescription):
    """A fact of one access point: from its row in the manager's list, or
    from the poll, where the access point's ID finds it."""

    value: Callable[[dict[str, Any], AeolusData], Any]


def _seen(ap: dict[str, Any]) -> datetime | None:
    at = (ap.get("seen") or {}).get("at")
    return dt_util.parse_datetime(at) if at else None


# A table: a new number is a new row.
MANAGER_SENSORS: tuple[ManagerSensor, ...] = (
    ManagerSensor(
        key="access_points",
        state_class=SensorStateClass.MEASUREMENT,
        value=lambda d: len(d.aps),
    ),
    ManagerSensor(
        key="access_points_down",
        state_class=SensorStateClass.MEASUREMENT,
        value=lambda d: sum(1 for ap in d.aps if ap in d.down),
    ),
    ManagerSensor(
        key="alerts_critical",
        state_class=SensorStateClass.MEASUREMENT,
        value=lambda d: d.counts.get("critical", 0),
    ),
    ManagerSensor(
        key="alerts_warning",
        state_class=SensorStateClass.MEASUREMENT,
        value=lambda d: d.counts.get("warning", 0),
    ),
    # How many, never who: the count needs no opt-in.
    ManagerSensor(
        key="clients",
        state_class=SensorStateClass.MEASUREMENT,
        value=lambda d: d.clients_total,
        attrs=lambda d: {**{f"on_{band}": n for band, n in sorted(d.clients_band.items())}, "weak_signal": d.clients_weak},
    ),
)

AP_SENSORS: tuple[ApSensor, ...] = (
    ApSensor(
        key="config",
        device_class=SensorDeviceClass.ENUM,
        options=["ready", "held", "unassigned"],
        entity_category=EntityCategory.DIAGNOSTIC,
        value=lambda ap, d: ap.get("config") if ap.get("config") in ("ready", "held", "unassigned") else None,
    ),
    ApSensor(
        key="firmware",
        entity_category=EntityCategory.DIAGNOSTIC,
        value=lambda ap, d: (ap.get("firmware") or {}).get("release"),
    ),
    ApSensor(
        key="last_seen",
        device_class=SensorDeviceClass.TIMESTAMP,
        entity_category=EntityCategory.DIAGNOSTIC,
        # It changes at every poll: off until someone wants it.
        entity_registry_enabled_default=False,
        value=lambda ap, d: _seen(ap),
    ),
    ApSensor(
        key="clients",
        state_class=SensorStateClass.MEASUREMENT,
        value=lambda ap, d: d.clients_of.get(ap.get("id", "")),
    ),
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: AeolusConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """Sensors for the manager, and for each access point as it appears."""
    coordinator = entry.runtime_data
    async_add_entities(ManagerSensorEntity(coordinator, d) for d in MANAGER_SENSORS)
    known: set[str] = set()

    @callback
    def add_new() -> None:
        new = set(coordinator.data.aps) - known
        if not new:
            return
        known.update(new)
        async_add_entities(
            ApSensorEntity(coordinator, ap_id, d) for ap_id in sorted(new) for d in AP_SENSORS
        )

    add_new()
    entry.async_on_unload(coordinator.async_add_listener(add_new))


class ManagerSensorEntity(AeolusManagerEntity, SensorEntity):
    """One of the manager's counts."""

    entity_description: ManagerSensor

    def __init__(self, coordinator: AeolusCoordinator, description: ManagerSensor) -> None:
        super().__init__(coordinator, description.key)
        self.entity_description = description

    @property
    def native_value(self) -> int | None:
        return self.entity_description.value(self.coordinator.data)

    @property
    def extra_state_attributes(self) -> dict[str, Any] | None:
        attrs = self.entity_description.attrs
        return None if attrs is None else attrs(self.coordinator.data)


class ApSensorEntity(AeolusApEntity, SensorEntity):
    """One fact of an access point."""

    entity_description: ApSensor

    def __init__(self, coordinator: AeolusCoordinator, ap_id: str, description: ApSensor) -> None:
        super().__init__(coordinator, ap_id, description.key)
        self.entity_description = description

    @property
    def native_value(self) -> Any:
        ap = self.ap
        return None if ap is None else self.entity_description.value(ap, self.coordinator.data)
