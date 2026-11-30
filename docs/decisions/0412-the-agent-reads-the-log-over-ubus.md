# 0412. The agent reads the log over ubus, with a timeout

- Status: Accepted (Claude, 2026-11-25, on Griff's standing word to develop on my own)
- Date: 2026-11-25
- Proposed by: Claude, after the Shed's agent stood still for 21 hours
- Builds on: 0310 (firmware crashes from the kernel's log), 0315 (reports-stopped)

## Context

- **The Shed's agent stood still from 17:37 CST on 11-24 to 15:02 on 11-25.** It sent no state report, applied no config and took no update. Its live line stayed up, so it still looked present.
- **It was waiting on a logread.** After each report the agent runs `logread | grep -E '<firmware crash patterns>'` to find firmware crashes (0310). logd started again while that logread read; this logd is newer than the logread. The logread never returned, and the agent read its pipe forever. A second logread on that AP, from someone's ssh status script, hung the same way.
- **The fault is OpenWrt's** (logd restarting, and logread not noticing), and it has gone to the porting session. But the agent must never wait forever on a helper.
- **BusyBox on the R7800 has no `timeout` applet,** so wrapping the command does not work everywhere.
- **logd answers the same question over ubus:** `log read` with `stream: false` returns the ring's entries in its reply. The agent's ubus connection gives up on a call after its timeout.

## Decision

- **The agent reads the system log over ubus,** not by running logread (`log_lines`).
  - It asks for the whole ring: logd returns no entries for `lines: 0`, so the agent asks for more lines than any ring holds.
  - It keeps the entries a filter wants. The filter is handed each entry's message and priority (facility times eight, plus the level).
  - The messages are those logread prints after the time and level: the program's own words with its name, and the kernel's with its own time.
- **Both one-shot reads go this way.**
  - **hostapd's last errors**, which say why it refused a config: the `daemon.err` entries (priority 27) that name hostapd, the last 20.
  - **The firmware crash scan:** the entries the crash patterns match, parsed as before.
- **Where logd does not answer, the agent finds nothing and goes on.**

## Consequences

- **A hung or restarting logd costs one ubus timeout, not the agent.**
- **Tried on six APs** (C360-AP, C260, Shed, Garage, Office, Gate) against `logread | grep`:
  - the same hostapd error lines, from 0 to 19 of them;
  - the same kernel lines, with their kernel times (74 on the Gate).
  - No AP holds a firmware crash in its log now, so the crash patterns themselves matched nothing either way.
- **The reports-stopped alert (0315) did fire for the Shed,** from 17:37 on, and lasted the 21 hours.
- **aeolus-journey's `logread -f` is a follow, and stays:** procd restarts it, and it is not waited on.
