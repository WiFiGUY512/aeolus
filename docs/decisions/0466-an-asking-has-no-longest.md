# 0466. An asking has no longest

- Status: Accepted (Griff, 2026-12-21: "Merge and release"). Released in v0.431.0 the same afternoon; a defect fix in the stabilization period (0446)
- Date: 2026-12-21
- Proposed by: Claude, from `report-trimmed:heard` on OfficeOpenWrt and Shed-AP, seen while v0.430.0 was checked
- Fixes: 0410 (a client that asks and never joins) and 0413 (the devices heard asking, not on), where the limits came in; touches 0290 (a report taken as much as it can be)

## What happened

At 2026-12-20 22:47 Central the manager began to say `report-trimmed:heard` of OfficeOpenWrt and Shed-AP, and has said it of every report of theirs since. Nothing was wrong with either AP.

- On Shed-AP two of the devices it hears asking had begun at 2026-12-13 22:46, when the AP last started, and had not stopped since: 97,881 and 70,947 probe requests in the week, one every six to nine seconds.
- The manager held an asking to a week, from when it began to when it was last heard (`unservedLongest`). One second past the week, both were refused, at every report.

## Why

- **The agent keeps one asking for as long as its client asks** (`aeolus.unserved`). A new one begins only after two minutes without a probe. A device that never stops has one asking, as long as the AP has been up, and that is what happened: it is the truth of it.
- **The manager took a week to be the longest that could be true:** "past which the AP's clock was wrong at one end of it". It is not so:
  - A neighbour's device set up with a name that is gone asks for it for as long as it has power.
  - A device of ours that is stranded (0410) asks until somebody sees to it.
  - A clock set right does not stretch an asking. Where the AP's clock goes forward two minutes or more, the next probe is more than two minutes after the last, and begins a new asking. Where it goes back, the asking gets no longer.
  - So the week refused nothing the agent could write wrongly, and only what it wrote rightly.
- **So seven days after any AP starts, every device near it that never stops is refused,** and the AP gets a warning. The other APs would have followed as each passed its week.
- **It was worse for a device of ours.** The same limit is on `unserved`, which the stuck alert reads. A device stranded for a week lost its alert at the week, and the AP that heard it got `report-trimmed:unserved` in its place. Nobody had left one stranded that long.
- **The count had the same fault, further off.** An asking was held to ten million probes. A device that asks once a second, as the garage door opener did, comes to that in 116 days of an AP's uptime.

## Decision

**The manager takes an asking however long it has gone on.** Only the manager changes; the agent is right as it is.

- `unserved` and `heard` are held to what they were, less the week: a MAC, a network, a band and channel, signals a radio says, at least one probe, a time it began, and last heard no earlier than that.
- The count is held to 2^53, which no asking comes to and every reader of the number holds whole, where it was ten million.
- Nothing else is changed: the stuck alert says "for 9 days" of one stranded that long, as it says hours and days already, and the Heard page's row for an asking (one per client, AP and beginning) is brought up to date for as long as it goes on.

Why not the agent, beginning a new asking at a week:

- **It would say what is not so.** A device stranded nine days would be said to have asked for two.
- **The stuck alert would end at each week** for a quarter of an hour, until the new asking is old enough to count, and then come back as new.
- **It would not reach what is out there.** Every AP on an agent before it would still be refused. The manager's part reaches every agent at once, the stock APs' too.
- **It needs an AP to prove, and the manager's part does not.**

## What it does not do

- It does not look for a wrong clock another way. An AP whose clock is ahead says times that are ahead, as before; the stuck alert and the Heard page already read each time against the manager's own clock.
- It does not change the agent, what a report holds, or the database.
- It does not bring back what was left out. Of the askings refused since 12-20 22:47 the manager has what the last report it took said; the first report after the fix brings each up to date.

## Checked

- `internal/api` `TestAskingLongerThanAWeek`: an AP's report with a device of ours stranded nine days and a neighbour's that has asked for 130 days, 22 million times. Nothing is left out, no alert says the report was trimmed, the stuck alert says "for 9 days", and both are on the Heard page with their counts. Without the fix it fails on each of those.
- `internal/api` `TestAskingCheck`: a week and a minute and a year are taken; last heard before it began, begun at no time and no probe are refused, as before.
- `agent/test/unserved.uc`, run with CI's ucode: a device that asks every six seconds for eight days has one asking, eight days long, of 115,201 probes; with the clock set forward a day, the next probe begins a new one. This is a test of the agent as it is: no file an AP runs is changed.
- **On the lab's manager,** which went to v0.431.0 on 2026-12-21 at 14:23 Central (down for 22 s):
  - The four askings it had refused are taken again: two on OfficeOpenWrt and two on Shed-AP, each begun 12-13 at 22:46 or 22:47 and 7.65 days long, with 22,540 to 99,236 probes. Each was last heard within the minute of its AP's latest report, where it had stood still since 12-20 22:47.
  - `report-trimmed:heard` ended on both APs as the manager started and has not come back in the 16 minutes watched. After v0.430.0's start that morning it was back within 3 minutes.
  - All 10 APs reported; no error and no restart in the manager's log.
  - Read from the manager's store and its alerts, not from the Heard page in a browser.
- **Nothing was tried on an AP:** nothing an AP runs is changed.
