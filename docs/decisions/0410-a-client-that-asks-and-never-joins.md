# 0410. A client that asks for its network and never joins

- Status: Accepted (Griff chose it, 2026-11-25)
- Date: 2026-11-25
- Proposed by: Claude, after the garage door opener was stranded for two days; Griff picked "Alert + channel keep"
- Builds on: 0118 (a client's attempts to come online), 0144 (Live Trace), 0146 (hostapd's rings), 0190 (rejoins), 0073 (radio resource management)

## Context

- **The garage door opener keeps to channel 1.** It is a Marvell-based device. It stores the channel it was set up on and asks for Home_Wi-Fi_IoT there, about once a second. It looks at the other channels only now and then, and never joined an AP it found that way. A power cycle does not change this: its Wi-Fi light went out, and six seconds later it was asking on channel 1 again.
- **RRM moved the AP it was on off that channel.** At 13:30 CST on 11-23 the Shed's 2.4 GHz went from channel 1 to 11. The opener did not follow the switch and was dropped for missing ACKs.
- **It was stranded for two days, and nothing said so.** It made no attempt to come online, so no AP kept a record of one, and no alert spoke for it. Griff found it on Live Trace: probe requests for Home_Wi-Fi_IoT, heard by every AP on channel 1 and answered well by none.
- **Every AP hears this already.** aeolus-journey reads every probe request hostapd is handed from its rings (0146), with the frequency and the signal. It only looked at the SSID for a client being traced.

## Decision

- **Each AP keeps the clients it hears asking for one of its own networks by name that are on none of its networks.** aeolus-journey reads each probe request from the rings, whatever is traced (`aeolus.unserved`).
  - It keeps a probe that names an SSID of one of the AP's Aeolus networks, with the band and channel it was heard on and how strongly.
  - A probe handed up again for each network of a radio within 50 ms counts once.
  - A client heard again after two minutes of silence begins a new asking.
  - A probe for any network, which every client sends as it looks around, names none and is not kept.
  - At each look (10 s), the clients on any network of the AP are let go, and so is one heard last ten minutes ago or more.
  - It writes the rest to `/var/run/aeolus/unserved.json`.
- **The state report says them as `unserved`:** at most 32, those asking longest first. Each gives the MAC, the network, the band, the channel, the signal, the best signal, the probe count, and when the asking began and was last heard (ms by the AP's clock).
- **The manager puts the APs' words together and raises a `stuck` alert** (warning, a client alert) for a client when all of these hold:
  - an AP heard it asking within the last 11 minutes, and its asking began 15 minutes ago or more;
  - an AP heard it at -75 dBm or better (one heard only weakly is far off, not stuck);
  - it has been on an Aeolus network before (a stranger asking for one of our names is not ours to speak of);
  - it has been on none since its asking began;
  - it has made no attempt to come online since then (one that tries and fails is the failing-joins alert's);
  - it is not one of the APs' own test clients.
- **The alert is on the AP it was last on,** or else the AP that heard it best. It says:
  - for how long it has asked;
  - the channel it asks on most;
  - each AP that heard it, with that AP's channel, the best signal and how many times;
  - where it was last on, how long ago, and that AP's channel on its band now, where that differs.
  - It ends: such a device joins only an AP that serves its network on its channel, near enough, and a channel kept on its rule keeps one there (0411).

## Consequences

- **The manager learns of a stranded client within about a quarter of an hour,** where before it never did.
- **Only APs whose hostapd keeps rings report it.** The rings need udebug (ucode-mod-udebug and udebugd). An AP without them says nothing, as `rings` already reports.
- **A phone asking for a saved network while on another one is left out,** since it is on. A phone asking with a random MAC is a stranger and is left out too.
- **The manager must take the new report field before any agent sends it** (it decodes reports strictly). A release brings both, the manager first.
- **The alert names the fix, and 0411 builds it.**
