# 0363. Said once in the page

- Status: Accepted (Griff, 2026-11-14: "do the rest of the Y's in order of benefit", of the consolidation inventory's list; this is Y10)
- Date: 2026-11-14
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md)
- Refines: 0284 (the page made quiet), 0294 (the charts and their spans), 0337 (a client's Overview), 0338 (an AP's Activity)

## Context

- **Griff found the page said things twice** (0284), and most of that went then. The consolidation inventory listed what was left.
- **An AP's history was in three places:** "Lately" on its Overview, a "History" fold at the foot of its Overview, and its Activity tab (0338), which came later and holds all of it.
- **An AP's About repeated its header and itself:** the agent's release was in the line under the AP's name and again in About, and the fold under About began with the MAC and the board that stand just above it.
- **A client's Overview said where it is now twice:** in the line under its name and in the first cell of its strip.
- **The usage chart drew the clients over time,** which the Clients chart, drawn just above it on both pages that have it, draws by band.
- **The scan radio had two names:** "scan radio" in most of the page, "scanning radio" in three places.
- **Four choices of span were made by hand** (a client's stays, its lookups, steering's counts, the sticky list), each without the last few hours the other charts offer.
- **A chart's span was remembered two ways:** some kept one for the page, others one for each folder, AP or client, so a span picked for one AP was gone on the next.
- **A link's speed was worded by three copies of the same two functions.**

## Decision

- **An AP's history is its Activity tab.**
  - "Lately" stays on the Overview as the glance, and leads to Activity.
  - The fold of checks, applies and state reports as they are kept, with the config the AP sent, moves from the Overview to the foot of Activity, under All and under Config, named "Checks and reports, as kept".
- **An AP's About says each thing once.**
  - The agent is said in About only where it says more than the header's line does: that the AP has not said, that it should run another release, or that its folder pins one the manager no longer keeps.
  - The board's new name, where OpenWrt changed it (0174), is beside the board.
  - The fold under it holds the rest of what the AP said when it enrolled, without the MAC and the board.
- **A client's Overview says where it is now in its strip,** with its address, and the line under its name is left out there. On its other tabs, which have no strip, the line stays.
- **The usage chart is the traffic's.** The line of clients at most, and the count beside the totals, go: the Clients chart above it says them.
- **It is the scan radio,** everywhere.
- **One choice of span,** chart.js's `spanPicker`, for the four made by hand: each gains the last few hours.
- **One way a span is remembered,** by the kind of chart, while the page is open: a span picked for a chart is the one that kind of chart is drawn over wherever it is shown next.
- **A link's speed is worded by `rate` ("2.5 Gbit/s") and `speedShort` ("2.5G") in format.js,** and nothing else.

## Left as they are

- **Rogues on two pages** is 0362's: one table, drawn in both.
- **The joins that failed** are in a folder's strip for the day and in the Clients chart over the chart's own span. Those are two questions.
- **"Moved the most" and the traffic's "Top clients".** The first is the day's five at a glance; the second the list over a span picked, a click down, as the strip's cells lead to tabs.

## Consequences

- **An AP's Overview is shorter by a fold.** Someone who looked for a check's UCI or the raw state reports there finds them on Activity.
- **A span picked stays picked** when moving from one AP, folder or client to another, for that kind of chart.
- **The sticky list's choice of time reads "A day, 3 days, A week"** after the hours, as the other charts' do.
- **The code is about as long as it was:** what went in copies came back as comments on the one of each kept.
