"""Presence: which Wi-Fi clients are on. Only where a person turned it on.

Home Assistant itself adds a second step: a tracker for a device it does
not already know starts disabled, and a person turns on the ones they want.
"""

from __future__ import annotations

from typing import Any

from homeassistant.components.device_tracker import ScannerEntity
from homeassistant.const import Platform
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers import entity_registry as er
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .coordinator import AeolusConfigEntry, AeolusCoordinator

# What of a client that is on is said beside "home". A table: a row here
# is one more attribute. Nothing of where it has been, or what it does.
ATTRIBUTES: tuple[tuple[str, str], ...] = (
    ("network", "ssid"),
    ("band", "band"),
    ("signal", "signal"),
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: AeolusConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """A tracker for each client seen, and for each kept from before."""
    coordinator = entry.runtime_data
    known: set[str] = set()

    # Those from before a restart are in the registry: a client that is
    # away now is still someone's "not home".
    kept = [
        ClientTracker(coordinator, mac, e.original_name)
        for e in er.async_entries_for_config_entry(er.async_get(hass), entry.entry_id)
        if e.domain == Platform.DEVICE_TRACKER and (mac := e.unique_id.rpartition("_")[2])
    ]
    known.update(t.mac_address for t in kept)
    async_add_entities(kept)

    @callback
    def add_new() -> None:
        new = set(coordinator.data.clients or {}) - known
        if not new:
            return
        known.update(new)
        async_add_entities(ClientTracker(coordinator, mac, None) for mac in sorted(new))

    add_new()
    entry.async_on_unload(coordinator.async_add_listener(add_new))


class ClientTracker(CoordinatorEntity[AeolusCoordinator], ScannerEntity):
    """One Wi-Fi client: home while an access point has it."""

    _attr_translation_key = "client"

    def __init__(self, coordinator: AeolusCoordinator, mac: str, name: str | None) -> None:
        super().__init__(coordinator)
        self._mac = mac
        row = self._row or {}
        self._attr_name = row.get("name") or row.get("host") or name or mac

    @property
    def _row(self) -> dict[str, Any] | None:
        clients = self.coordinator.data.clients
        return None if clients is None else clients.get(self._mac)

    @property
    def mac_address(self) -> str:
        return self._mac

    @property
    def unique_id(self) -> str:
        """The entry's and the client's: Home Assistant's own would be the
        MAC address alone, and two managers that both see one phone (a home
        and an office) would then quarrel over it."""
        return f"{self.coordinator.config_entry.entry_id}_{self._mac}"

    @property
    def is_connected(self) -> bool:
        return self._row is not None

    @property
    def hostname(self) -> str | None:
        return (self._row or {}).get("host") or None

    @property
    def ip_address(self) -> str | None:
        return (self._row or {}).get("address") or None

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        row = self._row
        if row is None:
            return {}
        ap = self.coordinator.data.aps.get(row.get("ap", "")) or {}
        said = {"access_point": ap.get("name") or row.get("ap")}
        said.update({name: row.get(key) for name, key in ATTRIBUTES if row.get(key) is not None})
        return said
