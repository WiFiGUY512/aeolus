# 0365. A setting another took the place of is not offered

- Status: Accepted (Griff, 2026-11-14: "do the rest of the Y's in order of benefit", of the consolidation inventory's list; this is Y2)
- Date: 2026-11-14
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md)
- Refines: 0128 and 0131 (which client tests: `wire`, then `over`), 0181 and 0188 (when they are asked: `window`, then `windows`), 0360 (a field marked in the schema is not offered)

## Context

- **The client tests' schedule has two settings that later ones took the place of,** each kept so that a value set before still works:
  - `assurance.tests.wire` (0128), on or off, came before `assurance.tests.over` (0131), which says air, wire or both.
  - `assurance.tests.window` (0181), one block of time a day, came before `assurance.tests.windows` (0188), blocks of time each on some days or every day. Where `windows` is set, `window` says nothing.
- **The schedule's form offered `window` beside `windows`:** two boxes for one thing, one of which is ignored when the other is filled.
- **The inventory listed more of the schedule to fold together.** Read closely, the rest is not double:
  - **Three ways to stop the tests** each do another job. `every` unset or 0 is no schedule here. `paused` stops one and keeps it, for "Pause" and "Again". `until` ends a run asked "for a while" by itself. A change that ends itself (0345) could stand in for `until`, but it would take two changes where one field does it, and its end is listed only to a viewer of the whole Org, so a folder's admin could not see when the run ends.
  - **Two `alert_after`s** are a default and what overrides it: a folder's for all its tests, a network's own for that network, which comes first (0182).
  - **Three `until`s in two forms** (`maintenance.until` a day and time, the tests' and the test network's in Unix seconds) each have values kept in change logs. One form for all would mean reading both for ever, which is more code, not less.

## Decision

- **The schema says which setting took another's place:** `x-aeolus-replaced-by`, naming it, on `assurance.tests.wire` and `assurance.tests.window`. Each one's description says to set the other instead.
- **A setting so marked is not offered.** A form built from the schema leaves it out, as it does one no AP applies yet (0360).
- **Where one still has a value, it is shown,** with the name of what took its place, so that a person sees it, sets the other, and takes it away.
- **Both are read as before.** `wire` on is both where `over` is not set; `window` is the one block where `windows` is not set. No value kept anywhere stops working, and no change log needs mending.
- **The rest of the schedule's settings stay,** for the reasons above.

## Consequences

- **The schedule's form has one box for when the tests are asked.**
- **A later setting that takes another's place is: add it, read the old one as it, and mark the old one.** A test holds that the one named is a field, of the same tree, not itself replaced, and that the old one's description names it.
- **This is less than the inventory proposed** (six settings to three). Two are no longer offered; four stay, each with a job of its own.
