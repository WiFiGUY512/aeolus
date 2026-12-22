"""One poll of the manager, shared by every entity."""

from __future__ import annotations

import asyncio
from dataclasses import dataclass, field
import logging
from typing import Any

from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ConfigEntryAuthFailed
from homeassistant.helpers.update_coordinator import DataUpdateCoordinator, UpdateFailed
from homeassistant.util import dt as dt_util

from .api import (
    AeolusClient,
    AeolusError,
    CannotConnect,
    CertificateChanged,
    InvalidAuth,
    MustChangePassword,
)
from .const import (
    CONF_CONSIDER_HOME,
    CONF_TRACK_CLIENTS,
    DEFAULT_CONSIDER_HOME,
    DOMAIN,
    MAX_INTERVAL,
    SCAN_INTERVAL,
    SEVERITIES,
)

_LOGGER = logging.getLogger(__name__)

type AeolusConfigEntry = ConfigEntry[AeolusCoordinator]


@dataclass(slots=True)
class AeolusData:
    """What the manager said at one poll."""

    aps: dict[str, dict[str, Any]]
    down: dict[str, str]
    version: str | None
    alerts: list[dict[str, Any]]
    counts: dict[str, int]
    # Clients on now, counted: for all the account can view (`total`, None
    # where the manager cannot say), by band, and for each access point.
    # Numbers only: who they are is `clients`, and only when asked for.
    clients_total: int | None = None
    clients_band: dict[str, int] = field(default_factory=dict)
    clients_weak: int | None = None
    clients_of: dict[str, int] = field(default_factory=dict)
    # The clients on now by MAC address, when presence is turned on; else None.
    clients: dict[str, dict[str, Any]] | None = None
    # The alerts that were not there at the poll before: what the event
    # entity fires on. Empty at the first poll, so a restart of Home
    # Assistant announces nothing that was already there.
    new_alerts: list[dict[str, Any]] = field(default_factory=list)

    def alerts_of(self, ap_id: str) -> list[dict[str, Any]]:
        """The alerts of one access point that are not set aside: not in
        maintenance, and not taken in hand by a person."""
        return [a for a in self.alerts if a.get("ap") == ap_id and counts_as_open(a)]


def counts_as_open(alert: dict[str, Any]) -> bool:
    """Whether an alert still asks for attention, as the manager counts it."""
    return not alert.get("maintenance") and not alert.get("acknowledged")


def worst(alerts: list[dict[str, Any]]) -> str | None:
    """The gravest severity among some alerts, in the manager's own order."""
    for severity in SEVERITIES:
        if any(a.get("severity") == severity for a in alerts):
            return severity
    return None


def alert_id(alert: dict[str, Any]) -> tuple[str, str]:
    """What makes an alert the same alert at the next poll."""
    return (alert.get("ap", ""), alert.get("key") or alert.get("kind", ""))


class AeolusCoordinator(DataUpdateCoordinator[AeolusData]):
    """Asks the manager for its access points and what needs attention."""

    config_entry: AeolusConfigEntry

    def __init__(
        self,
        hass: HomeAssistant,
        entry: AeolusConfigEntry,
        client: AeolusClient,
    ) -> None:
        super().__init__(
            hass,
            _LOGGER,
            config_entry=entry,
            name=DOMAIN,
            update_interval=SCAN_INTERVAL,
        )
        self.client = client
        self.track_clients: bool = entry.options.get(CONF_TRACK_CLIENTS, False)
        self.consider_home: int = entry.options.get(CONF_CONSIDER_HOME, DEFAULT_CONSIDER_HOME)
        # When each tracked client was last on, by this clock: a client
        # between two access points is not gone.
        self.last_on: dict[str, float] = {}
        self.last_row: dict[str, dict[str, Any]] = {}
        self._org: str | None = None
        self._unsaid_since: float | None = None
        self._known_alerts: set[tuple[str, str]] | None = None

    async def _summary(self, of: str) -> dict[str, Any] | None:
        """A summary, or None where this manager cannot give one: an older
        manager has none, and one that is busy says so. The rest of the
        poll stands without it. A refused token or another certificate is
        never passed over."""
        try:
            if self._org is None:
                self._org, _ = await self.client.async_org()
            if self._org is None:
                return None
            return await self.client.async_summary(of, self._org)
        except CannotConnect as err:
            _LOGGER.debug("No %s summary from the manager: %s", of, err)
            return None

    async def _async_update_data(self) -> AeolusData:
        try:
            aps, down, alerts, whoami, summary, on_now = await asyncio.gather(
                self.client.async_aps(),
                self.client.async_down(),
                self.client.async_alerts(),
                self.client.async_whoami(),
                self._summary("aps"),
                self._summary("clients") if self.track_clients else asyncio.sleep(0),
            )
        except (InvalidAuth, MustChangePassword) as err:
            raise ConfigEntryAuthFailed(
                translation_domain=DOMAIN, translation_key="token_refused"
            ) from err
        except CertificateChanged as err:
            # Never trusted by itself: a person confirms the new one.
            raise ConfigEntryAuthFailed(
                translation_domain=DOMAIN,
                translation_key="certificate_changed",
                translation_placeholders={"fingerprint": str(err)},
            ) from err
        except AeolusError as err:
            # Asked less often while it is away: twice as long each time.
            self.update_interval = min(MAX_INTERVAL, (self.update_interval or SCAN_INTERVAL) * 2)
            raise UpdateFailed(
                translation_domain=DOMAIN,
                translation_key="cannot_connect",
                translation_placeholders={"error": str(err)},
            ) from err
        self.update_interval = SCAN_INTERVAL

        listed = alerts.get("alerts") or []
        counts = {s: 0 for s in SEVERITIES}
        counts.update({k: v for k, v in (alerts.get("counts") or {}).items() if isinstance(v, int)})

        now = {alert_id(a) for a in listed}
        new: list[dict[str, Any]] = []
        if self._known_alerts is not None:
            new = [a for a in listed if alert_id(a) not in self._known_alerts and counts_as_open(a)]
        self._known_alerts = now

        data = AeolusData(
            aps={ap["id"]: ap for ap in aps if ap.get("id")},
            down=down,
            version=whoami.get("version"),
            alerts=listed,
            counts=counts,
            new_alerts=new,
        )
        if summary is not None:
            totals = summary.get("counts") or {}
            if isinstance(totals.get("clients"), int):
                data.clients_total = totals["clients"]
            data.clients_band = {k: v for k, v in (totals.get("band") or {}).items() if isinstance(v, int)}
            if isinstance(totals.get("weak"), int):
                data.clients_weak = totals["weak"]
            data.clients_of = {
                row["id"]: row["clients"]
                for row in summary.get("rows") or []
                if row.get("id") and isinstance(row.get("clients"), int)
            }
        if self.track_clients:
            data.clients = self._seen(on_now)
        return data

    def _seen(self, on_now: dict[str, Any] | None) -> dict[str, dict[str, Any]]:
        """The clients that are on, or were within `consider_home`. Where
        the manager could not say this time, nobody is taken for gone:
        the time it could not say does not count against anyone."""
        tick = dt_util.utcnow().timestamp()
        if on_now is None:
            if self._unsaid_since is None:
                self._unsaid_since = tick
            held = self._unsaid_since
        else:
            if self._unsaid_since is not None:
                credit = tick - self._unsaid_since
                self.last_on = {mac: at + credit for mac, at in self.last_on.items()}
                self._unsaid_since = None
            held = tick
            for row in on_now.get("rows") or []:
                mac = (row.get("mac") or "").lower()
                if mac:
                    self.last_on[mac] = tick
                    self.last_row[mac] = row
        return {
            mac: self.last_row[mac]
            for mac, at in self.last_on.items()
            if held - at <= self.consider_home
        }
