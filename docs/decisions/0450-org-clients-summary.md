# 0450. Org Clients reads one page at a time

- 2026-12-14. Accepted for release.
- Starts [0445](0445-fleet-scale-data-retrieval.md) and amends the deferral in 0446.

Griff reopened development of 0445 during burn-in and approved deploying the first part for Org Clients. The rest of the stabilization work continues.

## What the Org reads

Clients › Wi-Fi › On now asks the manager for one [client summary](../api.md#clients-on-now-in-a-location-0445-0450). The shell still reads the tree, names, fleet state and account. Sites and individual APs retain their existing lists. Overview, APs, Networks and the shared time picker are subsequent work.

The manager selects visible APs below the Locations node first. An indexed SQLite read takes the newest state and last contact for each of those APs. A second query in the same read-only transaction supplies the client names, first sightings and scoped join counts. This removes the old 500-client cut-off for join counts. The read does not hold a write reservation while APs report.

The manager takes a copy of recent movement for those APs once per request. It excludes stale reports (0392), uses the last activity and join to settle competing reports (0185), and includes arrivals and departures from minutes and events (0251, 0252). A new network does not inherit the previous address, login or VLAN. Optional DNS data has a separate 750 ms budget shared across configured logs. Unavailable DNS information is disclosed.

The answer carries a time, coverage and counts for the scope, counts for the filters, and at most 200 rows. Signal ascending is the default. Every sort ends with MAC ascending. A cursor is an offset into a fresh answer, so membership can change between reads. The UI keeps the cursor on refresh and resets it on filter or sort changes. Late replies cannot replace a newer search. Everyone seen gets presence for its own rows, even for clients beyond page one. Opening Block reads the selected AP's configuration before preparing the preview.

## What may be missing

Each missing source has a reason. Partial counts are lower bounds. When no report can say who is present the answer has no client counts. A usable report listing nobody can say zero. No failed summary triggers individual AP reads.

An answer has a four-second deadline, a 2 MiB encoded size limit, and limits of 10,000 APs, 64 MiB of report data to decode and 100,000 client observations. Reports beyond the decode or observation budget are marked unread. If a request-wide limit prevents a reliable answer, the response records the visible scope as unavailable and explains why. These are implementation limits. The 5,000-AP target in 0445 still needs its own measurement.

## Checks

Use the R4 development fixture with `UIDEV_SCALE=50` and `UIDEV_SCALE_APS=16`. Start on Sandbox Overview, then open Org Clients at 5 GHz. Check the page, the next 200 clients, a filter reaching beyond that page, a delayed search, failure and retry, and a 41-second idle interval. Count summary reads and individual AP configuration reads separately from all other API requests. Keep Org Overview and Site 02 Clients as comparisons.
