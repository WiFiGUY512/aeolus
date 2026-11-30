# 0404. A full uplink says whose traffic it was

- Status: Accepted (Griff, 2026-11-21: "fix the small things found today")
- Date: 2026-11-21
- Proposed by: Claude, from a C-460's alert during a speed test run on the AP itself
- Refines: 0351 (the wire as a choke point)

## Context

- **An uplink that ran full says so, with which way** (0351): "out of the AP, from its clients: there the wire, not the Wi-Fi, held its clients back".
- **On 2026-11-21 a speed test ran on a C-460 itself,** 9.3 Gbit/s from the AP to a server. Its alert said the traffic was from its clients, and that the wire held them back. It had no client sending.
- **The manager has what the AP's Wi-Fi clients moved,** each radio's minutes (0207).

## Decision

- **Where an uplink ran full, the manager looks up what the AP's Wi-Fi clients moved in the minutes it was full,** the way each was full: what they sent where it was full out of the AP, what they were sent where it was full into it.
- **Where that is under half of what the wire carried, the alert says so,** and whose it was then: "its Wi-Fi clients moved 4% of that, so it was the AP's own traffic, or that of what is plugged in to it". It does not say the wire held the clients back.
- **Half or more, the alert is as before.** So is one for a minute the radios' minutes do not have.

## Consequences

- **What is plugged in to an AP's other ports** is not told from the AP's own traffic: both are the wire's and not the radios'.
- **The radios' minutes are looked up only for an uplink that ran full.**

## Checked

- **The alert:** most of it its clients', as before; 4% of it theirs, said so, with no word of the wire holding them back; a full minute the radios' minutes do not have, as before.
- **Not seen yet:** on a live AP. The next uplink that runs full says which.
