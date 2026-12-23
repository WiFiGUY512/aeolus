"""Adding a manager."""

from __future__ import annotations

from unittest.mock import patch

import aiohttp

from homeassistant.config_entries import SOURCE_USER
from homeassistant.core import HomeAssistant
from homeassistant.data_entry_flow import FlowResultType

from custom_components.aeolus_wifi_manager.api import CannotConnect
from custom_components.aeolus_wifi_manager.const import (
    CONF_ADDRESS,
    CONF_FINGERPRINT,
    CONF_TOKEN,
    CONF_TOKEN_ID,
    DOMAIN,
)

from .conftest import ADDRESS, BASE, FINGERPRINT, OTHER_FINGERPRINT, TOKEN, TOKEN_ID, load

PASSWORD = "a made-up password"


async def _to_account(hass: HomeAssistant, typed_fingerprint: str | None = None):
    result = await hass.config_entries.flow.async_init(DOMAIN, context={"source": SOURCE_USER})
    assert result["type"] is FlowResultType.FORM and result["step_id"] == "user"
    result = await hass.config_entries.flow.async_configure(result["flow_id"], {CONF_ADDRESS: "manager.example"})
    assert result["step_id"] == "certificate"
    assert result["description_placeholders"]["fingerprint"] == FINGERPRINT
    given = {CONF_FINGERPRINT: typed_fingerprint} if typed_fingerprint else {}
    return await hass.config_entries.flow.async_configure(result["flow_id"], given)


async def test_a_viewer_is_taken_and_only_a_token_kept(hass, manager, fingerprint_shown) -> None:
    result = await _to_account(hass)
    assert result["step_id"] == "account"
    with patch("custom_components.aeolus_wifi_manager.async_setup_entry", return_value=True):
        result = await hass.config_entries.flow.async_configure(
            result["flow_id"], {"account": "homeassistant", "password": PASSWORD}
        )
    assert result["type"] is FlowResultType.CREATE_ENTRY
    assert result["title"] == "Tideway Hotel"
    data = result["data"]
    assert data[CONF_ADDRESS] == ADDRESS and data[CONF_FINGERPRINT] == FINGERPRINT
    assert data[CONF_TOKEN] == TOKEN and data[CONF_TOKEN_ID] == TOKEN_ID
    # The password is in nothing that is kept.
    assert PASSWORD not in str(data) and "password" not in data
    # The session the password opened was ended.
    assert manager.asked("DELETE", "/v1/session")


async def test_the_fingerprint_typed_is_compared(hass, manager, fingerprint_shown) -> None:
    result = await _to_account(hass, OTHER_FINGERPRINT)
    assert result["step_id"] == "certificate"
    assert result["errors"] == {CONF_FINGERPRINT: "fingerprint_differs"}
    # The same one, written without colons and in lower case, is taken.
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {CONF_FINGERPRINT: FINGERPRINT.replace(":", "").lower()}
    )
    assert result["step_id"] == "account"


async def test_an_account_that_can_change_things_is_refused(hass, manager, fingerprint_shown) -> None:
    manager.whoami = load("whoami_owner.json")
    manager.say()
    result = await _to_account(hass)
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {"account": "admin", "password": PASSWORD}
    )
    assert result["type"] is FlowResultType.FORM
    assert result["errors"] == {"base": "not_view_only"}
    # No token was made for it, and its session was ended.
    assert not manager.asked("POST", "/v1/tokens")
    assert manager.asked("DELETE", "/v1/session")


async def test_a_wrong_password_and_a_temporary_one(hass, manager, fingerprint_shown, aioclient_mock) -> None:
    result = await _to_account(hass)
    aioclient_mock.clear_requests()
    aioclient_mock.post(f"{BASE}/v1/session", status=401, json={"error": "wrong account or password"})
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {"account": "homeassistant", "password": "wrong"}
    )
    assert result["errors"] == {"base": "invalid_auth"}
    aioclient_mock.clear_requests()
    aioclient_mock.post(f"{BASE}/v1/session", json={"account": "homeassistant", "must_change": True}, cookies={"aeolus_session": "s"})
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {"account": "homeassistant", "password": PASSWORD}
    )
    assert result["errors"] == {"base": "must_change"}
    aioclient_mock.clear_requests()
    aioclient_mock.post(f"{BASE}/v1/session", status=429, json={"error": "locked"}, headers={"Retry-After": "60"})
    result = await hass.config_entries.flow.async_configure(
        result["flow_id"], {"account": "homeassistant", "password": PASSWORD}
    )
    assert result["errors"] == {"base": "too_many_tries"}


async def test_no_manager_there_and_a_bad_address(hass) -> None:
    result = await hass.config_entries.flow.async_init(DOMAIN, context={"source": SOURCE_USER})
    result = await hass.config_entries.flow.async_configure(result["flow_id"], {CONF_ADDRESS: "http://manager.example"})
    assert result["errors"] == {CONF_ADDRESS: "invalid_address"}
    with patch("custom_components.aeolus_wifi_manager.config_flow.async_fetch_fingerprint", side_effect=CannotConnect("refused")):
        result = await hass.config_entries.flow.async_configure(result["flow_id"], {CONF_ADDRESS: "manager.example"})
    assert result["errors"] == {"base": "cannot_connect"}


async def test_the_same_manager_is_not_added_twice(hass, manager, fingerprint_shown, entry) -> None:
    result = await hass.config_entries.flow.async_init(DOMAIN, context={"source": SOURCE_USER})
    result = await hass.config_entries.flow.async_configure(result["flow_id"], {CONF_ADDRESS: "other.example"})
    assert result["type"] is FlowResultType.ABORT and result["reason"] == "already_configured"


async def test_signing_in_again_takes_the_certificate_shown(hass, manager, entry) -> None:
    await hass.config_entries.async_setup(entry.entry_id)
    await hass.async_block_till_done()
    with patch("custom_components.aeolus_wifi_manager.config_flow.async_fetch_fingerprint", return_value=OTHER_FINGERPRINT):
        result = await entry.start_reauth_flow(hass)
        assert result["step_id"] == "reauth_confirm"
        shown = result["description_placeholders"]
        assert shown["fingerprint"] == OTHER_FINGERPRINT and shown["was"] == FINGERPRINT
        result = await hass.config_entries.flow.async_configure(
            result["flow_id"], {"account": "homeassistant", "password": PASSWORD}
        )
    await hass.async_block_till_done()
    assert result["type"] is FlowResultType.ABORT and result["reason"] == "reauth_successful"
    assert entry.data[CONF_FINGERPRINT] == OTHER_FINGERPRINT
    # The entry is known by the certificate it now trusts, and its entities
    # by the entry: none of them changed.
    assert entry.unique_id == OTHER_FINGERPRINT.replace(":", "").lower()
    assert PASSWORD not in str(entry.data)


async def test_only_the_certificate_that_was_on_the_form_is_taken(hass, manager, entry, aioclient_mock) -> None:
    """A certificate swapped between the form being shown and being sent
    is one nobody saw: it is not pinned, and the form shows it."""
    await hass.config_entries.async_setup(entry.entry_id)
    await hass.async_block_till_done()
    third = "EF:" * 31 + "EF"
    with patch("custom_components.aeolus_wifi_manager.config_flow.async_fetch_fingerprint", return_value=OTHER_FINGERPRINT):
        result = await entry.start_reauth_flow(hass)
    assert result["description_placeholders"]["fingerprint"] == OTHER_FINGERPRINT
    aioclient_mock.clear_requests()
    aioclient_mock.post(
        f"{BASE}/v1/session",
        exc=aiohttp.ServerFingerprintMismatch(b"\xcd" * 32, b"\xef" * 32, "manager.example", 8443),
    )
    with patch("custom_components.aeolus_wifi_manager.config_flow.async_fetch_fingerprint", return_value=third):
        result = await hass.config_entries.flow.async_configure(
            result["flow_id"], {"account": "homeassistant", "password": PASSWORD}
        )
    assert result["type"] is FlowResultType.FORM and result["errors"] == {"base": "certificate_changed"}
    assert result["description_placeholders"]["fingerprint"] == third
    assert entry.data[CONF_FINGERPRINT] == FINGERPRINT
