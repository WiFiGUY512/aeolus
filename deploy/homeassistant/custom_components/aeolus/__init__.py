"""Aeolus: an OpenWrt Wi-Fi manager's access points and alerts, read-only.

This integration watches. It changes nothing on the manager or the access
points, and takes an account that may only view.
"""

from __future__ import annotations

import logging

import aiohttp

from homeassistant.const import Platform
from homeassistant.core import HomeAssistant, callback
from homeassistant.exceptions import ConfigEntryAuthFailed, ConfigEntryNotReady
from homeassistant.helpers import device_registry as dr, entity_registry as er
from homeassistant.helpers.aiohttp_client import async_create_clientsession

from .api import (
    AeolusClient,
    AeolusError,
    CertificateChanged,
    InvalidAuth,
    MustChangePassword,
    parse_address,
)
from .const import (
    CONF_ADDRESS,
    CONF_FINGERPRINT,
    CONF_TOKEN,
    CONF_TOKEN_ID,
    CONF_TRACK_CLIENTS,
    DOMAIN,
)
from .coordinator import AeolusConfigEntry, AeolusCoordinator

_LOGGER = logging.getLogger(__name__)

PLATFORMS = [Platform.BINARY_SENSOR, Platform.EVENT, Platform.SENSOR]


def platforms(entry: AeolusConfigEntry) -> list[Platform]:
    """Presence is a platform only where a person turned it on."""
    if entry.options.get(CONF_TRACK_CLIENTS, False):
        return [*PLATFORMS, Platform.DEVICE_TRACKER]
    return PLATFORMS


def make_client(hass: HomeAssistant, address: str, fingerprint: str, token: str | None = None) -> AeolusClient:
    """A client with a session of its own, which keeps no cookies."""
    host, port = parse_address(address)
    session = async_create_clientsession(hass, cookie_jar=aiohttp.DummyCookieJar())
    return AeolusClient(session, host, port, fingerprint, token)


async def async_setup_entry(hass: HomeAssistant, entry: AeolusConfigEntry) -> bool:
    """Set up one manager."""
    client = make_client(
        hass, entry.data[CONF_ADDRESS], entry.data[CONF_FINGERPRINT], entry.data[CONF_TOKEN]
    )
    try:
        await client.async_whoami()
    except (InvalidAuth, MustChangePassword) as err:
        raise ConfigEntryAuthFailed(
            translation_domain=DOMAIN, translation_key="token_refused"
        ) from err
    except CertificateChanged as err:
        raise ConfigEntryAuthFailed(
            translation_domain=DOMAIN,
            translation_key="certificate_changed",
            translation_placeholders={"fingerprint": str(err)},
        ) from err
    except AeolusError as err:
        raise ConfigEntryNotReady(
            translation_domain=DOMAIN,
            translation_key="cannot_connect",
            translation_placeholders={"error": str(err)},
        ) from err

    coordinator = AeolusCoordinator(hass, entry, client)
    await coordinator.async_config_entry_first_refresh()
    entry.runtime_data = coordinator

    # The devices are kept here, in one place, and before any entity is
    # made: the manager, and each access point as the manager names it now.
    # An access point renamed in Aeolus, or flashed, is renamed here too.
    registry = dr.async_get(hass)
    said: dict[str, tuple] = {}
    manager_device: list[str] = []

    @callback
    def keep_devices() -> None:
        data = coordinator.data
        if said.get("") != (data.version,):
            said[""] = (data.version,)
            manager_device[:] = [registry.async_get_or_create(
                config_entry_id=entry.entry_id,
                identifiers={(DOMAIN, entry.entry_id)},
                manufacturer="Aeolus",
                model="Wi-Fi manager",
                name=entry.title,
                sw_version=data.version,
                configuration_url=client.url,
            ).id]
        for ap_id, ap in data.aps.items():
            template = ap.get("template") or {}
            firmware = ap.get("firmware") or {}
            now = (ap.get("name"), template.get("model"), firmware.get("release"))
            if said.get(ap_id) == now:
                continue
            said[ap_id] = now
            # OpenWrt names a board by its maker and then its model ("Arista
            # C-200", "OpenWrt One"): the first word is the make. A board
            # named in one word is its model alone.
            make, _, model = (now[1] or "").partition(" ")
            device = registry.async_get_or_create(
                config_entry_id=entry.entry_id,
                identifiers={(DOMAIN, ap_id)},
                name=now[0] or ap_id,
                manufacturer=make if model else None,
                model=model or make or (firmware.get("runs") or {}).get("board"),
                sw_version=now[2],
                configuration_url=client.url,
            )
            # Reached by way of the manager. Said by the manager device's
            # own ID, which every Home Assistant release this runs on takes.
            if device.via_device_id != manager_device[0]:
                registry.async_update_device(device.id, via_device_id=manager_device[0])

    keep_devices()
    entry.async_on_unload(coordinator.async_add_listener(keep_devices))

    if not coordinator.track_clients:
        # Turned off, it leaves nothing of anyone behind.
        entities = er.async_get(hass)
        for known in er.async_entries_for_config_entry(entities, entry.entry_id):
            if known.domain == Platform.DEVICE_TRACKER:
                entities.async_remove(known.entity_id)

    await hass.config_entries.async_forward_entry_setups(entry, platforms(entry))
    return True


async def async_unload_entry(hass: HomeAssistant, entry: AeolusConfigEntry) -> bool:
    """Unload one manager."""
    loaded = [*PLATFORMS, Platform.DEVICE_TRACKER] if entry.runtime_data.track_clients else PLATFORMS
    return await hass.config_entries.async_unload_platforms(entry, loaded)


async def async_remove_entry(hass: HomeAssistant, entry: AeolusConfigEntry) -> None:
    """Revoke the token this entry made, so none is left behind."""
    token_id = entry.data.get(CONF_TOKEN_ID)
    if not token_id:
        return
    try:
        client = make_client(
            hass, entry.data[CONF_ADDRESS], entry.data[CONF_FINGERPRINT], entry.data[CONF_TOKEN]
        )
        await client.async_revoke_token(token_id)
    except AeolusError as err:
        _LOGGER.warning(
            "The token Home Assistant used could not be revoked (%s). Revoke it in Aeolus, "
            "under Admin, on the account's page",
            err,
        )


async def async_remove_config_entry_device(
    hass: HomeAssistant, entry: AeolusConfigEntry, device: dr.DeviceEntry
) -> bool:
    """An access point's device may be removed by hand once the manager no
    longer lists it. The manager's own goes with the integration."""
    listed = entry.runtime_data.data.aps
    return not any(
        domain == DOMAIN and (ident in listed or ident == entry.entry_id)
        for domain, ident in device.identifiers
    )
