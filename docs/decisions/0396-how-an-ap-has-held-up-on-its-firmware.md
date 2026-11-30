# 0396. How an AP has held up on its firmware

- Status: Accepted (Griff's standing word on Aeolus's own development; told to him as the next thing built, 2026-11-21)
- Date: 2026-11-21
- Proposed by: Claude, from a firmware build being tried on some APs before it is given to all
- Refines: 0119 (what happened to an AP), 0207 (what each minute came to), 0310 (a radio's firmware crashed), 0361 and 0367 (the firmware the manager keeps, and its rollout)

## Context

- **A build is tried before it is trusted.** On 2026-11-20 a build of the Arista port was frozen on six APs for nine days, to be given to all if they hold up. What decides that is, of each AP since it came up on the build: did it restart, did a radio's firmware crash, was a radio off the air.
- **The manager holds all three, and no page or call said them together.** Restarts are on each AP's timeline (0119), the crashes in the alerts that ended (0310), and every minute of every radio is a row (0207). The first count of the six was made by hand, with queries on the manager's own host.
- **The timeline did not say when a port's build changed.** Its builds are all of one OpenWrt revision, told apart by the tag the image names (0260); a change of firmware was written where the release changed, so a flash from one such build to the next left no line.
- **Before 0395 an update of the agent could cost a minute of the record.** In the nine days before it, 31 of 332 updates did. Those minutes are in what is kept for a month yet, and are no fault of a radio.

## Decision

- **The manager says how each AP has held up on the firmware it runs:** `GET /v1/firmware/soak`, the MCP tool `get_soak`, and a table under the firmware images on the Org's Settings tab.
- **Counted from when the AP came up on its build:** the latest restart before which it reported another build, or another release where its image names no build. Found from its restarts and the report it sent last before each, so it is known of builds flashed before this was written.
- **Where that is older than what is kept, or what it ran before is not said, it is counted as far back as its record goes,** and said so (`since_is: record`): 30 days, or its first report.
- **A caller may give the time to count from instead** (`?since=`), for every AP it asks of.
- **Of each AP:** its restarts since, each with its time; the spells of a radio's firmware crashing since, as their alerts were logged; and of each radio, the minutes it has a record of and the minutes it has none of, with each gap.
- **A gap of at most two minutes that an update of its agent follows within three is counted apart** (`at_updates`): the record's, not the radio's.
- **A radio whose minutes stopped is missing them now where the AP's report gives it networks to have on the air,** and was taken out of service where it gives it none: its record ends there, which is no gap.
- **Of an AP that has not reported for 15 minutes, neither is said,** nor how long it has been steady: it is not heard from, and its alert says so.
- **How long nothing of that happened is said in one time** (`steady_since`): the latest of the count's beginning, a restart, a crash and a gap's end. None while a gap goes on.
- **A change of build is a change of firmware on the timeline:** where the release is the same and both reports name a build, and they differ.
- **What is worked out of an AP is given again for two minutes.** Every minute of its radios since is read for it: half a second for a month of three radios.

## Consequences

- **A minute without a record is not always a radio off the air.** It is one its radio gave no survey of. An AP that cannot reach the manager keeps an hour of minutes and sends them when it can; past that they are lost though its radios served. On a wired AP the two are the same; on one behind a weak link they are not, and its page says which it is by its other alerts.
- **A radio turned off on purpose and on again shows as minutes missing between.** The change log says who did it.
- **Crashes of one radio within six hours of each other are one spell,** as their alert is one.
- **It reaches back 30 days.** A build older than that is counted from there.
- **Nothing changes on the APs,** and nothing is kept that was not kept before.
- **It can be made faster without changing what it answers:** the minutes of days gone by do not change, and can be counted once.

## Checked

- **The store's reads:** the report an AP sent last before a time, among other APs' and at the time itself; its alerts of one kind since a time, the newest first; and a radio's gaps, one minute and several, from a time within its record, and of an AP with none.
- **A radio's minutes as said:** a gap at an update counted apart, three minutes at an update counted missing, a radio that should be on the air and sends none (missing now), one that should not and one not in the report (ended), a last minute three minutes old (none missing), and an AP not heard from (nothing said).
- **The whole of it over the API:** an AP flashed two days ago and restarted ten hours ago, with a crash before the build and one on it, a minute lost at an update and three about the restart, and a radio that ran an hour: since the flash, one restart, one crash, three minutes missed and one at an update, the third radio ended, steady since the gap's end. Then from a time asked, from one older than the record, below a node, with a time that is none or to come (refused), and by no one (refused).
- **An AP that only ever reported once** is counted from that report.
- **A build change on the timeline:** another build (a line), the same, a build named only now, and one no longer named (none).
- **Against the lab's own record, read-only:** the gap query gave the Living Room AP's twelve lone minutes of 2026-11-14 and 15, four a radio, as the count by hand had; and the report before its restart of 2026-11-11 was found at once.
- **The page,** in the harness: an AP flashed three days ago with two restarts, a crash, and minutes missing on each band, beside two with nothing to say.
