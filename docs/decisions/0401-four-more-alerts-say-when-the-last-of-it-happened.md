# 0401. Four more alerts say when the last of it happened

- Status: Accepted (Griff, 2026-11-21: "fix the small things found today")
- Date: 2026-11-21
- Proposed by: Claude, from what 0398 left open
- Refines: 0398 (what happened in maintenance is no alert after it), 0127 (joins that fail), 0160 (a client on a rogue), 0233 (a client that struggles), 0340 (a pinned client that moved)

## Context

- **An alert that stands on what happened says when the last of it happened,** `last` (0398), and one whose last was in maintenance that has ended is that maintenance's doing.
- **Four kinds that stand on a stretch did not say it:** `joins-failing`, `client-on-rogue`, `struggling` and `pin-moved`. A named laptop that moved between a radio's bands at each setting tried in a test window would have been said to struggle for two hours after it, as any.

## Decision

- **`joins-failing` says when the latest of its clients last got no further.**
- **`client-on-rogue` says when the client was last heard sending to the rogue.**
- **`struggling` says when the last of what it struggles by happened:** its last move between the bands, or its last busy minute of those its resent frames or its slow rate are reckoned over; the latest of them where it struggles by more than one.
- **`pin-moved` says its last minute heard that weakly.**
- Each is then marked by 0398 and 0400 as the other kinds are.

## Consequences

- **A client that struggles by what was sent again** is busy while it struggles, so its `last` is its latest busy minute: it is the maintenance's only once it is busy no longer, or does so no more.

## Checked

- **The alerts:** each of the four says its `last` as it is given; over the API, each says one.
- **A client's signs:** each with when the last of it happened: the last move, and the last busy minute.
