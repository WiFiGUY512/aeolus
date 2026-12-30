# 0476. An AP's name is apart from its hostname

- Status: Accepted
- Date: 2026-12-29
- Proposed by: Griff: "should we be able to add a name in the process? also should it be different than the hostname, maybe people want to keep the hostname as openwrtXXXX but want to name it something like kitchen AP", and "yes, build it that way". Written up by Claude
- Refines: 0474 (adopting an AP), 0177 (rights)
- Supersedes: 0076's "An AP's name in Aeolus is its hostname"

## Context

- **An AP's name was its hostname,** one thing (0076). So a name had no spaces, and naming an AP in Aeolus changed what DHCP, DNS and LLDP call it.
- **An AP had no name of its own as it was adopted** (0474): it came as `OpenWrt17ff`, and was renamed after.

## Decision

- **The name** is what Aeolus calls the AP, on every page: any 1 to 64 characters, none of them control characters, and no other AP's, whatever its case.
- **The hostname** is a setting of the AP's own, `system.hostname`: a hostname label, and no other AP's. It is set on the AP, never on a site or in a template. It is on the AP's page, under Settings.
- **Renaming an AP does not change its hostname,** and no longer changes its config.
  - An AP with no hostname of its own has its name's, made one, as 0076 has it. The first rename sets its hostname to what it was. The entry in the change log says so (`hostname`), which the manager fills in, whatever the caller sent.
  - A rename logged before this has none, and is replayed as it was made: the hostname followed.
- **APs there already** keep their names and hostnames, and are sent no new config.
- **Adopting takes a name** (0474), if one is given. The AP keeps the hostname it came with. A name another AP has is refused before the AP is touched.
- **One that comes as `OpenWrt`** is still named, and has for its hostname, `OpenWrt` and the last four hex digits of its MAC (0076), so that new APs tell apart.
- **The config an AP gets has the same form,** `ap.hostname`, so no agent changes.

## Consequences

- Who may rename an AP is as it was: the aps right. Its hostname is a setting, and needs the configure right.
- A name in Aeolus may differ from the one a router's DHCP list or a switch shows. The AP's page has both.
- An API client that renamed an AP to change its hostname sets `system.hostname` now.

## The New APs page's words

Griff, 2026-12-29, of the page's "What it said": "overly friendly, these are mostly technical people". Its labels are short and technical: Log, Scan, Retry, Uplink port, Login.
