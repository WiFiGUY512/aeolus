# 0484. A refresh leaves a page as it is being used

- Status: Proposed
- Date: 2026-12-30
- Proposed by: a tester, whose opened alerts shut themselves while they copied from them. Written up by Claude
- Refines: 0443, 0444

## Context

- **A page that shows live state is drawn again every 30 seconds, and every 5 just after a change.** New elements replace the old, so a fold is as its view draws it: shut.
- **Some views kept their own folds open; most did not,** the alerts among them.
- **A refresh also took away marked text, an open menu and a filter's open list.**

## Decision

- **A fold a person opened or shut stays so when the same page is drawn again,** on every page, with nothing for a view to do. It is known again by its line, less its numbers; a view whose lines may be alike gives it a key (`data-fold`), as the alerts do.
- **The page is not drawn again while someone uses what would be lost:** text marked on it, for two minutes after it was last marked; a menu, while it is open; a filter's list, for 30 seconds after it was opened.
- **A redraw the person asks for** is not held by what they had marked before.

## Consequences

- A page left with a menu open does not refresh until it is shut.

## Checked

- In the demo, on Alerts, with the page's timer sped up: opened folds stayed open over two refreshes, one shut again stayed shut, and marked text and an open menu each held the refresh until let go. A filter's open list was not tried: the browser does not say that one is open.
