# 0413. The devices heard asking, not on

- Status: Accepted (Griff asked for it, 2026-11-27)
- Date: 2026-11-27
- Proposed by: Griff: "We need a page for heard devices, not devices that are online but devices that could get online if they were to do it right, that would cover devices with the wrong ssid, or not asking to get online at all but probing"
- Builds on: 0410 (a client that asks and never joins), 0146 (hostapd's rings), 0118 (a client's attempts), 0378 (the hosts on the APs' ports)

## Context

- **A device that never tries to join leaves no attempt,** so the Clients pages never show it. Examples:
  - one set up with a name no AP has: an old or misspelled SSID;
  - one that keeps to a channel where nothing answers it;
  - one that only looks around.
- **The APs hear every probe request** in hostapd's rings, with the name asked for, the frequency and the signal (0146). Since 0410 they kept only those naming one of their own networks, for the stuck alert.
- **Griff wanted them on a page:** what each device asks for, which AP hears it, and whether it was ever on. Over a day, with the last quarter hour first, so a device heard at night still shows in the morning.

## Decision

- **Each AP keeps every client it hears asking that is on none of its networks** (`aeolus.unserved`, now for any probe). For each it keeps:
  - the network of its own the client named;
  - up to four other names it asked for, as their bytes;
  - whether it asked for any network (a probe with an empty SSID).
  - The 0410 list (`unserved`) is the part of it that named one of the AP's networks, unchanged.
- **The state report carries `heard`:** at most 64.
  - Those asking by name come first, then the strongest heard, then the latest.
  - Each gives the MAC; the network (by ID, or empty); the other names, made printable; `any`; the band, channel and signal last heard; the best signal; the probe count; and when the asking began and was last heard (ms by the AP's clock).
- **The manager keeps them** in `heard_clients`: one row per asking of one client at one AP, by when it began. It is brought up to date by each report, and kept as long as the clients' attempts are.
- **`GET /v1/heard`** returns the devices the caller's APs (under a node, with `?under=`) heard over `?hours=` (24 unless set, at most 168). Left out:
  - **online devices:** any seen on an AP in the last 10 minutes;
  - **the APs' own test clients**;
  - **private addresses,** unless `?private=1`: phones looking around make them up. They are counted.
- **Each device it returns has:**
  - its maker and whether its address is private, and what kind of device it seems to be;
  - where it was ever on an Aeolus network: its name, the name it gave, where and when it was last on, and how its attempts went;
  - what it asked for (our networks with their SSIDs, other names, any network);
  - the APs that heard it, the best heard first (band, channel, signal, best, count, last);
  - `now`, when it was heard in the last quarter hour.
  - Those heard now come first, then those asking by name, then the latest. At most 500.
- **A Heard sub-tab under Clients,** on a folder's page and an AP's, lists them. Each row has:
  - when it was heard, or "now";
  - the device, linked to its page, where Live Trace watches it;
  - what it asks for: green for one of ours, orange for another name, grey for any network;
  - the AP that heard it best;
  - whether it was ever on.
  - Above the list: the span (an hour, a day, a week) and a tick for private addresses.

## Consequences

- **A device with the wrong SSID shows by its name for it,** beside ours.
- **A device stuck on its channel shows as asking for ours, heard now:** the stuck alert (0410) speaks for it after a quarter hour.
- **Only APs whose hostapd keeps rings report,** as for 0410.
- **A device that sends no probe request is not heard:** one that only listens for beacons and then authenticates leaves an attempt instead, which the client's page shows.
- **The agent keeps 256 clients at once and says 64.** Near a busy street, the strongest and those asking by name win the room.
- **Tried against the local harness:**
  - the tab on a folder and on an AP;
  - the order;
  - the chips;
  - the tick for private addresses.
- Not seen on the lab's manager yet.
