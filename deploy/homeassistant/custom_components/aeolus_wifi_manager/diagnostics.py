"""Diagnostics: what the manager last said, with what is private taken out."""

from __future__ import annotations

from typing import Any

from homeassistant.components.diagnostics import async_redact_data
from homeassistant.core import HomeAssistant

from .const import CONF_ACCOUNT, CONF_ADDRESS, CONF_FINGERPRINT, CONF_TOKEN, CONF_TOKEN_ID
from .coordinator import AeolusConfigEntry

REDACT_ENTRY = {CONF_TOKEN, CONF_TOKEN_ID, CONF_ACCOUNT, CONF_ADDRESS, CONF_FINGERPRINT}
# An alert's words can name clients and networks; an access point's row,
# the address it called from; and an access point's ID is its MAC address.
# Who took an alert in hand and their note, and why an access point is in
# maintenance, are a person's name and words.
REDACT_DATA = {"source", "message", "short", "key", "id", "ap", "ancestry", "acknowledged", "maintenance"}


async def async_get_config_entry_diagnostics(hass: HomeAssistant, entry: AeolusConfigEntry) -> dict[str, Any]:
    """What a bug report needs, and no secret."""
    data = entry.runtime_data.data
    return {
        "entry": async_redact_data(dict(entry.data), REDACT_ENTRY),
        "manager_version": data.version,
        "aps": async_redact_data(list(data.aps.values()), REDACT_DATA),
        "down": len(data.down),
        "counts": data.counts,
        "clients": {"total": data.clients_total, "band": data.clients_band, "access_points_counted": len(data.clients_of)},
        # Who the clients are is never put here, tracked or not.
        "tracking_clients": data.clients is not None,
        "alerts": async_redact_data(data.alerts, REDACT_DATA),
    }
