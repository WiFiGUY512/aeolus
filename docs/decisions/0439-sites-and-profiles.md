# 0439. Sites and profiles, and a frame with a rail

- Status: Accepted
- Date: 2026-12-13
- Proposed by: Griff, on 2026-12-12: the interface first, before the demo, and "something less generic than folders". He chose the words, the look and the layout together, with sites and profiles for the two trees, from the mockup canvas drawn that night.
- Refines: 0013, 0032, 0042, 0047, 0435, 0437

## Context

The UI called both trees' nodes **folders**, the trees **Locations** and **Services**, and the place new APs wait **Landing Zone**. Those are the words of a file manager, not of a Wi-Fi network: a person thinks of where the APs are as sites, and of a set of networks as a profile. A demo and a front page were about to show the UI to people outside the lab, so the words and the frame had to be right first.

The frame was a dark bar along the top with nine tabs, the search and the account in it, and every action on a page in a row of small buttons beside its name. On an AP that row held twelve buttons.

## Decision

### The words

| Was | Is |
|---|---|
| Locations | **Sites** |
| Services | **Profiles** |
| a folder (in Locations) | a **site** |
| a folder (in Services), a services folder | a **profile** |
| Landing Zone | **New APs** |
| Offered at, Offer at…, Offers | **Used at**, **Use at…**, **Uses** |
| Problems, and Assurance | **Health**, one tab |

- **Only what people read changes.** The API, the change log, the MCP tools and the stored IDs keep `locations`, `services`, `folder`, `add-folder`, `remove-folder` and `landing-zone`. A log written before keeps replaying as it did.
- **New APs is a name shown, not stored.** Landing Zone's name comes from the change log's built-in set (0032), so the UI shows it as New APs while it is still named Landing Zone. A rename of it is shown as it is.
- **The manager's own messages** say site, profile and New APs where a person reads them: refusals, "in use" and the change log's step names. Field names in a message (`folder`, `system.advisor.key`) stay as the API spells them.
- **Health** has four parts: Alerts, Rogues, Rogue DHCP and Tests, the last one what was Assurance.

### The addresses

- A site is `#/sites/<id>/<tab>`, a profile `#/profiles/<id>/<tab>`.
- `#/locations/…` and `#/services/…` still work: the page rewrites them to the new address in place, so a bookmark or a link in an old alert lands where it meant to.
- `…/problems/<part>` goes to `…/health/<part>`, and `…/assurance` to `…/health/tests`.

### The layout

- **A dark rail on the left,** 78 pixels: the mark at its top (0437), then Sites, Profiles, Library, Changes, Advisor and Admin, each an icon over its name. The page's own section is lit.
- **A light bar across the top:** the Org's name, Find (Ctrl K or ⌘K), and the account's menu, which holds the theme, Suggest a feature, My account, Sign out and the release.
- **A page's head:** its name and what it is on the left. On the right: the one action used most (New site… or New profile…, or on an AP Terminal and Capture), Overrides, and **⋯**, which holds the rest: Rename…, Move…, Remove, and on an AP the actions, Reboot…, Test window…, Ask the advisor, Replace… and Delete…. What removes is last, in red.
- **On a narrow screen** (760 pixels or less) the rail lies along the top as a row.

### The look

- The rail uses the header's dark (`--head`), with the mark's own cyan for the lit section.
- Buttons in a head are one height, 42 pixels, beside Overrides.
- Panels keep their 12-pixel corners; the page keeps its density (0284).

## Consequences

- The demo (0438) and the front page are made from this frame.
- A new page or tab says site and profile from the start. `words.js` holds the words for each tree, so a tree is named in one place.
- The user guide and the concepts page say sites and profiles; the API reference keeps the API's words.
- Old screenshots in decisions still show folders and the top bar. They are not redrawn.
