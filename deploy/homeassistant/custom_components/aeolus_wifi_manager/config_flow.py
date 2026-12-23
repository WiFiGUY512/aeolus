"""Adding a manager: its address, its certificate confirmed, a view-only account."""

from __future__ import annotations

from collections.abc import Mapping
import logging
from typing import Any

import voluptuous as vol

from homeassistant.config_entries import (
    ConfigEntry,
    ConfigFlow,
    ConfigFlowResult,
    OptionsFlowWithReload,
)
from homeassistant.core import callback
from homeassistant.helpers.selector import (
    BooleanSelector,
    NumberSelector,
    NumberSelectorConfig,
    NumberSelectorMode,
    TextSelector,
    TextSelectorConfig,
    TextSelectorType,
)

from . import make_client
from .api import (
    AeolusError,
    CannotConnect,
    CertificateChanged,
    InvalidAddress,
    InvalidAuth,
    MustChangePassword,
    TooManyTries,
    async_fetch_fingerprint,
    parse_address,
    parse_fingerprint,
)
from .const import (
    CONF_ACCOUNT,
    CONF_ADDRESS,
    CONF_CONSIDER_HOME,
    CONF_FINGERPRINT,
    CONF_TOKEN,
    CONF_TOKEN_ID,
    CONF_TRACK_CLIENTS,
    DEFAULT_CONSIDER_HOME,
    DOMAIN,
    RIGHT_VIEW,
)

_LOGGER = logging.getLogger(__name__)

CONF_PASSWORD = "password"

PASSWORD = TextSelector(TextSelectorConfig(type=TextSelectorType.PASSWORD, autocomplete="current-password"))
ACCOUNT_SCHEMA = vol.Schema({vol.Required(CONF_ACCOUNT): str, vol.Required(CONF_PASSWORD): PASSWORD})


class NotViewOnly(AeolusError):
    """The account may do more than view."""


class AeolusConfigFlow(ConfigFlow, domain=DOMAIN):
    """Three steps: where the manager is, which certificate it shows, who reads it."""

    VERSION = 1

    def __init__(self) -> None:
        self._address: str = ""
        self._fingerprint: str = ""
        # The certificate on the form a person is looking at, when signing in again.
        self._shown: str = ""

    @staticmethod
    @callback
    def async_get_options_flow(config_entry: ConfigEntry) -> AeolusOptionsFlow:
        """What a person may turn on afterwards."""
        return AeolusOptionsFlow()

    async def _async_make_token(self, account: str, password: str) -> dict[str, Any]:
        """Signs in once, checks the account may only view, and makes a token
        of its own. The password is not kept, and the session is ended."""
        client = make_client(self.hass, self._address, self._fingerprint)
        cookie = await client.async_sign_in(account, password)
        try:
            whoami = await client.async_whoami(cookie)
            may = set(whoami.get("anywhere") or [])
            if whoami.get("owner") or may - {RIGHT_VIEW}:
                raise NotViewOnly
            title = await client.async_org_name(cookie)
            token_id, token = await client.async_issue_token(cookie)
        finally:
            try:
                await client.async_sign_out(cookie)
            except AeolusError:
                _LOGGER.debug("The sign-in's session was left to expire by itself")
        return {
            "title": title or self._address,
            "data": {
                CONF_ADDRESS: self._address,
                CONF_FINGERPRINT: self._fingerprint,
                CONF_ACCOUNT: account,
                CONF_TOKEN: token,
                CONF_TOKEN_ID: token_id,
            },
        }

    async def _async_try(self, user_input: dict[str, Any], errors: dict[str, str]) -> dict[str, Any] | None:
        try:
            return await self._async_make_token(user_input[CONF_ACCOUNT].strip(), user_input[CONF_PASSWORD])
        except InvalidAuth:
            errors["base"] = "invalid_auth"
        except MustChangePassword:
            errors["base"] = "must_change"
        except TooManyTries:
            errors["base"] = "too_many_tries"
        except NotViewOnly:
            errors["base"] = "not_view_only"
        except CertificateChanged:
            errors["base"] = "certificate_changed"
        except AeolusError:
            errors["base"] = "cannot_connect"
        return None

    async def async_step_user(self, user_input: dict[str, Any] | None = None) -> ConfigFlowResult:
        """Where the manager is."""
        errors: dict[str, str] = {}
        if user_input is not None:
            try:
                host, port = parse_address(user_input[CONF_ADDRESS])
                self._address = f"[{host}]:{port}" if ":" in host else f"{host}:{port}"
                self._fingerprint = await async_fetch_fingerprint(host, port)
            except InvalidAddress:
                errors[CONF_ADDRESS] = "invalid_address"
            except CannotConnect:
                errors["base"] = "cannot_connect"
            else:
                await self.async_set_unique_id(self._fingerprint.replace(":", "").lower())
                self._abort_if_unique_id_configured()
                return await self.async_step_certificate()
        return self.async_show_form(
            step_id="user",
            data_schema=self.add_suggested_values_to_schema(
                vol.Schema({vol.Required(CONF_ADDRESS): str}), user_input or {}
            ),
            errors=errors,
        )

    async def async_step_certificate(self, user_input: dict[str, Any] | None = None) -> ConfigFlowResult:
        """The certificate the address showed: a person says it is the manager's."""
        errors: dict[str, str] = {}
        if user_input is not None:
            typed = (user_input.get(CONF_FINGERPRINT) or "").strip()
            try:
                if typed and parse_fingerprint(typed) != parse_fingerprint(self._fingerprint):
                    errors[CONF_FINGERPRINT] = "fingerprint_differs"
            except ValueError:
                errors[CONF_FINGERPRINT] = "fingerprint_differs"
            if not errors:
                return await self.async_step_account()
        return self.async_show_form(
            step_id="certificate",
            data_schema=vol.Schema({vol.Optional(CONF_FINGERPRINT): str}),
            description_placeholders={"fingerprint": self._fingerprint, "address": self._address},
            errors=errors,
        )

    async def async_step_account(self, user_input: dict[str, Any] | None = None) -> ConfigFlowResult:
        """An account that may only view."""
        errors: dict[str, str] = {}
        if user_input is not None:
            made = await self._async_try(user_input, errors)
            if made is not None:
                return self.async_create_entry(title=made["title"], data=made["data"])
        return self.async_show_form(
            step_id="account",
            data_schema=self.add_suggested_values_to_schema(
                ACCOUNT_SCHEMA, {CONF_ACCOUNT: (user_input or {}).get(CONF_ACCOUNT, "")}
            ),
            description_placeholders={"address": self._address},
            errors=errors,
        )

    async def async_step_reauth(self, entry_data: Mapping[str, Any]) -> ConfigFlowResult:
        """The token was refused, or the manager shows another certificate."""
        self._address = entry_data[CONF_ADDRESS]
        self._fingerprint = entry_data[CONF_FINGERPRINT]
        return await self.async_step_reauth_confirm()

    async def async_step_reauth_confirm(self, user_input: dict[str, Any] | None = None) -> ConfigFlowResult:
        """Says the certificate the manager shows now, and asks the password again."""
        entry = self._get_reauth_entry()
        errors: dict[str, str] = {}
        if user_input is not None and self._shown:
            # Submitting the form is the person's word for the certificate
            # that was on it, and for no other: that one is pinned, so a
            # manager showing yet another by now is refused, and shown.
            self._fingerprint = self._shown
            made = await self._async_try(user_input, errors)
            if made is not None:
                await self._async_revoke_old(entry.data.get(CONF_TOKEN_ID), made["data"])
                return self.async_update_reload_and_abort(
                    entry, unique_id=self._shown.replace(":", "").lower(), data=made["data"]
                )
        try:
            host, port = parse_address(self._address)
            shown = await async_fetch_fingerprint(host, port)
        except AeolusError:
            shown = ""
            errors.setdefault("base", "cannot_connect")
        self._shown = shown
        return self.async_show_form(
            step_id="reauth_confirm",
            data_schema=self.add_suggested_values_to_schema(
                ACCOUNT_SCHEMA,
                {CONF_ACCOUNT: (user_input or {}).get(CONF_ACCOUNT, entry.data.get(CONF_ACCOUNT, ""))},
            ),
            description_placeholders={
                "address": self._address,
                "fingerprint": shown or "?",
                "was": entry.data[CONF_FINGERPRINT],
            },
            errors=errors,
        )

    async def _async_revoke_old(self, old_id: str | None, data: dict[str, Any]) -> None:
        """Takes away the token the entry held before, where the manager lets
        the new one do it. A token it already refused is gone as it is."""
        if not old_id or old_id == data[CONF_TOKEN_ID]:
            return
        client = make_client(self.hass, data[CONF_ADDRESS], data[CONF_FINGERPRINT], data[CONF_TOKEN])
        try:
            await client.async_revoke_token(old_id)
        except AeolusError:
            _LOGGER.debug("The token held before was not revoked: it may be gone already")


OPTIONS_SCHEMA = vol.Schema(
    {
        vol.Required(CONF_TRACK_CLIENTS, default=False): BooleanSelector(),
        vol.Required(CONF_CONSIDER_HOME, default=DEFAULT_CONSIDER_HOME): NumberSelector(
            NumberSelectorConfig(min=60, max=900, step=30, unit_of_measurement="s", mode=NumberSelectorMode.BOX)
        ),
    }
)


class AeolusOptionsFlow(OptionsFlowWithReload):
    """Presence: off unless turned on here."""

    async def async_step_init(self, user_input: dict[str, Any] | None = None) -> ConfigFlowResult:
        if user_input is not None:
            return self.async_create_entry(
                data={
                    CONF_TRACK_CLIENTS: bool(user_input[CONF_TRACK_CLIENTS]),
                    CONF_CONSIDER_HOME: int(user_input[CONF_CONSIDER_HOME]),
                }
            )
        return self.async_show_form(
            step_id="init",
            data_schema=self.add_suggested_values_to_schema(OPTIONS_SCHEMA, self.config_entry.options),
        )
