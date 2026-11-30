# 0400. An alert from before the maintenance is not its doing

- Status: Accepted (Griff's standing word on Aeolus's own development)
- Date: 2026-11-21
- Proposed by: Claude, from the first alert 0398 marked on the lab's manager
- Refines: 0398 (what happened in maintenance is no alert after it), 0109 (the alert log)

## Context

- **0398 marks an alert whose last event was in maintenance that has ended** as that maintenance's doing: listed with those in maintenance, and not sent.
- **It held that an alert from before the maintenance was the maintenance's too, where its last event was in it.** The first one it marked on the lab's manager, the day it was released, was such a one: a network that has failed its wired client test on one AP since 2026-11-10. Its latest test fell a minute after a twenty-minute test window on that AP, inside the 90 seconds either side that count as in it. The page then said the failure "happened in a test window that ended 17:34 UTC, and not since", of a failure eleven days old, until its next test an hour and a half later.
- **The alert log (0109) has when each alert began.**

## Decision

- **An alert the alert log has from before the maintenance began is not the maintenance's doing,** whatever more of it happened in it: it was there without it. 90 seconds before the maintenance, as the manager saw it begin, count as in it, as they do for what happened.
- **One the log has begun in the maintenance, or after it of what happened in it, is marked as 0398 has it.** So is one the log does not have yet.

## Consequences

- **An alert from before that the maintenance kept alive** (a client that rejoined now and then before a window, and at each restart of a radio in it) is an alert as any after it, and is sent then if it is still there, as before 0398.
- **An alert that ended and began again in the maintenance** is the maintenance's where the log has it as a new one, and not where the log took it up again as the one from before.

## Checked

- **Over the API,** a crash the radio came back from, in maintenance that has ended: marked. With the alert log having that alert from before the maintenance: an alert as any, since when the log says, and not counted with those in maintenance. With the log having it begun in the maintenance: marked again.
