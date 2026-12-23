# 0460. A read-only Home Assistant integration

- Status: Accepted (Griff, 2026-12-21: "Merge #590 and #591"). Released in v0.432.0, which was published on 2026-12-22 as files to try; the repository it ships in is 0459's, `WiFiGUY512/aeolus-homeassistant`, made that day with v0.433.0. Not yet loaded into a running Home Assistant
- Date: 2026-12-20
- Proposed by: Griff ("a separate optional read-only integration"; "Do not grant Home Assistant general admin access"). Written up by Claude
- Builds on: 0458 (the app), 0459 (where it is published), 0176 and 0177 (accounts, tokens, roles), 0033 and 0375 (the manager's own certificate, pinned by each access point)

## Context

The app of 0458 puts the manager on Home Assistant OS. It puts nothing of the Wi-Fi into Home Assistant itself: no entity says an access point is down, and no automation can wait for one. That is what Home Assistant users expect of anything they install, and it is most of what would make them care.

Three things about the manager decide how an integration must be made:

- **Its certificate is its own.** No public authority signed it, so a client either checks nothing, or checks the one thing that is known: the certificate's fingerprint, as every access point does (0033). Checking nothing is how a home network's passphrases reach whoever answers at that address.
- **Its API changes things.** One token of an admin can rename every network. Home Assistant runs other people's code (custom integrations, apps), keeps tokens in a file, and puts that file in backups.
- **Its records name people's devices.** `/v1/clients` is who was home, and when.

## Decision

An integration, `custom_components/aeolus`, in `deploy/homeassistant/`. Its domain is `aeolus`. (Since 0468 the folder and the domain are `aeolus_wifi_manager`: another integration in Home Assistant's Marketplace has `aeolus`. HACS, named below, is that Marketplace since Home Assistant 2026.11.) It is optional and apart from the app: either works without the other, and it watches a manager wherever that runs.

- **It reads, and holds only what can read.**
  - It asks `GET /v1/aps`, `/v1/aps/alive`, `/v1/alerts` and `/v1/whoami` every 30 seconds, and `/v1/trees/locations` once, for the Org's name. Nothing else.
  - The config flow signs in once with an account and password, and **refuses the account if it is an owner or holds any right but `view` anywhere.** The refusal says to use a viewer. An admin's password typed there is used for one `whoami` and the sign-out.
  - It then makes a token of that account's own (`POST /v1/tokens`, which an account may do for itself), ends the session, and keeps the token and its id. **The password is never stored.** The token shows on the account's page as "Home Assistant (read-only integration)".
  - Removing the integration revokes the token (`DELETE /v1/tokens/{id}`: a token may revoke itself). Signing in again revokes the one held before.
- **The certificate is pinned, and a person confirms it.**
  - The flow fetches the certificate the address shows, unchecked, for one purpose: to show its SHA-256 fingerprint. The person compares it with the manager's own word (the app's Log, `aeolus fingerprint`), or pastes the manager's and has it compared.
  - Every request from then on is pinned to that fingerprint (`aiohttp.Fingerprint`). Verification is never turned off, for this integration or for Home Assistant.
  - A manager that shows another certificate is refused, the entities go unavailable, and Home Assistant asks the person to sign in again, showing the new fingerprint beside the old. It is never taken by itself.
  - The fingerprint is also how the entry is known: the same manager at two addresses is one manager. The entities are known by the entry, so a manager that comes back with a new certificate keeps every entity and automation.
- **What it shows** is in `deploy/homeassistant/INTEGRATION.md`: for the manager, whether anything needs attention, counts of access points, of those down, of critical alerts and warnings, and an event for each new alert; for each access point, connected, needs attention, settings applied, settings state, firmware, last seen.
  - **The manager's own word is used, not a second opinion.** Down is `/v1/aps/alive`. The counts are the manager's `counts`. An alert in maintenance or taken in hand is not attention, as on the manager's pages.
  - **The manager away is not an access point down.** Entities are unavailable then.
  - **The alert event fires once for an alert that was not there at the poll before,** and never for what was already there when Home Assistant started.
  - Access points appear and go as the manager lists them, and are renamed as it renames them; one gone can be removed by hand.
  - Its icon is the mark, in `brand/`, drawn by `deploy/homeassistant/icon.py` as the app's is. Nothing is sent to Home Assistant's brands repository.
- **Not in it:** clients, presence, and anything that changes the Wi-Fi. Client tracking, when it comes, is a thing a person turns on (the brief's "opt-in"), with its own decision.
- **Extending it is a row.** Sensors are tables (`MANAGER_SENSORS`, `AP_SENSORS`), the alert's fields a tuple; a new read is a method on the client.
- **It ships beside the app, in the same small repository** (0459). `make.sh` puts `custom_components/aeolus`, `hacs.json` and the examples at that repository's top, with the release's version in `manifest.json`. One address is then both the Home Assistant app repository and a HACS custom repository. Nothing is submitted to HACS's default list, or to Home Assistant's brands, without Griff.

## What was run (2026-12-20)

- **Home Assistant's test harness** (pytest-homeassistant-custom-component 0.13.316, Home Assistant 2026.2.3, Python 3.13, in the WSL test distro): 22 passed. The config flow (a viewer taken, an admin refused with no token made, wrong and temporary passwords, lockout, a fingerprint typed and compared, no manager, the same manager twice, signing in again with a changed certificate); the entities on the demo's hotel; an access point down and back; a new alert firing once; maintenance; an access point added and one gone; the manager away; a token refused; a certificate changed; the token revoked at removal; two alerts at one poll as two events; an access point renamed and flashed; which devices may be removed; diagnostics that hold no token, address, account or MAC address; and the two examples run as automations. The manager in these is made up, answering with what the demo's manager said. One behaviour was broken on purpose to see its test fail.
- **A real manager** (the v0.429.0 image, rootless podman, amd64), with an account given only viewer: `tests/live_check.py`, 10 passed. The pin, a wrong pin refused before anything is sent, sign-in, the viewer check, the token made, the session ended, the three reads with the token alone, a change with the token refused (403), and the token revoking itself.
- **Home Assistant's own validator, hassfest** (its official image, `ghcr.io/home-assistant/hassfest`, run locally on a copy): the manifest, strings, config flow and brand pictures. Invalid integrations: 0.
- `make.sh --image` puts the integration in the repository, versioned, with its front page and the licence.

## Not shown

- **The integration has not been loaded into a running Home Assistant.** No page of its config flow has been seen, and no entity of it on a dashboard. The test Home Assistant has no user yet: making its owner account is Griff's.
- No access point was joined to the manager in any of this: the real manager's lists were empty, and the hotel's are a recording.
- Home Assistant 2026.12 itself (the harness carried 2026.2.3). HACS installing it, and HACS's own validation, which runs on GitHub.
- The lab's CI does not run these tests: the runner has no Home Assistant harness. They are run by hand until it does.

## Consequences

- A Home Assistant user gets Wi-Fi they can automate on, from a manager they keep whole control of: Home Assistant cannot change it, and losing Home Assistant's files loses a token that can only look and can be revoked in one click.
- The manager's API is now used by something outside its own pages and MCP server. The fields the integration reads are few, and named in one file (`api.py`, and the sensor tables): a change to `/v1/aps`, `/v1/aps/alive` or `/v1/alerts` has one more reader to think of.
- A viewer sees every access point and alert under its grants. A viewer of one site's folder gives Home Assistant that site only.
