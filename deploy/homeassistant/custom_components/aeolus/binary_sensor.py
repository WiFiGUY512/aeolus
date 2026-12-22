"""Whether each access point is connected, and whether it needs attention."""

from __future__ import annotations

from typing import Any

from homeassistant.components.binary_sensor import (
    BinarySensorDeviceClass,
    BinarySensorEntity,
)
from homeassistant.const import EntityCategory
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback

from .coordinator import AeolusConfigEntry, AeolusCoordinator, counts_as_open, worst
from .entity import AeolusApEntity, AeolusManagerEntity

# Each alert is said in a few words; a long list is cut, and says so.
MAX_LISTED = 10


async def async_setup_entry(
    hass: HomeAssistant,
    entry: AeolusConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """Entities for the manager, and for each access point as it appears."""
    coordinator = entry.runtime_data
    async_add_entities([ManagerAttention(coordinator)])
    known: set[str] = set()

    @callback
    def add_new() -> None:
        new = set(coordinator.data.aps) - known
        if not new:
            return
        known.update(new)
        entities: list[BinarySensorEntity] = []
        for ap_id in sorted(new):
            entities += [
                ApConnected(coordinator, ap_id),
                ApAttention(coordinator, ap_id),
                ApInSync(coordinator, ap_id),
            ]
        async_add_entities(entities)

    add_new()
    entry.async_on_unload(coordinator.async_add_listener(add_new))


def said(alerts: list[dict[str, Any]]) -> dict[str, Any]:
    """Alerts as attributes: how many, the worst, and each in a few words."""
    lines = [
        f"{a.get('name') or a.get('ap')}: {a.get('short') or a.get('message') or a.get('kind')}"
        for a in alerts[:MAX_LISTED]
    ]
    return {
        "count": len(alerts),
        "severity": worst(alerts),
        "alerts": lines,
        "more": max(0, len(alerts) - MAX_LISTED),
    }


class ApConnected(AeolusApEntity, BinarySensorEntity):
    """On while the access point holds its line to the manager."""

    _attr_device_class = BinarySensorDeviceClass.CONNECTIVITY

    def __init__(self, coordinator: AeolusCoordinator, ap_id: str) -> None:
        super().__init__(coordinator, ap_id, "connected")

    @property
    def is_on(self) -> bool:
        return self.ap_id not in self.coordinator.data.down

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        return {"down_since": self.coordinator.data.down.get(self.ap_id)}


class ApAttention(AeolusApEntity, BinarySensorEntity):
    """On while the manager has a critical or warning alert for the access point."""

    _attr_device_class = BinarySensorDeviceClass.PROBLEM

    def __init__(self, coordinator: AeolusCoordinator, ap_id: str) -> None:
        super().__init__(coordinator, ap_id, "attention")

    def _alerts(self) -> list[dict[str, Any]]:
        return [
            a
            for a in self.coordinator.data.alerts_of(self.ap_id)
            if a.get("severity") in ("critical", "warning")
        ]

    @property
    def is_on(self) -> bool:
        return bool(self._alerts())

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        return said(self._alerts())


class ApInSync(AeolusApEntity, BinarySensorEntity):
    """On while the access point runs the settings the manager holds for it."""

    _attr_entity_category = EntityCategory.DIAGNOSTIC

    def __init__(self, coordinator: AeolusCoordinator, ap_id: str) -> None:
        super().__init__(coordinator, ap_id, "in_sync")

    @property
    def is_on(self) -> bool | None:
        ap = self.ap
        return None if ap is None else bool(ap.get("in_sync"))

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        ap = self.ap or {}
        return {"config": ap.get("config"), "problems": ap.get("problems")}


class ManagerAttention(AeolusManagerEntity, BinarySensorEntity):
    """On while anything the account can view needs attention."""

    _attr_device_class = BinarySensorDeviceClass.PROBLEM

    def __init__(self, coordinator: AeolusCoordinator) -> None:
        super().__init__(coordinator, "attention")

    @property
    def is_on(self) -> bool:
        counts = self.coordinator.data.counts
        return counts.get("critical", 0) + counts.get("warning", 0) > 0

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        return said(
            [
                a
                for a in self.coordinator.data.alerts
                if counts_as_open(a) and a.get("severity") in ("critical", "warning")
            ]
        )
