"""The examples in examples/ are run, not only written: the entity IDs in
them are the ones Home Assistant gives the demo's hotel, and the automations
do what their descriptions say."""

from __future__ import annotations

from datetime import timedelta
from pathlib import Path

from homeassistant.core import HomeAssistant
from homeassistant.setup import async_setup_component
from homeassistant.util import dt as dt_util, yaml as yaml_util
from pytest_homeassistant_custom_component.common import async_fire_time_changed, async_mock_service

from .test_entities import STAGE, _poll, _setup

EXAMPLES = Path(__file__).parent.parent / "examples"


def _entities_named(node) -> set[str]:
    found: set[str] = set()
    if isinstance(node, dict):
        for key, value in node.items():
            if key in ("entity", "entity_id"):
                found.update([value] if isinstance(value, str) else value)
            else:
                found |= _entities_named(value)
    elif isinstance(node, list):
        for item in node:
            found |= _entities_named(item)
    return found


async def test_every_entity_the_examples_name_exists(hass: HomeAssistant, manager, entry) -> None:
    await _setup(hass, entry)
    for name in ("automations.yaml", "dashboard.yaml"):
        config = yaml_util.load_yaml(str(EXAMPLES / name))
        named = _entities_named(config)
        assert named, name
        missing = sorted(e for e in named if hass.states.get(e) is None)
        assert not missing, f"{name} names entities the demo's hotel does not have: {missing}"


async def test_the_example_automations_do_what_they_say(hass: HomeAssistant, manager, entry) -> None:
    await _setup(hass, entry)
    told = async_mock_service(hass, "persistent_notification", "create")
    config = yaml_util.load_yaml(str(EXAMPLES / "automations.yaml"))
    assert await async_setup_component(hass, "automation", {"automation": config})
    await hass.async_block_till_done()
    assert len(hass.states.async_entity_ids("automation")) == 2

    # Down for a minute: quiet. Down for five: told once.
    manager.alive = {"down": {STAGE: "2026-12-21T03:00:00Z"}}
    manager.say()
    await _poll(hass)
    assert hass.states.get("binary_sensor.stage_connected").state == "off"
    assert not told
    async_fire_time_changed(hass, dt_util.utcnow() + timedelta(minutes=6))
    await hass.async_block_till_done(wait_background_tasks=True)
    assert len(told) == 1
    assert "Stage is down" in told[0].data["title"]
    assert "2026-12-21T03:00:00Z" in told[0].data["message"]

    # A new critical alert: told. A new warning: not by this automation.
    told.clear()
    critical = {"ap": "ap-001122334401", "name": "Lobby", "severity": "critical", "kind": "ap-down", "key": "ap-down", "message": "Lobby has not called for 5 minutes"}
    warning = {"ap": "ap-001122334402", "name": "Reception", "severity": "warning", "kind": "busy", "key": "busy:5g", "message": "5 GHz is busy"}
    manager.alerts = {"alerts": [critical, *manager.alerts["alerts"]], "counts": manager.alerts["counts"]}
    manager.say()
    await _poll(hass)
    assert [c.data["title"] for c in told] == ["Wi-Fi: Lobby"]
    assert told[0].data["message"] == "Lobby has not called for 5 minutes"
    manager.alerts = {"alerts": [critical, warning, *manager.alerts["alerts"][1:]], "counts": manager.alerts["counts"]}
    manager.say()
    await _poll(hass)
    assert len(told) == 1
