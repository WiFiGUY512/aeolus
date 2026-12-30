"""An event each time the manager raises a new alert: what automations wait for."""

from __future__ import annotations

from homeassistant.components.event import EventEntity
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers.entity_platform import AddConfigEntryEntitiesCallback

from .const import SEVERITIES
from .coordinator import AeolusConfigEntry, AeolusCoordinator
from .entity import AeolusManagerEntity

# What of an alert is handed to an automation. A table: add a name to hand
# over more.
ALERT_FIELDS = ("ap", "name", "kind", "key", "short", "message", "since")


async def async_setup_entry(
    hass: HomeAssistant,
    entry: AeolusConfigEntry,
    async_add_entities: AddConfigEntryEntitiesCallback,
) -> None:
    """One event entity for the manager."""
    async_add_entities([AlertEvent(entry.runtime_data)])


class AlertEvent(AeolusManagerEntity, EventEntity):
    """Fires once for each alert that was not there at the poll before."""

    _attr_event_types = list(SEVERITIES)

    def __init__(self, coordinator: AeolusCoordinator) -> None:
        super().__init__(coordinator, "alert")

    @property
    def available(self) -> bool:
        """Always: it says what happened, not what is. So an automation is
        not set off by the manager going away and coming back, and an alert
        raised meanwhile fires when the manager is back."""
        return True

    @callback
    def _handle_coordinator_update(self) -> None:
        # Home Assistant calls this for a failed poll too, with the data of
        # the poll before: its new alerts were fired then.
        if not self.coordinator.last_update_success:
            super()._handle_coordinator_update()
            return
        for alert in self.coordinator.data.new_alerts:
            severity = alert.get("severity")
            if severity not in SEVERITIES:
                continue
            self._trigger_event(severity, {k: alert.get(k) for k in ALERT_FIELDS if alert.get(k) is not None})
            # Written once for each, so two alerts at one poll are two events.
            self.async_write_ha_state()
        super()._handle_coordinator_update()
