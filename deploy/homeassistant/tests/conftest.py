"""What the tests share: a made-up manager that answers as a real one did.

The answers in fixtures/ were recorded from a real manager of a made-up
Org, the demo's Tideway Hotel (cmd/demo). Nothing here is a test against
a running manager, and nothing is a test on Home Assistant OS.
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any
from unittest.mock import patch

import pytest
from pytest_homeassistant_custom_component.common import MockConfigEntry
from pytest_homeassistant_custom_component.test_util.aiohttp import AiohttpClientMocker

from custom_components.aeolus_wifi_manager.const import (
    CONF_ACCOUNT,
    CONF_ADDRESS,
    CONF_FINGERPRINT,
    CONF_TOKEN,
    CONF_TOKEN_ID,
    DOMAIN,
)

FIXTURES = Path(__file__).parent / "fixtures"
ADDRESS = "manager.example:8443"
BASE = f"https://{ADDRESS}"
FINGERPRINT = ":".join(["AB"] * 32)
OTHER_FINGERPRINT = ":".join(["CD"] * 32)
TOKEN = "made-up-token"
TOKEN_ID = "tok-1"


def load(name: str) -> Any:
    """One recorded answer."""
    return json.loads((FIXTURES / name).read_text(encoding="utf-8"))


@pytest.fixture(autouse=True)
def auto_enable_custom_integrations(enable_custom_integrations: None) -> None:
    """Let Home Assistant load the integration from custom_components/."""


@pytest.fixture
def fingerprint_shown():
    """The certificate the address shows, without a network."""
    with patch(
        "custom_components.aeolus_wifi_manager.config_flow.async_fetch_fingerprint",
        return_value=FINGERPRINT,
    ) as mock:
        yield mock


class Manager:
    """The made-up manager: change what it says, then ask Home Assistant to poll."""

    def __init__(self, mocker: AiohttpClientMocker) -> None:
        self.mocker = mocker
        self.aps = load("aps.json")
        self.alive = load("alive.json")
        self.alerts = load("alerts.json")
        self.whoami = load("whoami_viewer.json")
        self.summary_aps = load("summary_aps.json")
        self.summary_clients = load("summary_clients.json")
        # None answers 404, as a manager from before the summaries does.
        self.summary_status = 200
        self.status = 200
        self.say()

    def say(self) -> None:
        """Answer every read from what the manager holds now."""
        m = self.mocker
        m.clear_requests()
        m.get(f"{BASE}/v1/whoami", json=self.whoami, status=self.status)
        m.get(f"{BASE}/v1/trees/locations", json=load("trees_locations.json"), status=self.status)
        m.get(f"{BASE}/v1/aps", json=self.aps, status=self.status)
        m.get(f"{BASE}/v1/aps/alive", json=self.alive, status=self.status)
        m.get(f"{BASE}/v1/alerts", json=self.alerts, status=self.status)
        for of, said in (("aps", self.summary_aps), ("clients", self.summary_clients)):
            m.get(
                f"{BASE}/v1/summary",
                params={"of": of, "node": "demo", "limit": "200"},
                json=said,
                status=self.status if self.status != 200 else self.summary_status,
            )
        m.post(f"{BASE}/v1/session", json={"account": "homeassistant", "must_change": False}, cookies={"aeolus_session": "s1"})
        m.post(f"{BASE}/v1/tokens", json={"account": "homeassistant", "id": TOKEN_ID, "token": TOKEN})
        m.delete(f"{BASE}/v1/session", json={"ok": True})
        m.delete(f"{BASE}/v1/tokens/{TOKEN_ID}", json={"change": {}})

    def asked(self, method: str, path: str) -> list[tuple]:
        """The calls made of one route."""
        return [c for c in self.mocker.mock_calls if c[0] == method and str(c[1]).endswith(path)]


@pytest.fixture
def manager(aioclient_mock: AiohttpClientMocker) -> Manager:
    """The made-up manager, answering."""
    return Manager(aioclient_mock)


@pytest.fixture
def entry(hass) -> MockConfigEntry:
    """A config entry as the flow leaves one."""
    e = MockConfigEntry(
        domain=DOMAIN,
        title="Tideway Hotel",
        unique_id=FINGERPRINT.replace(":", "").lower(),
        data={
            CONF_ADDRESS: ADDRESS,
            CONF_FINGERPRINT: FINGERPRINT,
            CONF_ACCOUNT: "homeassistant",
            CONF_TOKEN: TOKEN,
            CONF_TOKEN_ID: TOKEN_ID,
        },
    )
    e.add_to_hass(hass)
    return e
