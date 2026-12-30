"""What Home Assistant shows of a manager, and what it does when the manager changes."""

from __future__ import annotations

from datetime import timedelta

import aiohttp
from homeassistant.config_entries import ConfigEntryState
from homeassistant.const import EVENT_STATE_CHANGED
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers import device_registry as dr, entity_registry as er
from homeassistant.util import dt as dt_util
from pytest_homeassistant_custom_component.common import async_fire_time_changed

from custom_components.aeolus_wifi_manager import async_remove_config_entry_device
from custom_components.aeolus_wifi_manager.const import DOMAIN
from custom_components.aeolus_wifi_manager.diagnostics import async_get_config_entry_diagnostics

from .conftest import ADDRESS, BASE, FINGERPRINT, TOKEN, TOKEN_ID

STAGE = "ap-001122334405"


async def _setup(hass: HomeAssistant, entry) -> None:
    assert await hass.config_entries.async_setup(entry.entry_id)
    await hass.async_block_till_done()


def _device(registry: dr.DeviceRegistry, entry, ident: str):
    """A device of the entry, asked for as this Home Assistant release has it."""
    if hasattr(registry, "async_get_device_by_identifier"):
        return registry.async_get_device_by_identifier((DOMAIN, ident), entry.entry_id)
    return registry.async_get_device(identifiers={(DOMAIN, ident)})


async def _poll(hass: HomeAssistant, seconds: int = 31) -> None:
    async_fire_time_changed(hass, dt_util.utcnow() + timedelta(seconds=seconds))
    await hass.async_block_till_done(wait_background_tasks=True)


def _entity(hass: HomeAssistant, platform: str, unique_suffix: str) -> str:
    reg = er.async_get(hass)
    found = [e.entity_id for e in reg.entities.values() if e.platform == DOMAIN and e.domain == platform and e.unique_id.endswith(unique_suffix)]
    assert len(found) == 1, (platform, unique_suffix, found)
    return found[0]


async def test_the_hotel_as_home_assistant_shows_it(hass, manager, entry) -> None:
    await _setup(hass, entry)
    assert entry.state is ConfigEntryState.LOADED
    # Every read carried the token, and no request anything else.
    for call in manager.mocker.mock_calls:
        assert call[3]["Authorization"] == f"Bearer {TOKEN}"
        assert call[0] == "GET"

    devices = dr.async_entries_for_config_entry(dr.async_get(hass), entry.entry_id)
    assert sorted(d.name for d in devices) == ["Ballroom", "Lobby", "Reception", "Stage", "Terrace", "Tideway Hotel"]
    stage = next(d for d in devices if d.name == "Stage")
    assert (stage.manufacturer, stage.model) == ("Arista", "C-360") and stage.sw_version.startswith("SNAPSHOT-")

    assert hass.states.get(_entity(hass, "sensor", "manager_access_points")).state == "5"
    assert hass.states.get(_entity(hass, "sensor", "manager_access_points_down")).state == "0"
    assert hass.states.get(_entity(hass, "sensor", "manager_alerts_warning")).state == "2"
    assert hass.states.get(_entity(hass, "sensor", "manager_alerts_critical")).state == "0"
    assert hass.states.get(_entity(hass, "binary_sensor", "manager_attention")).state == "on"

    assert hass.states.get(_entity(hass, "binary_sensor", f"{STAGE}_connected")).state == "on"
    attention = hass.states.get(_entity(hass, "binary_sensor", f"{STAGE}_attention"))
    assert attention.state == "on" and attention.attributes["count"] == 1
    assert "evil twin" in attention.attributes["alerts"][0]
    lobby = hass.states.get(_entity(hass, "binary_sensor", "ap-001122334401_attention"))
    assert lobby.state == "off"
    assert hass.states.get(_entity(hass, "sensor", f"{STAGE}_config")).state == "ready"
    assert hass.states.get(_entity(hass, "binary_sensor", f"{STAGE}_in_sync")).state == "on"


async def test_an_access_point_down_and_back(hass, manager, entry) -> None:
    await _setup(hass, entry)
    connected = _entity(hass, "binary_sensor", f"{STAGE}_connected")
    manager.alive = {"down": {STAGE: "2026-12-21T03:00:00Z"}}
    manager.say()
    await _poll(hass)
    state = hass.states.get(connected)
    assert state.state == "off" and state.attributes["down_since"] == "2026-12-21T03:00:00Z"
    assert hass.states.get(_entity(hass, "sensor", "manager_access_points_down")).state == "1"
    manager.alive = {"down": {}}
    manager.say()
    await _poll(hass)
    assert hass.states.get(connected).state == "on"


async def test_a_new_alert_fires_once_and_old_ones_never(hass, manager, entry) -> None:
    await _setup(hass, entry)
    event = _entity(hass, "event", "manager_alert")
    # The two alerts that were there at the start announced nothing.
    assert hass.states.get(event).state == "unknown"
    new = {
        "ap": "ap-001122334401", "name": "Lobby", "severity": "critical", "kind": "ap-down",
        "key": "ap-down", "short": "down", "message": "Lobby has not called for 5 minutes",
        "since": "2026-12-21T03:01:00Z",
    }
    manager.alerts = {"alerts": [new, *manager.alerts["alerts"]], "counts": {**manager.alerts["counts"], "critical": 1}}
    manager.say()
    await _poll(hass)
    state = hass.states.get(event)
    fired = state.state
    assert fired != "unknown"
    assert state.attributes["event_type"] == "critical"
    assert state.attributes["name"] == "Lobby" and state.attributes["kind"] == "ap-down"
    # Still there at the next poll: not said twice.
    await _poll(hass)
    assert hass.states.get(event).state == fired
    assert hass.states.get(_entity(hass, "sensor", "manager_alerts_critical")).state == "1"


async def test_a_failed_poll_does_not_fire_the_last_alerts_again(hass, manager, entry) -> None:
    await _setup(hass, entry)
    event = _entity(hass, "event", "manager_alert")
    fired: list[str] = []

    @callback
    def heard(e) -> None:
        if e.data["entity_id"] == event:
            fired.append(e.data["new_state"].attributes["name"])

    hass.bus.async_listen(EVENT_STATE_CHANGED, heard)
    lobby = {"ap": "ap-001122334401", "name": "Lobby", "severity": "critical", "kind": "ap-down", "key": "ap-down", "message": "down"}
    manager.alerts = {"alerts": [lobby, *manager.alerts["alerts"]], "counts": manager.alerts["counts"]}
    manager.say()
    await _poll(hass)
    assert fired == ["Lobby"]
    # The manager stops answering right after the poll that brought it.
    manager.status = 503
    manager.say()
    await _poll(hass)
    assert not entry.runtime_data.last_update_success
    assert fired == ["Lobby"]
    # Back, with one more raised meanwhile: that one fires, and only that one.
    stage = {"ap": STAGE, "name": "Stage", "severity": "warning", "kind": "busy", "key": "busy:5g", "message": "busy"}
    manager.alerts = {"alerts": [stage, *manager.alerts["alerts"]], "counts": manager.alerts["counts"]}
    manager.status = 200
    manager.say()
    await _poll(hass, 120)
    assert entry.runtime_data.last_update_success
    assert fired == ["Lobby", "Stage"]


async def test_an_alert_in_maintenance_or_in_hand_is_not_attention(hass, manager, entry) -> None:
    for a in manager.alerts["alerts"]:
        a["maintenance"] = "in maintenance until 04:00"
    manager.alerts["counts"] = {"critical": 0, "warning": 0, "info": 0, "maintenance": 2, "acknowledged": 0}
    manager.say()
    await _setup(hass, entry)
    assert hass.states.get(_entity(hass, "binary_sensor", f"{STAGE}_attention")).state == "off"
    assert hass.states.get(_entity(hass, "binary_sensor", "manager_attention")).state == "off"


async def test_a_new_access_point_appears_and_a_gone_one_is_unavailable(hass, manager, entry) -> None:
    await _setup(hass, entry)
    added = {**manager.aps["aps"][0], "id": "ap-0011223344ff", "name": "Pool bar", "ancestry": ["demo", "pavilion", "ap-0011223344ff"]}
    manager.aps = {"aps": [*manager.aps["aps"][1:], added]}
    manager.say()
    await _poll(hass)
    assert hass.states.get(_entity(hass, "binary_sensor", "ap-0011223344ff_connected")).state == "on"
    assert hass.states.get(_entity(hass, "binary_sensor", "ap-001122334401_connected")).state == "unavailable"
    assert hass.states.get(_entity(hass, "sensor", "manager_access_points")).state == "5"


async def test_the_manager_away_then_back(hass, manager, entry, aioclient_mock) -> None:
    await _setup(hass, entry)
    connected = _entity(hass, "binary_sensor", f"{STAGE}_connected")
    aioclient_mock.clear_requests()
    for path in ("/v1/aps", "/v1/aps/alive", "/v1/alerts"):
        aioclient_mock.get(f"{BASE}{path}", exc=aiohttp.ClientConnectionError("refused"))
    await _poll(hass)
    # Unknown, not "disconnected": Home Assistant cannot say what it cannot see.
    assert hass.states.get(connected).state == "unavailable"
    manager.say()
    # Away, it is asked less often: the next asking is a minute on.
    await _poll(hass, 61)
    assert hass.states.get(connected).state == "on"


async def test_a_refused_token_asks_to_sign_in_again(hass, manager, entry, fingerprint_shown) -> None:
    await _setup(hass, entry)
    manager.status = 401
    manager.say()
    await _poll(hass)
    flows = hass.config_entries.flow.async_progress_by_handler(DOMAIN)
    assert [f["context"]["source"] for f in flows] == ["reauth"]


async def test_another_certificate_is_never_trusted_by_itself(
    hass, manager, entry, aioclient_mock, fingerprint_shown
) -> None:
    await _setup(hass, entry)
    aioclient_mock.clear_requests()
    for path in ("/v1/aps", "/v1/aps/alive", "/v1/alerts", "/v1/whoami", "/v1/summary", "/v1/trees/locations"):
        aioclient_mock.get(
            f"{BASE}{path}",
            exc=aiohttp.ServerFingerprintMismatch(b"\xab" * 32, b"\xcd" * 32, "manager.example", 8443),
        )
    await _poll(hass)
    assert hass.states.get(_entity(hass, "binary_sensor", f"{STAGE}_connected")).state == "unavailable"
    flows = hass.config_entries.flow.async_progress_by_handler(DOMAIN)
    assert [f["context"]["source"] for f in flows] == ["reauth"]


async def test_removing_it_revokes_its_token(hass, manager, entry) -> None:
    await _setup(hass, entry)
    await hass.config_entries.async_remove(entry.entry_id)
    await hass.async_block_till_done()
    assert len(manager.asked("DELETE", f"/v1/tokens/{TOKEN_ID}")) == 1


async def test_two_alerts_at_one_poll_are_two_events(hass, manager, entry) -> None:
    await _setup(hass, entry)
    event = _entity(hass, "event", "manager_alert")
    fired: list[str] = []

    @callback
    def heard(e) -> None:
        if e.data["entity_id"] == event:
            fired.append(e.data["new_state"].attributes["name"])

    hass.bus.async_listen(EVENT_STATE_CHANGED, heard)
    one = {"ap": "ap-001122334401", "name": "Lobby", "severity": "critical", "kind": "ap-down", "key": "ap-down", "message": "down"}
    two = {"ap": "ap-001122334402", "name": "Reception", "severity": "warning", "kind": "busy", "key": "busy:5g", "message": "busy"}
    manager.alerts = {"alerts": [one, two, *manager.alerts["alerts"]], "counts": manager.alerts["counts"]}
    manager.say()
    await _poll(hass)
    assert fired == ["Lobby", "Reception"]


async def test_an_access_point_renamed_or_flashed_is_so_here_too(hass, manager, entry) -> None:
    await _setup(hass, entry)
    registry = dr.async_get(hass)
    stage = _device(registry, entry, STAGE)
    assert stage.name == "Stage"
    for ap in manager.aps["aps"]:
        if ap["id"] == STAGE:
            ap["name"] = "Main stage"
            ap["firmware"] = {**ap["firmware"], "release": "25.12.9"}
    manager.whoami = {**manager.whoami, "version": "v9.9.9"}
    manager.say()
    await _poll(hass)
    stage = _device(registry, entry, STAGE)
    assert stage.name == "Main stage" and stage.sw_version == "25.12.9"
    # The entity keeps its ID: automations written against it still hold.
    assert hass.states.get("binary_sensor.stage_connected") is not None
    assert _device(registry, entry, entry.entry_id).sw_version == "v9.9.9"


async def test_only_a_gone_access_points_device_can_be_removed(hass, manager, entry) -> None:
    await _setup(hass, entry)
    registry = dr.async_get(hass)
    the_manager = _device(registry, entry, entry.entry_id)
    stage = _device(registry, entry, STAGE)
    assert not await async_remove_config_entry_device(hass, entry, the_manager)
    assert not await async_remove_config_entry_device(hass, entry, stage)
    manager.aps = {"aps": [ap for ap in manager.aps["aps"] if ap["id"] != STAGE]}
    manager.say()
    await _poll(hass)
    assert await async_remove_config_entry_device(hass, entry, stage)


async def test_diagnostics_say_no_secret_and_name_no_device(hass, manager, entry) -> None:
    await _setup(hass, entry)
    said = str(await async_get_config_entry_diagnostics(hass, entry))
    for private in (TOKEN, TOKEN_ID, FINGERPRINT, ADDRESS.split(":")[0], "001122334405", "aa:bb:cc", "homeassistant"):
        assert private not in said, private
    # What a bug report needs is still there.
    assert "Arista C-360" in said and "'warning': 2" in said


async def test_diagnostics_say_nothing_a_person_typed_on_an_alert(hass, manager, entry) -> None:
    in_hand, set_aside = manager.alerts["alerts"]
    in_hand["acknowledged"] = {"by": "j.doe", "at": "2026-12-21T03:10:00Z", "note": "calling the electrician"}
    set_aside["maintenance"] = "in maintenance: moving the bar"
    manager.say()
    await _setup(hass, entry)
    said = await async_get_config_entry_diagnostics(hass, entry)
    for private in ("j.doe", "electrician", "moving the bar"):
        assert private not in str(said), private
    # That each is set aside is still seen, and how.
    first, second = said["alerts"]
    assert "acknowledged" in first and "maintenance" not in first
    assert "maintenance" in second and "acknowledged" not in second
