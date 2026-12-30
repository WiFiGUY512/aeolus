# 0480. An AP may be left out of its template

- Status: Accepted (Griff, 2026-12-30)
- Date: 2026-12-30
- Proposed by: Griff: "create a list structure in the template stating which APs take the template, there might be a case where we have a lot of APs that take a template like fx4200 with the cell modem off, but we want one cell modem on, so we make sure that that fx4200 does not take the template". Written up by Claude
- Refines: 0085 (every adopted AP of a board takes the template picked for it)

## Context

- **An AP takes its board's template by being of that board.** One that should differ in a setting sets it itself, and that wins (0085). But it still takes every other setting, and whatever is added to the template later.
- **The template's page listed the APs that take it,** with nothing to do about any of them.

## Decision

- **A template's page lists its APs with a switch on each.** Off, the AP is left out: it takes none of the template's settings, now or later, only its site's and its own. Several are switched in one change.
- **It is kept on the AP, as its own `templates.<board>` = `false`.** So it goes with the AP when it moves, is in the change log, and a new AP still takes its template. Unset, the AP takes it again.
- **Only an AP can be left out.** A site picks another template instead, as before.
- **An AP left out stays on the template's list,** and its own page says it is left out.
- **The review names the other way:** to change one setting on one AP, set it on the AP.

## Consequences

- **An AP left out loses what the template gave it,** so its settings may change when it's switched off. The review shows this before it's applied.
