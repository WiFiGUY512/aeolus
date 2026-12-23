#!/usr/bin/env python3
"""Takes the integration's own client through a real, running manager.

Not a pytest test: it needs a manager to talk to, and an account there
whose only role is viewer. It makes one token and revokes it, and changes
nothing else.

    python tests/live_check.py <address> <fingerprint> <account> <password file>

<fingerprint> is the manager's own word for its certificate, as
`aeolus fingerprint` or the app's Log says it. The password is read from a
file so it is in no argument. Run it from deploy/homeassistant, in an
environment with Home Assistant installed (the client is imported from
the integration as Home Assistant imports it).
"""

from __future__ import annotations

import asyncio
from pathlib import Path
import sys

import aiohttp

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from custom_components.aeolus_wifi_manager.api import (  # noqa: E402
    AeolusClient,
    AeolusError,
    CannotConnect,
    CertificateChanged,
    InvalidAuth,
    async_fetch_fingerprint,
    parse_address,
    parse_fingerprint,
)

passed = 0


def ok(what: str) -> None:
    global passed
    passed += 1
    print(f"  ok    {what}")


def die(what: str) -> None:
    print(f"  FAILED  {what}", file=sys.stderr)
    sys.exit(1)


async def main(address: str, fingerprint: str, account: str, password_file: str) -> None:
    password = Path(password_file).read_text(encoding="utf-8").strip()
    host, port = parse_address(address)

    shown = await async_fetch_fingerprint(host, port)
    if parse_fingerprint(shown) != parse_fingerprint(fingerprint):
        die(f"the manager shows {shown}, not the fingerprint given")
    ok("the certificate shown is the one the manager names")

    async with aiohttp.ClientSession(cookie_jar=aiohttp.DummyCookieJar()) as session:
        wrong = ":".join(["00"] * 32)
        try:
            await AeolusClient(session, host, port, wrong).async_whoami()
            die("a manager with another certificate than the one pinned was talked to")
        except CertificateChanged as err:
            if parse_fingerprint(str(err)) != parse_fingerprint(fingerprint):
                die("the refusal does not say the certificate that was shown")
        ok("pinned to another certificate, nothing is sent and the one shown is said")

        client = AeolusClient(session, host, port, fingerprint)
        try:
            await client.async_whoami()
            die("a read with no token was answered")
        except InvalidAuth:
            ok("a read with no token is refused")
        try:
            await client.async_sign_in(account, password + "x")
            die("a wrong password signed in")
        except InvalidAuth:
            ok("a wrong password is refused")

        cookie = await client.async_sign_in(account, password)
        whoami = await client.async_whoami(cookie)
        if whoami.get("owner") or set(whoami.get("anywhere") or []) != {"view"}:
            die(f"the account may do more than view: {whoami.get('anywhere')}, owner {whoami.get('owner')}")
        ok(f"signed in as {whoami['account']}, who may only view; the manager is {whoami.get('version')}")
        org = await client.async_org_name(cookie)
        token_id, token = await client.async_issue_token(cookie)
        ok(f"the Org is {org!r}; a token of the account's own was made")
        await client.async_sign_out(cookie)
        try:
            await client.async_whoami(cookie)
            die("the session still answers after signing out")
        except InvalidAuth:
            ok("signed out: the session the password opened is ended")

        reader = AeolusClient(session, host, port, fingerprint, token)
        aps, down, alerts = await asyncio.gather(reader.async_aps(), reader.async_down(), reader.async_alerts())
        if not isinstance(aps, list) or not isinstance(down, dict) or not isinstance(alerts.get("alerts"), list):
            die("the reads did not come back in the shapes the integration takes")
        ok(f"with the token alone: {len(aps)} access points, {len(down)} down, {len(alerts['alerts'])} alerts, counts {alerts.get('counts')}")

        # The two summaries: how many clients are on, and (for presence,
        # where a person turns it on) which. A viewer may read both.
        org_id, _ = await reader.async_org()
        if not org_id:
            die("the token sees no Org to ask a summary of")
        counted, on_now = await asyncio.gather(reader.async_summary("aps", org_id), reader.async_summary("clients", org_id))
        if not isinstance(counted.get("rows"), list) or not isinstance(on_now.get("rows"), list) or "counts" not in counted:
            die("the summaries did not come back in the shapes the integration takes")
        ok(f"the summaries: clients counted {(counted.get('counts') or {}).get('clients')}, {len(counted['rows'])} access point rows, {len(on_now['rows'])} clients on now")

        # The token cannot change anything: a harmless change is tried, and must be refused.
        try:
            await reader._request("POST", "/v1/changes", json={"op": {"kind": "add-folder", "tree": "locations", "node": "live-check", "parent": "landing-zone"}})  # noqa: SLF001
            die("the token made a change: the account is not view-only")
        except InvalidAuth:
            die("the token was refused outright where a change should be forbidden")
        except CannotConnect as err:
            if "HTTP 403" not in str(err) and "HTTP 404" not in str(err) and "HTTP 400" not in str(err):
                die(f"a change with the token answered oddly: {err}")
            ok(f"the token cannot change anything ({str(err).split(': ')[-1]})")

        await reader.async_revoke_token(token_id)
        try:
            await reader.async_whoami()
            die("the token still answers after it was revoked")
        except InvalidAuth:
            ok("the token revoked itself, and is refused from then on")

    print(f"aeolus-integration-live: {passed} checks passed against a running manager at {address}. Not a test in Home Assistant")


if __name__ == "__main__":
    if len(sys.argv) != 5:
        print(__doc__, file=sys.stderr)
        sys.exit(2)
    try:
        asyncio.run(main(*sys.argv[1:]))
    except AeolusError as err:
        die(f"{type(err).__name__}: {err}")
