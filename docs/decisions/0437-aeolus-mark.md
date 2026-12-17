# 0437. Aeolus's mark

- Status: Accepted
- Date: 2026-12-12
- Proposed by: Griff, who chose it from the drafts on 2026-12-12, after a bag of winds, a ship under full sail, a wind face, curled gusts, signal sails, a vortex and a wing
- Refines: 0042

## Context

The header said AEOLUS in letters and nothing more, and the browser tab had no icon (`data:,`). A front page and a demo are coming, and both need a mark. Griff wanted one taken from Aeolus himself, the keeper of the winds, and recognisable without the name beside it.

## Decision

- **The mark is an A made of signal:**
  - a solid left leg, narrowing to the apex;
  - a crossbar;
  - two arcs drawn about the leg's foot. The outer one is the right leg and meets the leg at the apex; the crossbar runs from the leg to the inner one.
  - Every piece ends on one baseline.
- **It is four shapes in a 48 × 48 box,** with no gradient, shadow or tile around it. So it holds up at 16 pixels, in one colour, and pressed into plastic.
- **Its colours:**
  - **On a dark ground** (the header, a dark tab strip): leg and bar `#F0F5F6`, arcs `#60C4D9`.
  - **On a light ground** (a light tab strip): leg and bar `#16191D`, arcs `#1D6A85`, the page's own ink and accent.
  - **In one colour:** all four shapes one ink.
- **Where it is:**
  - **`ui/mark.svg` is the tab's icon** on every page, the terminal's too. It turns light or dark with the device, as the tab strip does.
  - **`ui/mark-head.svg` sits before AEOLUS in the header,** in the dark-ground colours, since the header is dark on either page.

## Consequences

- The front page, the demo and anything printed take the mark from these files.
- A change to the mark is a change to both files.
