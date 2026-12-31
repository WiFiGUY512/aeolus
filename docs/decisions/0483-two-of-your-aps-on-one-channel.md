# 0483. A warning where two of the Org's own APs share a channel

- Status: Proposed
- Date: 2026-12-30
- Proposed by: a tester whose two APs both took 5 GHz channel 36, and Griff, who asked for a warning with the cause and the fix. Written up by Claude
- Follows: 0482, which left it to do
- Refines: 0073, 0099

## Context

- **Two APs in reach of each other on one channel share its airtime,** and nothing in Aeolus said so. The person had to find it by comparing the APs' channels.
- **AP coordination (0073) keeps them apart, except in two cases** someone has to mend:
  - it is turned off, for one of them or both;
  - it is on, and the APs refuse each other's messages: each takes only those within 60 seconds of its own clock.
- **The manager could not see the second.** A report said whether a clock is synced, not what it reads.

## Decision

- **A warning, `channel-shared`, keyed by band,** on an AP whose radio is on the channel of another of the Org's APs, or on a block that overlaps it, where one of the two hears the other at -82 dBm or better, and:
  - **coordination is off for this AP.** Each AP with it off says so, and the alert names the others that have it off too. Or:
  - **it is on for both, neither takes the other's messages, and their clocks are more than 60 seconds apart.** It is on the AP whose clock is further from the manager's.
- **It says who shares the channel and how strongly they are heard, the cause, and what mends it.** One alert a radio, whatever the number of others.
- **The report's `time` has `now`,** what the AP's clock read as it made the report. Two APs are compared with each other, so an error in the manager's own clock is in both and does not count.
- **-82 dBm** is where a radio holds back for another's frames. Heard more weakly, the two mostly send over each other.
- **Not where both channels are set by hand.** A person put them there, and coordination would leave them.
- **Not where coordination is on and works.** APs may share a channel for want of a free one, and planned moves wait for their window.

## What it does not see

- **Who hears whom comes from the scan radios, and from coordination itself.** With coordination off, APs with no scan radio listen to nothing, so two of them on one channel are not said.
- **The clock case needs the agent of this release.** An older one says no `now`.

## Checked

- `TestSharedChannels`, `TestSharedAlerts`.
