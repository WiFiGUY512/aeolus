# 0398. What happened in maintenance is no alert after it

- Status: Accepted (Griff's standing word on Aeolus's own development)
- Date: 2026-11-21
- Proposed by: Claude, from a test window on an Arista C-360 whose own doing stood as a warning for half an hour after it
- Refines: 0099 (alerts), 0101 (where they are sent), 0218 (maintenance), 0344 (a test window)
- Refined by: 0400 (an alert from before the maintenance is not its doing), 0401 (four more kinds say when the last of it happened)

## Context

- **An AP in maintenance has its alerts listed, marked and not sent** (0218), and one still there when the maintenance ends is sent then. That is right for what is so: an AP still offline, a radio not back.
- **Some alerts stand on what happened over a stretch, and stand on with nothing more happening:** a client that came online 20 times in the last hour, a radio's firmware that crashed in the last six hours and came back, a network that failed its last two tests.
- **On 2026-11-21 a test window on a C-360 ran from 07:56 to 08:28 CST.** Each setting tried restarted its 6 GHz radio, and the one laptop on it joined again each time. In the window its `rejoins` warning was marked. From 08:28 until 09:01, when the hour's joins had run down, it stood as a warning as any, counted among what needs attention: the window's own doing, said as the AP's trouble once the window was over. Where warnings are sent, it would have been.
- **The same holds for a firmware crash a module tried in a window brings on:** six hours of a warning after it.
- **The manager did not know when an AP had been in maintenance.** Its folders say whether it is now, and a window that ends itself (0345) puts their fields back as they were.

## Decision

- **An alert that stands on what happened says when the last of it happened:** `last`. One that says what is so now says none.
- **Said so far by:** `rejoins` (the client's latest join), `client-test` (the latest test), `slow-radio` (the newest of its tests), `guessing` and `join-flood` (the latest failed try), and `fw-crash` where the radio came back (the crash). A crash the radio is not back from says what is so, and none.
- **The manager keeps when each AP was in maintenance,** as it sees it begin and end at its looks, a minute apart: whether it held still, a test window, and why. One that ends by its own time between two looks ended then. Kept as long as the alerts that ended are.
- **Where an alert's `last` was in maintenance of its AP that has ended, it is that maintenance's doing:** it says so (`maintenance`: that it happened in maintenance, or a test window, that ended then, and not since, and why that was; `maintenance_ended`: when), and is listed, counted and not sent as those of an AP in maintenance are.
- **More of it after the maintenance is an alert as any, at once:** its `last` is then outside it.
- **90 seconds either side of the maintenance count as in it:** the manager sees it begin and end up to a minute late, and an AP's clock is not the manager's.
- **An alert that began before the maintenance and had nothing more since** is the maintenance's only where its last was in it: one whose last was before is as it was.

## Consequences

- **A kind that does not say its `last` is as before:** sent when the maintenance ends, if it is still there. `struggling`, `joins-failing`, `client-on-rogue` and `pin-moved` stand on a stretch too and do not say it yet; each can, where what it is worked out from has the time.
- **The alert log has such an alert as it has any** (0109), with when it began and ended: the soak record (0396) counts a firmware crash in a test window as a crash.
- **A spell is known from the look that first sees it.** Maintenance set and taken away within a minute may never be seen. What was in maintenance before this is not known: an alert of it is as before.
- **A manager that was stopped while maintenance ended** ends its spell when it starts, later than it was: what happened between is taken for the maintenance's.
- **The pages say it:** the alert's row is among those in maintenance, and reads "It happened in a test window that ended …, and not since".

## Checked

- **The store:** a spell kept once, found by a time in it and 90 s either side, not past that; open while it lasts; no other AP's; and a time between two spells of one AP in neither. A store from before gets the table.
- **The alerts:** each of the kinds says its `last`; a crash not back from, and an AP offline, say none.
- **Over the API,** a crash the radio came back from: no maintenance known (an alert as any); in a spell not ended as the manager has it (as any); in a test window that ended (marked, with when, counted with those in maintenance and not among the warnings); again after the window (as any); before it (as any); in it and not back (critical, never marked); and in maintenance that held nothing still (said as maintenance).
- **The spells kept from the looks:** none while none is in maintenance; a test window begun at the look that sees it, with why; ended at its own end where that came between two looks; maintenance taken away ended at the look that sees it gone; and a keeper made anew goes on from what is open.
- **What is sent:** an alert that says it is of maintenance over is not sent however long it stands, nor its end said; when it says so no longer it is sent after the hold.
- **The page,** in the harness: a C-360 whose 6 GHz radio crashed in a test window that ended half an hour before is listed with those in maintenance, says when the window ended and why it was, and has no "In hand" to press.
