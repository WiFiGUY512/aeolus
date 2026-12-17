# 0440. Switch logins in the Library: one for a site, or one of a switch's own

- Status: Accepted
- Date: 2026-12-13
- Proposed by: Griff, on 2026-12-13: "I want a switch management profile button some where where we can add in the u/p snmp creds ets, then it becomes a drop down for all the switches". Asked where they live and whether SNMP switches are read too, he chose the Library, and reading by SNMP. Then, before it merged: "there should be a library that can store all of them then we can apply one site wide but also go into a switch and directly switch it to another profile. Customizing that one or a few switches".
- Refines: 0168, 0357, 0085

## Context

The manager reads the lab's switches (0168, 0357) with one user and password per site: `system.switches.addresses`, `.user` and `.password`, set together on one node. That fit when every switch was an Arista with the same `aeolus` account. It stopped fitting when:

- **One of the lab's Aristas has no `aeolus` account.** It has refused the manager since 2026-11-13. It has a management account of its own, and the only way to use it was to change the login for every switch at the site.
- **Not every switch speaks eAPI.** The lab's RUCKUS ICX switches and the MikroTik answer SNMP, not Arista's eAPI.
- **The login was buried.** It was set in Settings, System, not where the switches are shown.

## Decision

### A switch login is a Library item

The Library (0015, 0085) gains **switch logins**: named ways in, each made once and picked for any number of switches.

| Way | What it holds |
|---|---|
| `eapi` | a user and its password (Arista's eAPI over HTTPS) |
| `snmp`, version `2c` | a community |
| `snmp`, version `3` | a user; `auth` (none, md5, sha, sha224, sha256, sha384, sha512) and its password; `privacy` (none, des, aes, aes192, aes256) and its password, which needs auth |

Each may carry a `port` where the switch does not answer on its usual one.

- **Kinds.** `set-switch-login` makes or changes one, `remove-switch-login` takes one away. The ID is made from the name where none is given.
- **Secrets are sealed per login and field**, under `switch_logins.<id>.<field>`. A sealed value opens under no other path, so one cannot be moved to another login, or sent in already sealed. A secret left out on a change keeps the one before. A field the login's way does not use is dropped.
- **Shown, never said.** `GET /v1/library` lists `switch_logins` with each secret as `{sealed: true}`, and the switches each login reads, by site.
- **Not removable while used.** `remove-switch-login` is refused, with who uses it, while it is a site's login or a switch's own.

### A site has a login; a switch may have its own

- **The site's login**, `system.switches.login`, is a login's ID. Every switch of `system.switches.addresses` is read with it. It inherits as any field does: set at the Org, it is every site's; a site sets its own to differ.
- **A switch's own login**: a switch named in `system.switches.by.<login>` is read with that login in place of the site's. The list is of addresses, as `system.switches.addresses` is, so one login can be a few switches' own.
- **An AP's switches** are first those its sites give a login of their own, then the rest of its site's switches, with the site's login. An address named twice is read the first way.
- **No login for the rest:** they are said not read, with why, and the switches with their own are still read.
- **A login the Library has not is refused**, for the site or a switch, as a template picked that the Library has not been (0085).
- All are manager-only, never sent to an AP.

### Only an Org admin

A switch login signs in for the whole Org, and naming a switch where a login applies sends that switch its secret. So making, changing or removing a login, and setting any `system.switches` field, needs admin at the Org's root. An admin of one site cannot point a login at an address of their choosing.

### The old login moves itself

When the manager starts, each site's own user and password move to the Library:

- **A login is made of them**, named for the user, its password opened and sealed anew for the login. One already there with the same user and password is used instead.
- **It becomes the site's login**, and the site's own user and password are unset, in one batch. The site's addresses stay as they are. A site that already has a login of the Library only lets its own user and password go.
- **The manager does this in its own name.** `authorizeSystem` lets it make a login that is not there yet, set `system.switches.login`, and unset the old user and password. Nothing else: it changes no login there is.

Switches read as before, and no one types the password again.

### Where a person sees it

- **Library, Switch logins:** the logins, each with its way and the switches it reads; New login…, and Edit and Remove on each, for an Org admin. The form shows only the fields of its way, and a secret field left empty keeps the one before.
- **A site's Wired, Switches, Switches…:** the site's login (or "As above", from where it is set), then each switch named there with its login: "The site's login" or one of its own, and Add switch. Saved as one change. This replaces the System section's editor that 0168 put there.
- **Each switch's panel:** a Login pulldown, the site's or one of its own, saved as soon as it is picked. A switch named above says with which login, and links to where it is named, where it is changed.

### Reading by SNMP comes next

This decision builds the logins and the picking. A switch on an SNMP login is said not read yet, by name, until the SNMP reader lands. That reader will be pure Go (gosnmp, as the manager is built with `CGO_ENABLED=0` for arm64, arm7, mipsle and mips). It will make the same `eapi.Switch` the eAPI reader makes, from IF-MIB, LLDP-MIB, Q-BRIDGE-MIB, IP-MIB and the route table, with port and VLAN names as Arista's.

## Consequences

- That Arista can be read: an Org admin makes a login of its management account and picks it on that switch's own panel.
- A site, or the whole Org, is read with one login, and any switch can differ from it.
- `system.switches.user` and `.password` stay in the schema, so a log written before replays, and a site can still set them; the manager moves them at its next start.
- The path trace (0168) and the port reading (0357) read a switch the same way, through one `switchesFor`.
