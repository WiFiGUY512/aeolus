# 0355. Steering in the client list

- Status: Accepted (Griff, 2026-11-13: "should we have it so when you see a client in the tabs (list) it shows what roaming attributes or enhancements are applied to those clients artificially?", then "1", to build it as proposed)
- Date: 2026-11-13
- Proposed by: Griff. Written up by Claude
- Refines: 0138 (steering a network at a time), 0300 (keep on 6 GHz), 0319 (where a client belongs), 0321 (the nearest AP), 0353 (a client left alone)

## Context

- **What Aeolus does to a client was found in pieces:**
  - a person's rule, on the client's own page (0319, 0321, 0353);
  - a struggling client, in the sticky list (0340);
  - an asking, on the Networks page once it ended (0139).

  What steering does to a client now was nowhere:
  - kept on 6 GHz, its lower bands barred (0300);
  - left alone half an hour after it came back from a move (0138);
  - held down after falling back;
  - its rule of the nearest stopped here (0321).

  When a device misbehaves, the first question is whether Aeolus has a hand in it.
- **The client list already loads each AP's config and latest report.** The config holds the composed `homes`, the report its steering's networks and last askings. Only what steering does now was missing: the daemon kept it in memory and said it to no one.

## Decision

- **The steering daemon says what it does to each client on the AP now,** in its summary, which the agent reports as `steer.clients`. It covers the clients with something to say, at most 64, the latest joined first, each time in seconds:
  - `kept` on 6 GHz for so long;
  - `rest`, left alone for so long yet;
  - `down`, not asked or held up for so long yet;
  - `stopped`, its rule of the nearest stopped here so long ago;
  - `asking`, an asking under way: its way, the bands, why, and how long ago.
- **Each steered network says its other ways too:** `keep`, `community` and `scan`, beside `suggest`, `hold` and `sticky`.
- **The client list gains a Steering column,** shown by default, beside Rate. It is a dash for a client steering does nothing to. Otherwise it shows a few chips:
  - **What a person set:**
    - "left alone";
    - "nearest AP";
    - "pinned" (to its AP, or named where it is elsewhere);
    - "steered to N APs";
    - the bands set.
  - **What steering does now:**
    - "steered to 6 GHz" (first "kept on 6 GHz": Griff found "steered to" plainer, 2026-12-13);
    - "resting";
    - "kept down", only where something would ask it up: its network there asks or holds clients up a band, and it was seen on a higher band.
    - "nearest paused";
    - "being asked".

    Each says more on hover, such as how long it has left.
  - **Under them, its latest asking on that AP in the last half hour:** "asked up to 6 GHz 4 min ago: refused".
  - **Hovering the cell names the network's ways on that AP.** For example: "Home Wi-Fi here: band steering, keep on 6 GHz, community sharing". They are not a chip on every row: each would say the same on every client of the network.
  - It sorts by how much steering does to it.

## Consequences

- **Whether Aeolus has a hand in a client is read off its row.**
- **What it does now is as fresh as the AP's latest report,** a few minutes at most. An asking lasts seconds and is seldom caught under way; its end is the line under the chips.
- **An agent from before this says no `clients`:** its clients show their rules and askings alone. A manager from before it would refuse a report that has them, as a field it does not know, so the manager goes first, as each release does.
- **Checked:**
  - agent/test/steer.uc: a client kept on 6 GHz, one asked up, one resting and one with nothing to say, and the network's ways. Without the daemon's clock, nothing is said, as the earlier summary.
  - steer_test.go: the manager keeps the entries well said, and drops one with no MAC, a time below none, a way there is none of, or a band there is none of.
  - The column, drawn in the UI harness from a report and config like these: left alone, pinned with resting and being asked, kept on 6 GHz with a refused asking under it, and an asking alone.
- **Kept down is said only where it bears (2026-12-13).** A sticky asking that moves a client leaves it unasked up a band for a while, whatever the client or network; on a 2.4 GHz-only device, or on a network that steers no one up (an IoT network), that is a pause on nothing, and its chip only puzzled (a well pump switch on Home Wi-Fi IoT, sent off by sticky and back). Griff: "its only a 2.4 and won't ever be steered … this will just cause confusion". The agent says `down` only where its network on that AP has band steering or the 2.4 GHz hold and the client was seen on a higher band; the column shows it only where the network has one of those, which hides it at once from agents before the fix. agent/test/steer.uc: kept down said of a client seen on 5 GHz, not of one only on 2.4 GHz, nor of one on a network without them.
