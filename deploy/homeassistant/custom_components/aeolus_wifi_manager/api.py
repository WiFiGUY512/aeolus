"""A small client for the Aeolus manager's API. It reads, and no more.

The manager serves a certificate of its own, which no public authority
signed. It is checked all the same: every request is pinned to the
SHA-256 fingerprint the person confirmed, as an access point pins it. A
manager that shows another certificate is refused, never trusted.
"""

from __future__ import annotations

import asyncio
import hashlib
from json import loads as json_loads
import ssl
from typing import Any

import aiohttp
from yarl import URL

from .const import DEFAULT_PORT, MAX_PAGES, PAGE, REQUEST_TIMEOUT, TOKEN_REASON

SESSION_COOKIE = "aeolus_session"


class AeolusError(Exception):
    """Something went wrong talking to the manager."""


class CannotConnect(AeolusError):
    """The manager did not answer, or not as a manager does."""


class CertificateChanged(AeolusError):
    """The manager showed a certificate other than the one confirmed."""


class InvalidAuth(AeolusError):
    """The account, password or token was refused."""


class MustChangePassword(AeolusError):
    """The account holds a temporary password, to be changed in Aeolus first."""


class TooManyTries(AeolusError):
    """The manager is slowing sign-ins from here; try again later."""


class InvalidAddress(AeolusError):
    """What was typed is not an address of a manager."""


def parse_address(text: str) -> tuple[str, int]:
    """The host and port of what a person typed: a name or an address, with
    or without https://, a port and a path."""
    text = text.strip()
    if not text:
        raise InvalidAddress
    if "://" not in text:
        # A bare IPv6 address has colons and no brackets.
        if text.count(":") > 1 and not text.startswith("["):
            text = f"[{text}]"
        text = f"https://{text}"
    try:
        url = URL(text)
    except ValueError as err:
        raise InvalidAddress from err
    if url.scheme != "https" or not url.host:
        raise InvalidAddress
    try:
        port = url.explicit_port or DEFAULT_PORT
    except ValueError as err:
        raise InvalidAddress from err
    return url.host, port


def format_fingerprint(digest: bytes) -> str:
    """A fingerprint as the manager and its installer print it."""
    return ":".join(f"{b:02X}" for b in digest)


def parse_fingerprint(text: str) -> bytes:
    """The 32 bytes of a SHA-256 fingerprint, however it was written."""
    digest = bytes.fromhex(text.replace(":", "").replace(" ", "").strip())
    if len(digest) != 32:
        raise ValueError("not a SHA-256 fingerprint")
    return digest


def _fetch_certificate(host: str, port: int) -> bytes:
    """The certificate a host shows, unchecked: only to say its fingerprint,
    for a person to compare with the manager's own word."""
    pem = ssl.get_server_certificate((host, port), timeout=REQUEST_TIMEOUT)
    return ssl.PEM_cert_to_DER_cert(pem)


async def async_fetch_fingerprint(host: str, port: int) -> str:
    """The fingerprint of the certificate the host shows now."""
    loop = asyncio.get_running_loop()
    try:
        der = await loop.run_in_executor(None, _fetch_certificate, host, port)
    except (OSError, ValueError) as err:
        raise CannotConnect(str(err)) from err
    return format_fingerprint(hashlib.sha256(der).digest())


class AeolusClient:
    """One manager, at one address, known by one certificate."""

    def __init__(
        self,
        session: aiohttp.ClientSession,
        host: str,
        port: int,
        fingerprint: str,
        token: str | None = None,
    ) -> None:
        self._session = session
        self._base = URL.build(scheme="https", host=host, port=port)
        self._pin = aiohttp.Fingerprint(parse_fingerprint(fingerprint))
        self._token = token

    @property
    def url(self) -> str:
        """Where the manager's pages are."""
        return str(self._base)

    async def _request(
        self,
        method: str,
        path: str,
        *,
        json: Any = None,
        cookie: str | None = None,
        params: dict[str, str] | None = None,
    ) -> tuple[Any, aiohttp.ClientResponse]:
        headers = {"Accept": "application/json"}
        if cookie is not None:
            headers["Cookie"] = f"{SESSION_COOKIE}={cookie}"
            # The manager takes a change made with the cookie only with this.
            headers["X-Aeolus-Session"] = "1"
        elif self._token is not None:
            headers["Authorization"] = f"Bearer {self._token}"
        try:
            resp = await self._session.request(
                method,
                self._base.join(URL(path)),
                json=json,
                params=params,
                headers=headers,
                ssl=self._pin,
                allow_redirects=False,
                timeout=aiohttp.ClientTimeout(total=REQUEST_TIMEOUT),
            )
            text = await resp.text()
        except aiohttp.ServerFingerprintMismatch as err:
            raise CertificateChanged(format_fingerprint(err.got)) from err
        except (aiohttp.ClientError, TimeoutError) as err:
            raise CannotConnect(str(err) or type(err).__name__) from err
        try:
            body = json_loads(text) if text else None
        except ValueError:
            body = None
        if resp.status == 401:
            raise InvalidAuth
        if resp.status == 429:
            raise TooManyTries(resp.headers.get("Retry-After", ""))
        if resp.status == 403 and isinstance(body, dict) and body.get("must_change"):
            raise MustChangePassword
        if resp.status >= 400 or not isinstance(body, dict):
            raise CannotConnect(f"{method} {path}: HTTP {resp.status}")
        return body, resp

    # Signing in once, to make a token. Nothing here is kept but the token.

    async def async_sign_in(self, account: str, password: str) -> str:
        """Signs in with a password, and answers the session's cookie."""
        body, resp = await self._request(
            "POST", "/v1/session", json={"account": account, "password": password}
        )
        if body.get("must_change"):
            raise MustChangePassword
        morsel = resp.cookies.get(SESSION_COOKIE)
        if morsel is None or not morsel.value:
            raise CannotConnect("the manager gave no session")
        return morsel.value

    async def async_issue_token(self, cookie: str) -> tuple[str, str]:
        """Makes a token of the signed-in account's own: (id, token)."""
        body, _ = await self._request(
            "POST", "/v1/tokens", json={"reason": TOKEN_REASON}, cookie=cookie
        )
        return body["id"], body["token"]

    async def async_sign_out(self, cookie: str) -> None:
        """Ends the session the password opened."""
        await self._request("DELETE", "/v1/session", cookie=cookie)

    async def async_revoke_token(self, token_id: str) -> None:
        """Revokes this integration's own token, when it is removed."""
        await self._request("DELETE", f"/v1/tokens/{token_id}")

    # Reads.

    async def async_whoami(self, cookie: str | None = None) -> dict[str, Any]:
        """The account, what it may do, and the manager's release."""
        body, _ = await self._request("GET", "/v1/whoami", cookie=cookie)
        return body

    async def async_org(self, cookie: str | None = None) -> tuple[str | None, str | None]:
        """The Org's ID and name, as the account sees the top of its tree."""
        body, _ = await self._request("GET", "/v1/trees/locations", cookie=cookie)
        for node in body.get("nodes", []):
            if node.get("kind") == "org":
                return node.get("id"), node.get("name") or node.get("id")
        return None, None

    async def async_org_name(self, cookie: str | None = None) -> str | None:
        """The Org's name."""
        return (await self.async_org(cookie))[1]

    async def async_summary(self, of: str, node: str) -> dict[str, Any]:
        """A summary of everything the account can view under a node, as
        it is now: `aps` for each access point's clients and the totals,
        `clients` for the clients on now. Read in pages; `counts` and
        `coverage` are the first page's, `rows` every page's, and
        `truncated` says there was more than was read."""
        out: dict[str, Any] = {}
        rows: list[dict[str, Any]] = []
        cursor: Any = None
        for _ in range(MAX_PAGES):
            params = {"of": of, "node": node, "limit": str(PAGE)}
            if cursor is not None:
                params["cursor"] = str(cursor)
            body, _ = await self._request("GET", "/v1/summary", params=params)
            if not out:
                out = body
            rows += body.get("rows") or []
            cursor = body.get("next")
            if cursor is None:
                break
        out = {**out, "rows": rows, "truncated": cursor is not None}
        out.pop("next", None)
        return out

    async def async_aps(self) -> list[dict[str, Any]]:
        """Every access point the account can view."""
        body, _ = await self._request("GET", "/v1/aps")
        return body.get("aps") or []

    async def async_down(self) -> dict[str, str]:
        """The access points that are down, and since when."""
        body, _ = await self._request("GET", "/v1/aps/alive")
        return body.get("down") or {}

    async def async_alerts(self) -> dict[str, Any]:
        """What needs attention, and how many of each severity."""
        body, _ = await self._request("GET", "/v1/alerts")
        return body
