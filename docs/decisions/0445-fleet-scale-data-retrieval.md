# 0445. Reading a fleet: scoped summaries

- Implemented for Org › Clients › Wi-Fi (0450), Org › Overview (0451), Org › APs and Org › Networks (0452). A shared time picker and further summaries remain proposed.
- Date: 2026-12-13
- Proposed by: the R2 review's measurements, and Griff's word, 2026-12-13: "Aeolus is intended to support office buildings, MDUs, warehouses, campuses and distributed enterprises, including deployments with thousands of APs", with a separate proposal for fleet-scale reading, not built yet, and the shared time window kept as a future interface requirement.
- Builds on: 0185, 0294, 0392, 0443, 0444

## Context

Today a page reads each AP's config to say who is on it, what it offers, and how it is: `/v1/aps/{id}/config`, once per AP in the scope. The scope is a site, or the whole Org. That is fine for a site of 16 APs. It is not fine for an Org.

R2 measured it on the harness with 803 APs (50 sites of 16, and 3), each with 6 clients:

| Page | Ready | Requests | Config reads | Bytes |
|---|---|---|---|---|
| Org › Clients | 16.1 s | 814 | 803 | 6.0 MB |
| Org › Overview | 8.4 s | 820 | 803 | 6.5 MB |
| Org › APs | 6.3 s | 815 | 803 | 5.9 MB |
| Org › Networks | 5.5 s | 814 | 803 | 5.9 MB |
| Site 50 › Clients (16 APs) | 1.3 to 1.6 s | 26 | 16 | 0.9 MB |

The Org's client list drew 3,204 rows and about 119,000 DOM nodes.

The deployments Aeolus is meant for make this worse, each in its own way:

- **Office buildings and campuses:** deep trees (campus › building › floor) and hundreds to thousands of APs. People open the top as often as a floor.
- **MDUs:** thousands of small sites, a unit or a floor each with one or two APs. The Org is mostly sites, and counts matter more than rows.
- **Warehouses:** few sites, many APs, clients that roam all day (scanners, vehicles). "Now" changes fast.
- **Distributed enterprises:** many sites over WANs. Some always do not answer, so coverage is partial in the normal course. 0444's rule that missing is not zero then applies to every page, every time.

0444 made a failed read visible. It did not make reading cheap, and at a thousand APs some reads will fail or be late on every draw.

## Proposal

### One scoped summary, read once

The manager answers a page's question for a scope in one request. The scope is a site, a folder or the Org; the question is clients, APs, networks or health. The answer is built from what the manager already holds: each AP's latest report and minutes, and its config. It is not one request per AP.

It might look like:

`GET /v1/summary?node=<id>&of=clients&band=5g&limit=200&cursor=…`

and answers:

- **`asOf`.** The time the answer is of, one snapshot for the whole of it.
- **`coverage`.**
  - The APs in scope that the caller may see.
  - Of them: those heard from, those not heard from (with since when), and those whose state could not be had (with why).
  - This is 0444's note, given by the server: the page draws it, and draws nothing when all is well.
- **`counts`.** Totals over the whole scope, not over the page of rows: clients by band, by network and by health; APs by state.
- **`rows`.** One page of rows, in a stable order the caller chose, with `next` for the next page. A row is what a list draws (name, AP, band, signal, rate, health), not each AP's whole config.
- **`freshness`.** Per AP, when its report was had. Per row, when what it says was true.

### Rules that come with it

1. **Permissions before totals.** The scope is cut to what the caller may see before anything is counted. Counts never include, or hint at, what is outside it. A viewer of one building gets that building's totals, not the campus's.
2. **Missing is not zero.** A count over APs not all heard is marked so, with how many it lacks (0444). The UI says "at least *N*" or "not known", never a bare number.
3. **Paged, not whole.** No answer carries thousands of rows. The UI draws a page and asks for more as the person scrolls or filters. Filters and sorting are the server's, so totals and order agree.
4. **Stale answers are dropped.** Each request carries what it was for: the scope, filters and window. The UI draws an answer only if it is still the latest asked for that view (0443's rule for previews, made general). A late answer to an old question is thrown away, never drawn over a newer one.
5. **Detail on opening.** An AP's full config, a client's journey and an AP's reports are read when that one thing is opened, as now. They are never read to draw a list.
6. **Bounded work.** Each answer has a ceiling on time and size. When the manager cannot finish in time, it says what it covered, rather than answering late or not at all.

### A shared time window (a future interface requirement)

Pages that show time today each have their own span: an hour to 12 hours, a day, a week or 30 days (0294). The summary takes a time window: `since` and `until`, or `hours`. The UI should come to hold one window for what the person is looking at, shared as they move between Overview, Clients, Health and a client's Journey, and between a site and its APs.

This record keeps that window as a requirement of the summary's interface, so the server need not change when the UI adopts it. Building the shared window in the UI is not part of this proposal.

## What it would change

- The Org's client list, Overview, APs and Networks would each make about one request, plus one per further page. Today they make about 800.
- The tree, already folded past 60 APs (0444), would take its counts and states from the same summary of APs.
- An API client gets a stable, paged, permission-safe way to ask "how is this place" without walking every AP.

## Not decided here

- The endpoint's exact name, fields and ceilings, and whether summaries are cached between requests or worked out on each.
- Targets. A first one to measure against: an Org of 5,000 APs and 50,000 clients, whose Clients page is ready within 2 s on the harness, with one request and no more than 200 rows drawn.
- Whether minutes and usage (0294) move onto the same window parameters now, or later.

## Pages still using individual reads

0444 still applies to pages that read each AP separately. The four Org pages measured above now use scoped summaries. Site, folder and individual AP views keep their existing reads.
