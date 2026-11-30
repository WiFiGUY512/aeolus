# 0356. One judgement and one move for "heard better elsewhere"

- Status: Accepted (Griff, 2026-11-13: "Yes, merge #415", of the four changes below. Asked first, by the feature session, whether sticky's "heard better elsewhere" and the "nearest AP" rule should be merged: "merge steering")
- Date: 2026-11-13
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md), with the feature session's advice as steering's owner
- Refines: 0289 (sticky), 0321 (the nearest AP), 0324 (sticky on the scan radios)

## Context

- **Two rules made the same move.** Each sends a client to another AP of its network that hears it more strongly, on the band it is on: told to go (802.11v), put off five seconds later if it stays, and kept off every band here for a while.
  - **Sticky's "heard better"** (0289) is a network's, for all its clients.
  - **A rule of the nearest** (0321) is one client's, set by a person.
- **They were built a month apart, each with its own code** for the judgement, its own count of looks, and its own place in the daemon's look where the move is made.
- **They differed in six ways**, some meant and some by accident of being written twice:

  | | Sticky's heard-better | A rule of the nearest |
  |---|---|---|
  | Margin | the network's `sticky_margin`, 5 dB unset | 5 dB, fixed |
  | Floor | only while heard here under `sticky_floor` | none |
  | Scan radios' readings | where the network weighs them (0324) | always |
  | What the client says it hears (802.11k) | counts | did not count |
  | Kept off here for | the network's `sticky_hold_down`, 10 s unset | the rule's hold, 30 s unset |
  | Heard well again before it is put off | left where it is | put off all the same |

- **A client with a rule of the nearest, on a network with sticky, was judged by both.** Its rule went first. Where its rule had nothing to say, sticky could still move it, for the network's shorter hold.
- **Stage 1 (PR #414) made the judgement one function** with no change to what moves. This record is stage 2: one judgement a client, and one move.

## Decision

- **A client is judged by one rule:** its rule of the nearest, where it has one that has not stopped here (0321, "back twice, it is left there"); else its network's sticky, where the network has it. Never both.
- **One function judges, `better()`,** told what the rule weighs: the margin, the floor (none for a rule of the nearest), and whether scan radios' readings count (always for the rule; for sticky where the network weighs them).
- **One count of looks and one move.** The record still says why: `nearest` or `better`.
- **What stays as it is:**
  - two looks running, five minutes between askings, and the ten seconds a client with a rule is on before it is asked;
  - the rule's hold for a move by the rule, the network's for a move by sticky;
  - a client moved by its rule is put off however well it is then heard; one moved by sticky is left where it is heard well again;
  - the rule's two extras: where no other AP hears it, it chooses again (0321), and back twice, it is left there;
  - a client left alone (0353) is asked nothing;
  - both rules name only places on the band the client is on, so a client that has only 2.4 GHz is never sent where it cannot go.

## What changes

Only for a client with a rule of the nearest. A client without one is steered exactly as before.

1. **The rule takes its network's margin.** Where a network sets `sticky_margin`, a client with the rule is moved at that margin, not at a fixed 5 dB. Unset, the margin is 5 dB, as before.
2. **The rule heeds what the client says it hears (802.11k),** as sticky does: a place the client says it hears more strongly, by the margin, than it says it hears this AP. A client is asked what it hears only while it is weak here and no AP has a reading of it, so this adds little.
3. **Sticky no longer also judges it.** On a network with sticky, such a client could be moved by sticky in its first ten seconds on, or with sticky's shorter hold. Now its rule alone moves it: once settled, for the rule's hold. Where its rule has stopped here, sticky judges it as any other client, as before.
4. **A rule that starts again takes two looks.** After a stopped rule is changed, the client is moved at the second look, ten seconds on, not the first: the rule counts its own looks from when it starts.

## Consequences

- **One place to change how "heard better" is judged,** for both rules. A third rule that sends a client where it is heard better would be one more set of options to `better()`, not a third copy.
- **`steering.sticky_margin` now means the margin for both rules** on its network. Its description says so.
- **The fixed `NEAREST_MARGIN` is gone.**
- **The settings a person sees are the same:** a network's sticky settings, and a client's "Nearest AP" with its hold.
- **Checked by `agent/test/steer.uc`:**
  - every case from before prints unchanged, but the one line of change 4;
  - new cases: the network's margin holds for the rule (7 dB stays, 8 dB goes, on a network whose margin is 8); what the client says counts for the rule (10 dB goes, 4 dB stays); and on a network with sticky, a client with the rule is moved by its rule, for its hold, though heard well again, beside one with no rule that sticky moves and leaves where it is heard well again.
- **To watch after its release:** for a day, that `nearest` and `better` outcomes in the steering records are what they were, and that no client with a rule is moved more often than its five minutes allow.
