# 0417. Known networks by name, each its own

- Status: Accepted (Griff, 2026-11-28: "Do all 5 of these in that order", the second of five)
- Date: 2026-11-28
- Proposed by: Claude
- Builds on: 0105, 0106 (rogues and rogues.known), 0160 (the wire check), 0345 (changes that end themselves), 0362 (one rule for what a heard network is), 0377 (a radio's BSSIDs by their first bytes)

## Context

- **rogues.known is one flat list of BSSIDs**, with nothing to say what each is or for how long.
- **A test AP is known for a test window by a change that ends itself (0345).** That change sets the whole list, and its end puts back the whole list.
  - On 11-28 one entry, for the O-105's test network, was moved three times for two tests.
  - Two windows open at once would each set, and put back, the other's entry.
- **Ending such a change at the test AP's DOWN raised critical rogue-wired alerts (11-27, 17:49 CST).**
  - The scan radios hold a network they heard until they next look on its channel, about 6 minutes.
  - The test AP was still listed as heard on the wire when it stopped being known.
  - Since then each such change has had to run to its own end.
- **A rogue's alert says to mark it known, but offers no way to.** Griff's Ruckus R670 test AP has raised a critical alert since 07:16 CST on 11-28.

## Decision

- **rogues.named: each known network its own entry.** It is keyed by its BSSID in lower case, whole or its first three, four or five bytes (0377). Each entry has:
  - `name`: what it is;
  - `until`, optionally: a UTC day, or a day and a time, as `maintenance.until` takes it. Unset, it is known for good.
  - Each entry is its own setting, so marking one known or forgetting it leaves every other be. A folder below adds entries of its own, as with `homes`.
- **An entry with until stays known ten minutes past it.** That covers the scan radios' hold, and no change has to wait for it: the entry ends itself.
  - After that, a network still heard is a rogue or a suspect again.
  - An ended entry stays in the settings, saying nothing, until someone forgets it.
- **What is known is one set, everywhere (0362):** rogues.known's plus the named entries that have not ended. That set drives the alerts, Networks heard, Threats, the rogue clients, and what each AP's airscan is told to trust.
- **Networks heard says what a named one is,** `known_as`, and until when, `known_until`.
- **Mark known… asks what it is and for how long:**
  - the length is for good, 1 hour, 4 hours, 1 day or 1 week;
  - Its radio, ticked, marks every network the radio sends;
  - Networks heard sets the entry on the page's folder;
  - a rogue's or a suspect's alert sets it on the alerts' folder, from the alert's own row.
- **Forget… removes the entry that names a network,** or, for one rogues.known lists, takes it off that list as before.
- **rogues.known stays as it is,** for what is already listed. New marks are named.

## Consequences

- **A test window's known AP is one entry with an end:** no change that ends itself, and no waiting past the DOWN.
- **Two windows' test APs are two entries,** and neither touches the other.
- **Someone reading the list sees what each network is,** and until when.
- **Nothing is sent to APs or re-versions one:** rogues.named is the manager's own, as rogues.known is.
- **The R670's alert can be ended from its row:** Mark known…, for good, with its name. That is Griff's call, asked on 11-28.
