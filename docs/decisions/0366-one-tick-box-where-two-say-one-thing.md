# 0366. One tick box where two say one thing

- Status: Accepted (Griff, 2026-11-14: "do the rest of the Y's in order of benefit", of the consolidation inventory's list; this is Y9)
- Date: 2026-11-14
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md)
- Refines: 0087 (6 GHz: preferred scanning channels, one channel a block), 0117 (channels that do not overlap), 0243 (a block's primary channel)

## Context

- **A 6 GHz band has two tick boxes for which channels a radio may pick by itself:** "Preferred scanning channels only" (`radio.6g.psc`) and "One channel a block" (`radio.6g.non_overlapping`).
- **At 80 and 160 MHz they keep a radio to the same list.** Every block's primary channel there is a preferred scanning channel (0243), and no two blocks share air. So either box, both, or neither, of the same set of channels, gives the same channels.
- **At 20 and 40 MHz they differ:** not every channel, nor every 40 MHz block's primary, is a preferred scanning channel.
- **The page showed both at every width,** so at the widths 6 GHz is mostly run at, a person was asked two questions with one answer.

## Decision

- **At 80 and 160 MHz the 6 GHz card shows one tick box,** "Preferred scanning channels only", whose hover text says it is one channel a block too.
  - It reads as on where either setting is on.
  - Turned on, it sets `psc`. Turned off, it turns both off.
- **At 20 and 40 MHz both are shown,** as before. A width chosen in the card shows or hides the second at once.
- **Nothing else changes.** Both settings stay in the schema, are read by the manager and the AP as before, and the template still sets both: at the widths where one box is shown, the AP's channel list is the same either way.

## Consequences

- **One question where there was one answer.**
- **No AP's config changes,** and no agent file.
- **A test holds the claim the page rests on:** at 80 and 160 MHz the four ways of setting the two give one list, of all the channels and of a part of them; and at 40 MHz they do not. If the channel rule changes so that they part at a wide width, the test fails, and the page is to show both there again.
