# 0414. A soak says what was done on purpose, and what serves nothing

- Status: Accepted (Claude, 2026-11-27, for the porting session's 11-29 soak review, on Griff's standing word to develop on my own)
- Date: 2026-11-27
- Proposed by: Claude, answering porting's poll before the 11-30 announcement of the OpenWrt port
- Builds on: 0396 (how an AP has held up on its firmware), 0398 (spells of maintenance), 0216 (networks on the air), 0344 (test windows)

## Context

- **The porting session fills the soak marks of its 11-30 launch kit from get_soak.** On 11-27 two things there said what was not so.
- **False "ongoing" gaps on radios that carry no network:** the Gate's 5 GHz, off on purpose since 11-24, and the C-460's 6 GHz radio3, which serves no network.
  - The agent says how many networks a radio should have on the air only of a radio that has some (0216).
  - A radio with none says nothing, and the soak then took it to serve wherever netifd called it up. Both are up.
- **Test windows counted against the build:** B221's round 2 swapped driver modules on C360-AP and the W-318 inside test windows, on Griff's word.
  - Every swap restarts the radios, and their missing minutes counted as the build's.
  - C360-AP's steady_since moved to 11-27 10:45 CST, though nothing went wrong on its own.

## Decision

- **Where any radio of a report says how many networks it should have on the air, a radio that does not say has none.** Once its minutes stop, it is taken out of service, which is no gap.
  - An agent that says it of no radio is read as before: a radio that is up serves.
- **What happened in the AP's maintenance is said apart** (the spells of 0398: a test window, or a flash by hand). A spell counts from 2 minutes before it began to 5 minutes after it ended.
  - **A gap all within a spell** is `maintenance`. It is counted in the radio's `at_maintenance`, as a gap at an update is in `at_updates`, not in `missed`, and it moves no `steady_since`.
  - **A radio off the air in maintenance now** is such a gap, still `ongoing`. It does not hide `steady_since`, as an ongoing gap outside maintenance does.
  - **A restart in a spell** is `maintenance` too, and no part of `steady_since`.
- **The firmware page's soak table** counts such restarts apart (`+N in maintenance`) and leaves maintenance gaps out of a radio's missing minutes, with the count of them in the cell's title.

## Consequences

- **The Gate's 5 GHz and the C-460's 6 GHz read as out of service,** not as missing for days.
- **C360-AP's and the W-318's B221 windows no longer count against 224.**
- **A gap that runs past a window's end, by more than its 5 minutes of slack, counts in full,** as a radio that did not come back is the build's to answer for.
- **Spells are kept from 0398 on;** a test window before that counts as before.

## Amended the same day: a gap with nothing to serve

- **The C-460's 6 GHz had 312 missed minutes on 11-22.** The C-460 session read them as no fault: radio3 has no network in normal service, and that evening it carried three short test networks of mine. Both gaps fell between them, outside any window, with nothing in the kernel's log.
- **So a gap in which the AP's last report from within it gave the radio no network to have on the air is `idle`.** It is counted in `at_idle`, not in `missed`, and moves no `steady_since`, as one in maintenance does not.
  - Where no report came within the gap, the radio's state then is not known, and the gap counts as before.
- **The firmware page leaves idle gaps out of a radio's missing minutes,** with their count in the cell's title.
