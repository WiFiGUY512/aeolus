# 0486. Settings in sections, the manager under Admin, and a page for the scan radio

- Status: Proposed
- Date: 2026-12-30
- Proposed by: a tester and Griff, who said yes to both layouts. Written up by Claude
- Refines: 0126, 0183, 0219, 0374, 0375

## Context

- **The Org's Settings was one long run of like panels,** and began with what is not a setting: the manager's release, health, backups and certificate.
- **What a scan radio is doing was in three places,** a column, a tile and a chip, none of them with the Spectrum it feeds.

## Decision

- **Settings has three headed sections:** General, Firmware, and AP templates. A panel's title stands on a band of its own.
- **Admin has a part This manager,** for an admin at the Org: updates, health, backups, certificate. When updates and backups run is set there too, with Edit…; they are the Org's settings as before (`system.updates`, `system.backup`), and More settings… no longer lists them.
- **Radios has a part Scan radio.** On an AP: what it does now, which radio it is, its last look, whether AP coordination hears through it, client tests, and how often its driver was bound again. On a site: a line for each AP that has one. Spectrum links to it.

## Consequences

- The update banner's Details leads to Admin, This manager.
- One of those settings set below the Org, where it does nothing, still shows on that site, to be taken away.
