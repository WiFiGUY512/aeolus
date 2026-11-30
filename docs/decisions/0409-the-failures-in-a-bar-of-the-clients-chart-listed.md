# 0409. The failures in a bar of the Clients chart, listed

- Status: Accepted (Griff asked for it, 2026-11-22)
- Date: 2026-11-22
- Proposed by: Griff: "When I click here I want to see the 2 that failed to get on, so I can click on them and see how they failed"
- Builds on: 0166 (the Clients overview), 0118 (a client's attempts to come online), 0330 (a client's failed joins alone), 0294 (the charts)

## Context

- **The Clients chart counts the attempts to come online that failed,** a bar a span of time under the lines of clients on each band (0166). The pointer over a bar says how many: "failed to get on: 2".
- **It did not say which.** To find the two, a person went to Clients, or to Assurance's joins, and looked for failures of about that time.
- **Each attempt is kept with its steps** (0118), and a client's own page opens one to them. A client's failed joins alone already open over the page from a count of them (0330).

## Decision

- **A click on a time with failures in the Clients chart lists them,** over the page: every client's failed attempts of that bar's span, on the APs the chart is of, the latest first.
- **A line an attempt:** when, whose (the name it goes by and its MAC), where it stopped, why, on which AP and where that is, the band, the network, the signal. Above them, how many stopped where.
- **A line opens to its steps,** as on the client's page: its way online a point at a time, and each step with its time.
- **The client's name goes to its page,** opened at that attempt.
- **The pointer is a hand over a time with failures,** and the chart's own elsewhere; a click where nothing failed opens nothing. The panel's hint says so.
- **`GET /v1/connections`** gives every client's attempts on the APs the caller may view, as a client's own list says them, of an `outcome`, `since` a time and `before` one, `under` a node, at most `limit`. The store's query of a client's attempts takes no client for it.
- **A chart may take clicks:** `chart()` is given `onClick`, told the points under a click, and `clickable`, which says whether a click there opens something. The Clients chart is the first to use them.

## Consequences

- **The list is of what is kept.** A bar from before the attempts kept (they are trimmed after a while) counts failures the list no longer has, and says so.
- **At most 200 of them** in one list; a span with more says it shows the latest.
- **Roams are not told apart** in this list: whether an attempt was a join or a roam is on the client's page.
- **Other charts can open what they count** the same way: the hook is the chart's, not this panel's.
- **Tried against the local harness in a headless browser:** the hand over a bar, nothing where none failed, the list, a line opened to its steps, the name to its page at the attempt. Not seen on the lab's manager yet.
