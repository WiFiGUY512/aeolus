# 0490. A radar survey, by the scan radio

- Status: Accepted (Griff, 2027-01-01: "Build it. Off by default, for APs with a scan radio", and "make sure it doesnt compromise normal network scanning")
- Date: 2027-01-01
- Proposed by: a tester, who wants to know "if or when it happens normally" on DFS channels their radios are not using. Written up by Claude
- Refines: 0116 (RRM through the scan radio), 0120 (DFS after a look), 0329 (the scan radio's radar check)

## Context

- **A serving radio listens for radar on its own channel alone,** all the time. What happens on the other DFS channels, no one knows until a radio is moved there.
- **airscan can have the scan radio check a block for radar** (`precheck`, 0329): a minute a block, ended with a beacon that holds the block.
- **The scan radio has other work:** it looks for networks every 5 minutes, sweeps the spectrum every 15, and listens to clients between.

## Decision

- **`system.radar_survey`, off unless set on,** for a folder or an AP: under Settings, More settings, Scan radio: "Radar survey". An AP with no scan radio does nothing with it, and says so.
- **`aeolus-radar` has the scan radio listen on one block for 50 seconds, ten minutes apart or more:** each block in turn, the one listened to longest ago first. Blocks are 80 MHz wide, or the 40 or 20 MHz of one the country or the radio allows.
- **No scan is put off for it.** A look starts only where it ends, with 10 seconds to spare, before airscan's next look for networks and its next sweep. An airscan set to scan too often for that has no survey, and the page says so.
- **It gives way.** A client test, and a move to a DFS channel, end a look under way. In a test window (0344) it holds still.
- **It sends nothing.** It ends each check before the 60 seconds are up, so airscan never comes to hold the block with a beacon.
- **A block a serving radio is on, or overlaps, is left alone:** that radio listens there itself, and a hit would move it. So is a block closed for radar.
- **The manager keeps each look once,** as long as it keeps reports (30 days unless set). Radios, Scan radio shows each block's time listened, radar found and when last, over 14 days; `GET /v1/radar` gives it. Each hit is in the AP's Activity.

## Consequences

- **It is a sample.** With four blocks each is listened to for about 2% of the time at most. Radar that repeats is likely to be heard over weeks; a single burst is likely to be missed. No radar found does not mean there is none.
- **A hit closes the block to that AP's radios for 30 minutes,** as the rules ask, so RRM can't move there meanwhile. A false detection does too.
- **A hit is the whole block's.** Linux closes all of it, so which of its channels radar was on is not known.
- **For those 50 seconds the scan radio does not listen to clients or for rogues' clients:** at most 8% of the time.
- **The manager's database gains a table.** An older manager can't open it afterwards: going back takes a backup from before.

## Checked

- **`agent/test/radar.uc`:** the blocks, those left alone, the room before scans and sweeps, each in turn; `TestRadarSurveyOnlyWhereAsked`, `TestRadarSurvey` and the render case `radar-survey`.
- **The daemon on Linux, with airscan stood in for:** no look with a scan due, a look ended in time, radar found, a test window, and turned off.
- **Not checked:** a real scan radio, or real radar.
