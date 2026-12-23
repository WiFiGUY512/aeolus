"""How many clients are on, which is always said; and which ones, which is
said only where a person turned it on."""

from __future__ import annotations

from datetime import timedelta

import aiohttp
from homeassistant.core import HomeAssistant
from homeassistant.data_entry_flow import FlowResultType
from homeassistant.helpers import device_registry as dr, entity_registry as er
from homeassistant.util import dt as dt_util
from pytest_homeassistant_custom_component.common import MockConfigEntry, async_fire_time_changed

from custom_components.aeolus_wifi_manager.const import CONF_CONSIDER_HOME, CONF_TRACK_CLIENTS
from custom_components.aeolus_wifi_manager.diagnostics import async_get_config_entry_diagnostics

from .conftest import BASE, load
from .test_entities import _entity, _poll, _setup

TABLET = "02:00:00:00:01:08"  # the demo's Galaxy-Tab, on Reception


async def _tick(hass: HomeAssistant, freezer, seconds: int = 31) -> None:
    """A poll, with the clock moved: presence counts real seconds."""
    freezer.tick(timedelta(seconds=seconds))
    async_fire_time_changed(hass)
    await hass.async_block_till_done(wait_background_tasks=True)


def _trackers(hass: HomeAssistant, entry) -> list[er.RegistryEntry]:
    return [
        e
        for e in er.async_entries_for_config_entry(er.async_get(hass), entry.entry_id)
        if e.domain == "device_tracker"
    ]


def _asked_for_clients(manager) -> int:
    return len([c for c in manager.mocker.mock_calls if "of=clients" in str(c[1])])


async def _turn_on(hass: HomeAssistant, entry, consider_home: int = 180) -> None:
    result = await hass.config_entries.options.async_init(entry.entry_id)
    assert result["type"] is FlowResultType.FORM and result["step_id"] == "init"
    result = await hass.config_entries.options.async_configure(
        result["flow_id"], {CONF_TRACK_CLIENTS: True, CONF_CONSIDER_HOME: consider_home}
    )
    assert result["type"] is FlowResultType.CREATE_ENTRY
    await hass.async_block_till_done(wait_background_tasks=True)


def _know(hass: HomeAssistant, mac: str) -> None:
    """Home Assistant already knows this device, from some other integration."""
    other = MockConfigEntry(domain="other")
    other.add_to_hass(hass)
    dr.async_get(hass).async_get_or_create(
        config_entry_id=other.entry_id, connections={(dr.CONNECTION_NETWORK_MAC, mac)}, name="Kitchen tablet"
    )


async def test_how_many_are_on_is_said_without_asking_who(hass, manager, entry) -> None:
    await _setup(hass, entry)
    total = hass.states.get(_entity(hass, "sensor", "manager_clients"))
    assert total.state == "24"
    assert total.attributes["on_2g"] == 11 and total.attributes["on_5g"] == 12 and total.attributes["on_6g"] == 1
    assert hass.states.get(_entity(hass, "sensor", "ap-001122334402_clients")).state == "8"
    assert hass.states.get(_entity(hass, "sensor", "ap-001122334404_clients")).state == "2"
    # Nobody's device was asked after, and nobody has a tracker.
    assert _asked_for_clients(manager) == 0
    assert _trackers(hass, entry) == []


async def test_a_manager_with_no_summaries_still_shows_the_rest(hass, manager, entry) -> None:
    manager.summary_status = 404
    manager.say()
    await _setup(hass, entry)
    assert hass.states.get(_entity(hass, "sensor", "manager_clients")).state == "unknown"
    assert hass.states.get(_entity(hass, "sensor", "ap-001122334402_clients")).state == "unknown"
    assert hass.states.get(_entity(hass, "sensor", "manager_access_points")).state == "5"
    assert hass.states.get(_entity(hass, "binary_sensor", "ap-001122334402_connected")).state == "on"


async def test_a_manager_that_cannot_count_says_unknown_not_none(hass, manager, entry) -> None:
    manager.summary_aps = {**manager.summary_aps, "counts": None, "warning": "too much to read at once"}
    manager.say()
    await _setup(hass, entry)
    assert hass.states.get(_entity(hass, "sensor", "manager_clients")).state == "unknown"


async def test_the_manager_away_is_asked_less_often_and_then_as_before(hass, manager, entry, aioclient_mock) -> None:
    await _setup(hass, entry)
    coordinator = entry.runtime_data
    assert coordinator.update_interval == timedelta(seconds=30)
    aioclient_mock.clear_requests()
    for path in ("/v1/aps", "/v1/aps/alive", "/v1/alerts", "/v1/whoami", "/v1/summary"):
        aioclient_mock.get(f"{BASE}{path}", exc=aiohttp.ClientConnectionError("refused"))
    waits = []
    for _ in range(6):
        async_fire_time_changed(hass, dt_util.utcnow() + coordinator.update_interval + timedelta(seconds=1))
        await hass.async_block_till_done(wait_background_tasks=True)
        waits.append(int(coordinator.update_interval.total_seconds()))
    assert waits == [60, 120, 240, 300, 300, 300]
    manager.say()
    async_fire_time_changed(hass, dt_util.utcnow() + timedelta(seconds=301))
    await hass.async_block_till_done(wait_background_tasks=True)
    assert coordinator.update_interval == timedelta(seconds=30)
    assert hass.states.get(_entity(hass, "sensor", "manager_clients")).state == "24"


async def test_presence_turned_on_makes_trackers_that_start_disabled(hass, manager, entry) -> None:
    _know(hass, TABLET)
    await _setup(hass, entry)
    await _turn_on(hass, entry)
    assert _asked_for_clients(manager) >= 1
    trackers = _trackers(hass, entry)
    assert len(trackers) == 24
    assert all(t.unique_id.startswith(f"{entry.entry_id}_") for t in trackers)
    # Only the device Home Assistant already knew is on by itself.
    assert [t.unique_id.rpartition("_")[2] for t in trackers if not t.disabled] == [TABLET]
    tablet = next(t for t in trackers if not t.disabled)
    state = hass.states.get(tablet.entity_id)
    assert state.state == "home"
    assert state.attributes["access_point"] == "Reception"
    assert state.attributes["network"] == "Tideway Staff" and state.attributes["band"] == "5g"
    # Where it has been and what it does are not said.
    assert not {"rx_bytes", "first_seen", "recent", "os", "kind"} & set(state.attributes)


async def test_gone_for_a_moment_is_not_gone_and_gone_is(hass, manager, entry, freezer) -> None:
    _know(hass, TABLET)
    await _setup(hass, entry)
    await _turn_on(hass, entry, consider_home=120)
    tablet = next(t for t in _trackers(hass, entry) if not t.disabled).entity_id
    manager.summary_clients = {
        **manager.summary_clients,
        "rows": [r for r in manager.summary_clients["rows"] if r["mac"] != TABLET],
    }
    manager.say()
    await _tick(hass, freezer)
    await _tick(hass, freezer)
    # Unseen for a minute, of the two it is allowed.
    assert hass.states.get(tablet).state == "home"
    # The manager cannot say for three minutes: that time is nobody's absence.
    manager.summary_status = 404
    manager.say()
    for _ in range(6):
        await _tick(hass, freezer)
    assert hass.states.get(tablet).state == "home"
    manager.summary_status = 200
    manager.say()
    await _tick(hass, freezer)
    assert hass.states.get(tablet).state == "home"
    await _tick(hass, freezer)
    await _tick(hass, freezer)
    state = hass.states.get(tablet)
    assert state.state == "not_home" and "access_point" not in state.attributes
    # And it is home again when an access point has it.
    manager.summary_clients = load("summary_clients.json")
    manager.say()
    await _tick(hass, freezer)
    assert hass.states.get(tablet).state == "home"


async def test_trackers_are_kept_over_a_restart_and_removed_when_turned_off(hass, manager, entry) -> None:
    _know(hass, TABLET)
    await _setup(hass, entry)
    await _turn_on(hass, entry)
    tablet = next(t for t in _trackers(hass, entry) if not t.disabled).entity_id
    # A restart while the tablet is away: it is still someone's "not home".
    manager.summary_clients = {**manager.summary_clients, "rows": []}
    manager.say()
    await hass.config_entries.async_reload(entry.entry_id)
    await hass.async_block_till_done(wait_background_tasks=True)
    assert hass.states.get(tablet).state == "not_home"
    assert len(_trackers(hass, entry)) == 24

    result = await hass.config_entries.options.async_init(entry.entry_id)
    await hass.config_entries.options.async_configure(
        result["flow_id"], {CONF_TRACK_CLIENTS: False, CONF_CONSIDER_HOME: 180}
    )
    await hass.async_block_till_done(wait_background_tasks=True)
    assert _trackers(hass, entry) == []
    assert hass.states.get(tablet) is None
    before = _asked_for_clients(manager)
    await _poll(hass)
    assert _asked_for_clients(manager) == before


async def test_diagnostics_never_name_a_client(hass, manager, entry) -> None:
    await _setup(hass, entry)
    await _turn_on(hass, entry)
    said = str(await async_get_config_entry_diagnostics(hass, entry))
    for private in (TABLET, "Galaxy-Tab", "198.51.100", "02:00:00"):
        assert private not in said, private
    assert "'tracking_clients': True" in said and "'total': 24" in said
