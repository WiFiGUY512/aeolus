# 0449. R4 is the default look

- Status: Accepted
- Date: 2026-12-14
- Proposed by: Griff, after seeing the R4 preview released in v0.421.0: "make R4 the default look".
- Amends: 0448
- Refines: 0296

## Context

0448 put the R4 look (its colours on every page, and its Overview) beside the current one, behind the account menu's Look › R4 preview, kept per browser, with the current look the default. It was released in v0.421.0 the same day. Griff looked at it and asked for R4 to be what everyone sees.

## Decision

R4 is the look of Aeolus. A browser shows it unless that browser picked the other.

- The account menu's Look keeps two choices: **R4** and **Classic**. Classic is the look before R4, as it was; it stays while R4 settles in, for a page where R4 falls short.
- Only Classic is kept (`aeolus.look` = `classic` in the browser's storage). Picking R4 removes the choice, so a browser that never picked, or picked R4, follows the default. A browser that picked the R4 preview under 0448 (`r4`) shows R4.
- Where the browser keeps nothing (storage blocked), the page shows R4, and a pick lasts for as long as the page is open.
- The Overview no longer says "R4 preview" with a link back. The way back is in the account menu, beside Theme.
- theme.js still sets the look before the page is drawn, so a classic page never shows R4's colours first, nor an R4 page the classic ones.

Nothing on the manager or the APs changes. The API, the Org Overview's reads and the cost of a page are as 0448 measured them, for either look.

## Consequences

- Everyone who opens the manager after the update sees R4, in their chosen theme, light or dark.
- 0448's phase 1 changed the Overview alone. The other pages take R4's colours but keep their layout, until a later phase lays them out anew.
- The independent review packed for 0448 still applies: it reviewed the same R4 code, and what it finds is fixed on `main`.
- Classic can be removed once R4 has covered the pages, in a decision of its own.
- It is an exception to the stabilization period (0446), recorded in `docs/stabilization.md`.
