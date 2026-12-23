"""What every Aeolus entity shares: the poll, and the device it belongs to."""

from __future__ import annotations

from typing import Any

from homeassistant.helpers.device_registry import DeviceInfo
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .const import DOMAIN
from .coordinator import AeolusCoordinator


def manager_id(coordinator: AeolusCoordinator) -> str:
    """What the manager is known by here: its config entry. Not its
    certificate, which can change while the manager stays the same."""
    return coordinator.config_entry.entry_id


class AeolusManagerEntity(CoordinatorEntity[AeolusCoordinator]):
    """An entity of the manager itself."""

    _attr_has_entity_name = True

    def __init__(self, coordinator: AeolusCoordinator, key: str) -> None:
        super().__init__(coordinator)
        self._attr_translation_key = key
        self._attr_unique_id = f"{manager_id(coordinator)}_manager_{key}"
        self._attr_device_info = DeviceInfo(identifiers={(DOMAIN, manager_id(coordinator))})


class AeolusApEntity(CoordinatorEntity[AeolusCoordinator]):
    """An entity of one access point."""

    _attr_has_entity_name = True

    def __init__(self, coordinator: AeolusCoordinator, ap_id: str, key: str) -> None:
        super().__init__(coordinator)
        self.ap_id = ap_id
        self._attr_translation_key = key
        self._attr_unique_id = f"{manager_id(coordinator)}_{ap_id}_{key}"
        # The device itself is kept in __init__.py, renamed as the manager renames it.
        self._attr_device_info = DeviceInfo(identifiers={(DOMAIN, ap_id)})

    @property
    def ap(self) -> dict[str, Any] | None:
        """This access point, as the manager last listed it."""
        return self.coordinator.data.aps.get(self.ap_id)

    @property
    def available(self) -> bool:
        """Unavailable once the manager no longer lists the access point."""
        return super().available and self.ap is not None
