# 0482. AP coordination is on unless it is turned off

- Status: Accepted (Griff, 2026-12-30: "yes turn it on")
- Date: 2026-12-30
- Proposed by: a tester with two APs on one 5 GHz channel, who said it should be on by default. Written up by Claude
- Refines: 0073 (off unless set)

## Context

- **`rrm.enabled` was off unless set.** Each AP then picks its channel alone when its radio starts, and does not know of the others. A tester's two APs both took 36 at 80 MHz, and the setting that keeps them apart was off, under a name, Neighbours, that did not say so.
- **It was off while it was new.** The lab has run it since October, on every AP.

## Decision

- **It is called AP coordination** on the pages. The setting is `rrm.enabled` still; the APs it finds are still neighbours.
- **Unset is on.** The manager writes `rrm.enabled: true` into the config of an AP where nothing sets it, so agents need no change. Off where a site, a template or an AP says off.
- **For every install, not only new ones.** An install that never set it gets it with the update. Nothing restarts: a radio already up moves in the window, 02:00–05:00, and only where another channel is clearly better.
- **An AP takes it up when its agent next starts.** The config changes without a new version, so an AP that runs is not sent it at a poll; an agent asks for its config whole after a start, and applies what differs. The release with this has a new agent, which starts every agent. Tried on the virtual router: on version 48 before and after, with coordination running after its agent's start.
- **With one AP too.** It then has no neighbours, but rates the channels, and may move off a bad one.

## What it costs

- **An AP without a scan radio listens on its other channels** for a moment each, one every 15 seconds at most, not while its own channel is busy. One with a scan radio listens through that, and its serving radios stay on their channels.
- **Where DFS channels are allowed and it was not set,** the 5 GHz radio is set up again once, with the update, to start off those channels (0328).
- **With no time zone set, 02:00–05:00 is by UTC,** which is the evening in America. The AP's page says so, as an alert, and more installs now see it.
- **The APs say they are Aeolus APs** in their beacons, and talk to each other on UDP 16730 over the wire.

## Not done

- **A warning where two of the Org's own APs share a channel and it is off.**
- **What the scan radio does, in one place.** The same tester did not find the spectrum it makes.
