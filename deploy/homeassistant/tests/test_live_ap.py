"""Home Assistant's own core against a manager that has a real access point,
and a real client on its Wi-Fi. Skipped unless the environment names them:
no fixture stands in for either here, so what passes was seen, not made up.

    AEOLUS_LIVE_ADDRESS         the manager, as host:port
    AEOLUS_LIVE_FINGERPRINT     the manager's own word for its certificate
    AEOLUS_LIVE_ACCOUNT         an account whose only role is viewer
    AEOLUS_LIVE_PASSWORD_FILE   a file holding its password
    AEOLUS_LIVE_AP              the access point's name, as the manager has it
    AEOLUS_LIVE_CLIENT          the MAC of a client on that access point now
    AEOLUS_LIVE_SSID            the network that client is on
    AEOLUS_LIVE_WATCH           seconds to watch the access point for going
                                down and coming back (someone must make it:
                                `service aeolus stop`, then `start`, on it)

It changes nothing at the manager but the token it makes and revokes.
"""

from __future__ import annotations

import asyncio
import os
import time
from pathlib import Path

import pytest
import pytest_socket
from homeassistant.components.binary_sensor import BinarySensorDeviceClass
from homeassistant.config_entries import SOURCE_USER, ConfigEntryState
from homeassistant.core import HomeAssistant
from homeassistant.data_entry_flow import FlowResultType
from homeassistant.helpers import device_registry as dr
from homeassistant.helpers import entity_registry as er

from custom_components.aeolus_wifi_manager.api import parse_address
from custom_components.aeolus_wifi_manager.const import (
    CONF_ADDRESS,
    CONF_CONSIDER_HOME,
    CONF_FINGERPRINT,
    CONF_TRACK_CLIENTS,
    DOMAIN,
)

LIVE = os.environ.get("AEOLUS_LIVE_ADDRESS", "")
AP = os.environ.get("AEOLUS_LIVE_AP", "")
CLIENT = os.environ.get("AEOLUS_LIVE_CLIENT", "").lower()
pytestmark = pytest.mark.skipif(
    not (LIVE and AP), reason="names no manager with an access point: see this file's first lines"
)


@pytest.fixture
def manager_reachable(socket_enabled):
    """The harness lets a test reach this machine alone; a manager with a
    real access point is on the network, so its address is let through for
    the one test."""
    pytest_socket.socket_allow_hosts([parse_address(LIVE)[0], "127.0.0.1"], allow_unix_socket=True)


async def _added(hass: HomeAssistant, presence: bool):
    """The integration added as a person adds it, with presence as asked."""
    result = await hass.config_entries.flow.async_init(DOMAIN, context={"source": SOURCE_USER})
    result = await hass.config_entries.flow.async_configure(result["flow_id"], {CONF_ADDRESS: LIVE})
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {CONF_FINGERPRINT: os.environ["AEOLUS_LIVE_FINGERPRINT"]}
    )
    password = Path(os.environ["AEOLUS_LIVE_PASSWORD_FILE"]).read_text(encoding="utf-8").strip()
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {"account": os.environ["AEOLUS_LIVE_ACCOUNT"], "password": password}
    )
    assert result["type"] is FlowResultType.CREATE_ENTRY, result
    await hass.async_block_till_done(wait_background_tasks=True)
    entry = result["result"]
    assert entry.state is ConfigEntryState.LOADED
    if presence:
        result = await hass.config_entries.options.async_init(entry.entry_id)
        await hass.config_entries.options.async_configure(
            result["flow_id"], {CONF_TRACK_CLIENTS: True, CONF_CONSIDER_HOME: 180}
        )
        await hass.async_block_till_done(wait_background_tasks=True)
        assert entry.state is ConfigEntryState.LOADED
    return entry


def _of_ap(hass: HomeAssistant, entry) -> dict[str, er.RegistryEntry]:
    """The named access point's entities, by what each is."""
    devices = [d for d in dr.async_entries_for_config_entry(dr.async_get(hass), entry.entry_id) if d.name == AP]
    assert len(devices) == 1, f"no one device named {AP}"
    out = {}
    for e in er.async_entries_for_device(er.async_get(hass), devices[0].id, include_disabled_entities=True):
        out[e.original_device_class or e.translation_key or e.unique_id] = e
    return out


async def test_a_real_access_point_and_who_is_on_it(hass: HomeAssistant, manager_reachable) -> None:
    entry = await _added(hass, presence=bool(CLIENT))
    data = entry.runtime_data.data
    of = _of_ap(hass, entry)

    connected = hass.states.get(of[BinarySensorDeviceClass.CONNECTIVITY].entity_id)
    assert connected.state == "on", connected
    device = dr.async_get(hass).async_get(of[BinarySensorDeviceClass.CONNECTIVITY].device_id)
    assert device.model and device.sw_version
    print(f"\nreal: manager {data.version}; {AP}: {device.model} by {device.manufacturer}, connected {connected.state}")
    for key, e in sorted(of.items(), key=lambda kv: str(kv[0])):
        state = hass.states.get(e.entity_id)
        print(f"real:   {e.entity_id} = {state.state if state else 'not enabled'}")

    if not CLIENT:
        await hass.config_entries.async_remove(entry.entry_id)
        return

    # The manager counted it, and the count is the access point's too.
    assert data.clients_total and data.clients_total >= 1
    ap_id = next(i for i, a in data.aps.items() if a.get("name") == AP)
    assert data.clients_of.get(ap_id, 0) >= 1
    ap_clients = hass.states.get(of["clients"].entity_id)
    assert int(ap_clients.state) >= 1
    print(f"real: clients counted {data.clients_total}, on {AP} {ap_clients.state}, by band {data.clients_band}")

    # And with presence on, that client is home, on this access point.
    trackers = {
        e.unique_id.rpartition("_")[2]: e
        for e in er.async_entries_for_config_entry(er.async_get(hass), entry.entry_id)
        if e.domain == "device_tracker"
    }
    assert CLIENT in trackers, sorted(trackers)
    # A tracker nothing else knows the MAC of starts disabled, as Home
    # Assistant has it for every network scanner. Enabled, as a person would
    # from its page, it says home, and where.
    tracker = trackers[CLIENT]
    started_disabled = tracker.disabled_by is not None
    if started_disabled:
        er.async_get(hass).async_update_entity(tracker.entity_id, disabled_by=None)
        await hass.config_entries.async_reload(entry.entry_id)
        await hass.async_block_till_done(wait_background_tasks=True)
    state = hass.states.get(tracker.entity_id)
    assert state is not None and state.state == "home", state
    assert state.attributes["access_point"] == AP
    if ssid := os.environ.get("AEOLUS_LIVE_SSID"):
        assert state.attributes["network"] == ssid
    shown = {k: state.attributes.get(k) for k in ("access_point", "network", "band", "signal")}
    print(f"real: {CLIENT[:8]}:..:..:.. is {state.state} (tracker started {'disabled' if started_disabled else 'enabled'}): {shown}")

    assert await hass.config_entries.async_remove(entry.entry_id)
    await hass.async_block_till_done()


async def test_a_real_access_point_down_and_back(hass: HomeAssistant, manager_reachable) -> None:
    seconds = int(os.environ.get("AEOLUS_LIVE_WATCH", "0"))
    if not seconds:
        pytest.skip("names no time to watch for")
    entry = await _added(hass, presence=False)
    coordinator = entry.runtime_data
    of = _of_ap(hass, entry)
    entity = of[BinarySensorDeviceClass.CONNECTIVITY].entity_id
    down_count = next(
        e.entity_id
        for e in er.async_entries_for_config_entry(er.async_get(hass), entry.entry_id)
        if e.unique_id.endswith("_manager_access_points_down")
    )

    seen = [(time.time(), hass.states.get(entity).state)]
    print(f"\nwatch: {time.strftime('%H:%M:%S')} {entity} {seen[0][1]} (the integration asks every 30 s; here every 5 s)")
    end = time.time() + seconds
    while time.time() < end:
        await asyncio.sleep(5)
        await coordinator.async_refresh()
        await hass.async_block_till_done()
        now = hass.states.get(entity).state
        if now != seen[-1][1]:
            seen.append((time.time(), now))
            print(f"watch: {time.strftime('%H:%M:%S')} {entity} {now}; access points down: {hass.states.get(down_count).state}")
            if [s for _, s in seen] == ["on", "off", "on"]:
                break
    assert [s for _, s in seen] == ["on", "off", "on"], seen
    # The manager stayed reachable throughout: the access point was off, never
    # unavailable, which is what losing the manager would have looked like.
    assert coordinator.last_update_success

    assert await hass.config_entries.async_remove(entry.entry_id)
    await hass.async_block_till_done()
