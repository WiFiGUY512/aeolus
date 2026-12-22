"""The two blueprints, run as Home Assistant runs a blueprint."""

from __future__ import annotations

from contextlib import contextmanager
from datetime import timedelta
from pathlib import Path
from unittest.mock import patch

import aiohttp
from homeassistant.components import automation
from homeassistant.components.blueprint import models
from homeassistant.core import HomeAssistant, callback
from homeassistant.setup import async_setup_component
from homeassistant.util import yaml as yaml_util
from pytest_homeassistant_custom_component.common import async_fire_time_changed, async_mock_service

from .conftest import BASE
from .test_entities import STAGE, _poll, _setup

BLUEPRINTS = Path(__file__).parent.parent / "blueprints" / "automation"


@contextmanager
def blueprints_from_the_repository():
    """Home Assistant reads blueprints from its own config folder: here it
    is handed the repository's files for the paths under aeolus/."""
    orig = models.DomainBlueprints._load_blueprint

    @callback
    def load(self, path):
        if not str(path).startswith("aeolus/"):
            return orig(self, path)
        return models.Blueprint(
            yaml_util.load_yaml(str(BLUEPRINTS / path)),
            expected_domain=self.domain,
            path=path,
            schema=automation.config.AUTOMATION_BLUEPRINT_SCHEMA,
        )

    with patch("homeassistant.components.blueprint.models.DomainBlueprints._load_blueprint", load):
        yield


async def _automate(hass: HomeAssistant, path: str, inputs: dict) -> None:
    with blueprints_from_the_repository():
        assert await async_setup_component(
            hass, "automation", {"automation": {"use_blueprint": {"path": f"aeolus/{path}", "input": inputs}}}
        )
        await hass.async_block_till_done()
    assert len(hass.states.async_entity_ids("automation")) == 1


async def _later(hass: HomeAssistant, freezer, **how_long) -> None:
    freezer.tick(timedelta(**how_long))
    async_fire_time_changed(hass)
    await hass.async_block_till_done(wait_background_tasks=True)


async def test_down_tells_after_the_wait_and_back_only_where_told(hass, manager, entry, freezer) -> None:
    await _setup(hass, entry)
    told = async_mock_service(hass, "persistent_notification", "create")
    await _automate(
        hass,
        "access_point_down.yaml",
        {"access_points": ["binary_sensor.stage_connected", "binary_sensor.lobby_connected"]},
    )

    # A restart: down for a minute, then back. Nothing is said, either way.
    manager.alive = {"down": {STAGE: "2026-12-21T03:00:00Z"}}
    manager.say()
    await _later(hass, freezer, seconds=31)
    assert hass.states.get("binary_sensor.stage_connected").state == "off"
    manager.alive = {"down": {}}
    manager.say()
    await _later(hass, freezer, seconds=31)
    assert hass.states.get("binary_sensor.stage_connected").state == "on"
    assert told == []

    # Down and staying down: told once, after five minutes.
    manager.alive = {"down": {STAGE: "2026-12-21T03:10:00Z"}}
    manager.say()
    await _later(hass, freezer, seconds=31)
    await _later(hass, freezer, minutes=3)
    assert told == []
    await _later(hass, freezer, minutes=3)
    assert [c.data["title"] for c in told] == ["Wi-Fi: Stage is down"]
    assert "2026-12-21T03:10:00Z" in told[0].data["message"]

    # Back: said, in the same notification's place.
    manager.alive = {"down": {}}
    manager.say()
    await _later(hass, freezer, seconds=31)
    assert [c.data["title"] for c in told] == ["Wi-Fi: Stage is down", "Wi-Fi: Stage is back"]
    assert told[0].data["notification_id"] == told[1].data["notification_id"]


async def test_the_manager_away_is_not_every_access_point_down(hass, manager, entry, freezer, aioclient_mock) -> None:
    await _setup(hass, entry)
    told = async_mock_service(hass, "persistent_notification", "create")
    await _automate(hass, "access_point_down.yaml", {"access_points": ["binary_sensor.stage_connected"]})
    aioclient_mock.clear_requests()
    for path in ("/v1/aps", "/v1/aps/alive", "/v1/alerts", "/v1/whoami", "/v1/summary"):
        aioclient_mock.get(f"{BASE}{path}", exc=aiohttp.ClientConnectionError("refused"))
    await _later(hass, freezer, seconds=31)
    assert hass.states.get("binary_sensor.stage_connected").state == "unavailable"
    await _later(hass, freezer, minutes=20)
    manager.say()
    await _later(hass, freezer, minutes=6)
    assert hass.states.get("binary_sensor.stage_connected").state == "on"
    assert told == []


async def test_a_new_alert_of_a_chosen_severity_tells_once(hass, manager, entry, aioclient_mock) -> None:
    await _setup(hass, entry)
    told = async_mock_service(hass, "persistent_notification", "create")
    await _automate(hass, "new_alert.yaml", {"alert_event": "event.tideway_hotel_alert"})

    warning = {"ap": "ap-001122334402", "name": "Reception", "severity": "warning", "kind": "busy", "key": "busy:5g", "message": "5 GHz is busy"}
    manager.alerts = {"alerts": [warning, *manager.alerts["alerts"]], "counts": manager.alerts["counts"]}
    manager.say()
    await _poll(hass)
    assert told == []  # warnings were not chosen

    # The manager goes away, raises a critical alert meanwhile, and is back.
    aioclient_mock.clear_requests()
    for path in ("/v1/aps", "/v1/aps/alive", "/v1/alerts", "/v1/whoami", "/v1/summary"):
        aioclient_mock.get(f"{BASE}{path}", exc=aiohttp.ClientConnectionError("refused"))
    await _poll(hass)
    assert told == []  # going away sets nothing off
    critical = {"ap": "ap-001122334401", "name": "Lobby", "severity": "critical", "kind": "ap-down", "key": "ap-down", "message": "Lobby has not called for 5 minutes"}
    manager.alerts = {"alerts": [critical, *manager.alerts["alerts"]], "counts": manager.alerts["counts"]}
    manager.say()
    await _poll(hass, 61)
    assert [(c.data["title"], c.data["message"]) for c in told] == [("Wi-Fi: Lobby", "Lobby has not called for 5 minutes")]
    await _poll(hass)
    assert len(told) == 1


async def test_both_severities_chosen(hass, manager, entry) -> None:
    await _setup(hass, entry)
    told = async_mock_service(hass, "persistent_notification", "create")
    await _automate(
        hass, "new_alert.yaml", {"alert_event": "event.tideway_hotel_alert", "severities": ["critical", "warning"]}
    )
    warning = {"ap": "ap-001122334402", "name": "Reception", "severity": "warning", "kind": "busy", "key": "busy:5g", "message": "5 GHz is busy"}
    manager.alerts = {"alerts": [warning, *manager.alerts["alerts"]], "counts": manager.alerts["counts"]}
    manager.say()
    await _poll(hass)
    assert [c.data["title"] for c in told] == ["Wi-Fi: Reception"]


def test_a_blueprint_told_where_it_came_from_is_still_one() -> None:
    """make.sh adds each blueprint's own address to the copy it publishes."""
    for path in sorted((BLUEPRINTS / "aeolus").glob("*.yaml")):
        said = yaml_util.load_yaml(str(path))
        said["blueprint"]["source_url"] = f"https://github.com/example/aeolus-homeassistant/blob/main/blueprints/automation/aeolus/{path.name}"
        made = models.Blueprint(
            said, expected_domain="automation", path=path.name, schema=automation.config.AUTOMATION_BLUEPRINT_SCHEMA
        )
        assert made.name.startswith("Aeolus: ") and made.inputs
