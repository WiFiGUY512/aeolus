# 0430. A test window keeps the radios from scanning

- Status: Accepted (Griff's standing word on Aeolus's own development; from questions the porting session asked about a bench test, 2026-12-02)
- Date: 2026-12-02
- Proposed by: Claude, from what the porting session found reading the agent against a bench AP
- Builds on: 0344 (a test window), 0081 and 0173 (a scan radio keeps the serving radios from scanning), 0164 and 0270 (the retries an ath11k radio counts)

## Context

- **A test window held the AP still for channels and power only.** In a window (0344) RRM moves no channel and steps no power. But its visits went on.
  - On an AP without a scan radio, each serving radio still started a scan every 15 seconds.
  - On a busy channel the scan was of its own channel, and of another every fifth visit.
  - Lab APs without a scan radio: the C-200, the Office's OpenWrt One and the Shed R7800.
- **A scan takes the radio from its clients.** A window is for measuring what clients get: a speed run, a capture, a client test. On 2026-12-02 a speed test on the bench C-200 saw its downloads collapse into stalls every two seconds. The porting session, reading the agent's code, asked whether the window should have stopped the scans. The 15-second rhythm does not match the stalls on its own, so this is not shown to be their cause. It is still a thing a test does not account for.
- **The prober left ath11k's extended stats on.** It turns them on where the driver fills no retries in nl80211 (0164). Since 0270 it no longer turns them on where the driver does (port B62). But it turned them on wherever no client had yet shown a retry, as on an idle radio at boot, and never turned them off. They stayed on until the driver started again. They cost the driver work on each frame it sends, which a download feels and an upload does not.

## Decision

- **In a test window, the serving radios don't scan.** Each reads its own channel's counts every 15 seconds, as where a scan radio is in service. A visit already begun as the window began is let go unread. When the window ends, visits start again. The scan radio's own work (airscan, the sweep) is not touched.
  - One rule says when the serving radios scan: `rrm.scans(listening, held)`, false with a scan radio in service or in a window.
- **The prober turns off the extended stats it turned on, once the driver counts retries itself.** Which radios it turned on is kept in `/var/run/aeolus/ext_tx_stats.<phy>`, so a prober started after an agent update knows them too. Stats someone else turned on, as a test harness reading the per-client width counts, are left as they are.

## Consequences

- **Through a window, an AP without a scan radio hears no other networks and no neighbours' adverts on the air.**
  - Its channel ratings age, as they do on a DFS channel. Nothing uses them in the window, as it moves no channel.
  - Its hellos go on over the wire, so its neighbours keep it as one.
- **Extended stats already on stay on until the driver starts again.**
  - That is so on today's APs from before this change, and on any radio whose stats someone else turned on.
  - A test that reads the per-client width counts (`tx_stats`) must turn them on itself.
- **Nothing changes on an AP with a scan radio.** Its serving radios didn't scan before.

## Status of this

- **In the module's tests:** when the serving radios scan.
- **Not yet seen on an AP:** the C-200 in a window with no scans, and the stats going off once a client shows a retry.
