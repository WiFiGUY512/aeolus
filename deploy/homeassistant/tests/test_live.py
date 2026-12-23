"""Home Assistant's own core, over real sockets, against a real manager.

Skipped unless a manager is named. The other tests answer for a manager
from recordings; this one has none of that: the config flow, the pinned
certificate, the token and the first poll all go over the network to a
manager that is running, through Home Assistant's own HTTP client.

    AEOLUS_LIVE_ADDRESS         127.0.0.1:18446
    AEOLUS_LIVE_FINGERPRINT     the manager's own word for its certificate
    AEOLUS_LIVE_ACCOUNT         an account whose only role is viewer
    AEOLUS_LIVE_PASSWORD_FILE   a file holding its password
    AEOLUS_LIVE_ADMIN, AEOLUS_LIVE_ADMIN_PASSWORD_FILE
                                optional: an account that can change things,
                                to see it refused

It is still not a test on Home Assistant OS, and no page is seen.
"""

from __future__ import annotations

import os
from pathlib import Path

import aiohttp
from homeassistant.config_entries import SOURCE_USER, ConfigEntryState
from homeassistant.core import HomeAssistant
from homeassistant.data_entry_flow import FlowResultType
from homeassistant.helpers import entity_registry as er
import pytest
from pytest_homeassistant_custom_component.common import MockConfigEntry

from custom_components.aeolus_wifi_manager.api import AeolusClient, InvalidAuth, parse_address, parse_fingerprint
from custom_components.aeolus_wifi_manager.const import (
    CONF_ACCOUNT,
    CONF_ADDRESS,
    CONF_CONSIDER_HOME,
    CONF_FINGERPRINT,
    CONF_TOKEN,
    CONF_TOKEN_ID,
    CONF_TRACK_CLIENTS,
    DOMAIN,
)

from .conftest import OTHER_FINGERPRINT

LIVE = os.environ.get("AEOLUS_LIVE_ADDRESS", "")
pytestmark = pytest.mark.skipif(not LIVE, reason="names no running manager: see this file's first lines")


def _secret(name: str) -> str:
    return Path(os.environ[name]).read_text(encoding="utf-8").strip()


async def _to_account(hass: HomeAssistant):
    result = await hass.config_entries.flow.async_init(DOMAIN, context={"source": SOURCE_USER})
    result = await hass.config_entries.flow.async_configure(result["flow_id"], {CONF_ADDRESS: LIVE})
    assert result["step_id"] == "certificate", result
    shown = result["description_placeholders"]["fingerprint"]
    assert parse_fingerprint(shown) == parse_fingerprint(os.environ["AEOLUS_LIVE_FINGERPRINT"])
    # The manager's own word is pasted, and compared.
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {CONF_FINGERPRINT: os.environ["AEOLUS_LIVE_FINGERPRINT"]}
    )
    assert result["step_id"] == "account", result
    return result


async def test_added_polled_and_removed_for_real(hass: HomeAssistant, socket_enabled) -> None:
    password = _secret("AEOLUS_LIVE_PASSWORD_FILE")
    result = await _to_account(hass)
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {"account": os.environ["AEOLUS_LIVE_ACCOUNT"], "password": password}
    )
    assert result["type"] is FlowResultType.CREATE_ENTRY, result
    await hass.async_block_till_done(wait_background_tasks=True)
    entry = result["result"]
    assert entry.state is ConfigEntryState.LOADED
    assert password not in str(dict(entry.data))
    token, token_id = entry.data[CONF_TOKEN], entry.data[CONF_TOKEN_ID]

    # The first poll went to the manager, and Home Assistant holds what it said.
    data = entry.runtime_data.data
    assert data.version and data.version.startswith("v")
    states = {
        e.unique_id.split("_manager_")[-1]: hass.states.get(e.entity_id).state
        for e in er.async_entries_for_config_entry(er.async_get(hass), entry.entry_id)
        if "_manager_" in e.unique_id
    }
    assert states["access_points"] == str(len(data.aps))
    assert states["access_points_down"] == str(len([a for a in data.aps if a in data.down]))
    assert states["attention"] in ("on", "off")
    print(f"\nlive: manager {data.version}, {len(data.aps)} access points, entities {sorted(states)}")

    # The manager's summary was read with the token (a count, or its "cannot say").
    assert "clients" in states and (data.clients_total is None or data.clients_total >= 0)
    assert data.clients is None

    # Presence turned on: the manager is asked who is on, and answers a viewer.
    result = await hass.config_entries.options.async_init(entry.entry_id)
    result = await hass.config_entries.options.async_configure(
        result["flow_id"], {CONF_TRACK_CLIENTS: True, CONF_CONSIDER_HOME: 180}
    )
    await hass.async_block_till_done(wait_background_tasks=True)
    assert entry.state is ConfigEntryState.LOADED
    assert entry.runtime_data.data.clients is not None
    print(f"live: clients counted {entry.runtime_data.data.clients_total}, tracked {len(entry.runtime_data.data.clients)}")

    # Removing it revokes the token at the manager: it is refused from then on.
    host, port = parse_address(LIVE)
    assert await hass.config_entries.async_remove(entry.entry_id)
    await hass.async_block_till_done()
    async with aiohttp.ClientSession() as session:
        with pytest.raises(InvalidAuth):
            await AeolusClient(session, host, port, entry.data[CONF_FINGERPRINT], token).async_whoami()
    assert token_id


async def test_an_admin_is_refused_for_real(hass: HomeAssistant, socket_enabled) -> None:
    if not os.environ.get("AEOLUS_LIVE_ADMIN"):
        pytest.skip("names no account that can change things")
    result = await _to_account(hass)
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"],
        {"account": os.environ["AEOLUS_LIVE_ADMIN"], "password": _secret("AEOLUS_LIVE_ADMIN_PASSWORD_FILE")},
    )
    assert result["type"] is FlowResultType.FORM
    assert result["errors"] == {"base": "not_view_only"}


async def test_another_certificate_is_refused_for_real(hass: HomeAssistant, socket_enabled) -> None:
    """An entry pinned to a certificate the manager does not show: Home
    Assistant's own client refuses, nothing is read, and it asks."""
    entry = MockConfigEntry(
        domain=DOMAIN,
        title="Pinned elsewhere",
        unique_id="elsewhere",
        data={
            CONF_ADDRESS: LIVE,
            CONF_FINGERPRINT: OTHER_FINGERPRINT,
            CONF_ACCOUNT: "nobody",
            CONF_TOKEN: "not-a-token",
            CONF_TOKEN_ID: "",
        },
    )
    entry.add_to_hass(hass)
    assert not await hass.config_entries.async_setup(entry.entry_id)
    await hass.async_block_till_done()
    assert entry.state is ConfigEntryState.SETUP_ERROR
    flows = hass.config_entries.flow.async_progress_by_handler(DOMAIN)
    assert [f["context"]["source"] for f in flows] == ["reauth"]
