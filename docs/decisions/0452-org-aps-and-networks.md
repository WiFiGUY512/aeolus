# 0452. Org APs and Networks use scoped summaries

- 2026-12-15. Accepted for release.
- Completes the four Org pages measured in [0445](0445-fleet-scale-data-retrieval.md). Griff approved merge and deployment during stabilization.

## Reading the fleet

The Org APs and Networks tabs each ask for [one summary](../api.md#aps-and-networks-in-a-location-0445-0452). Both reuse the permission-filtered latest reports and the current presence calculation from 0450. The 0450 time, report, observation and response budgets apply. The shell retains its tree, account and fleet reads. Sites, folders and individual APs retain their existing views.

APs uses Overview's state ordering and noise calculation. Its selected band governs radio details. Its client count includes all bands. Only the current page needs extra fields for health, scan radio, channel settings, uplink and power. Detection, AP links, version, firmware, rename and move remain available under their existing permissions.

The Org Networks editor still applies to the Org and its descendants. A separate read-only table shows the networks configured or in use farther down the tree. Two networks may carry the same SSID, and one network may have different SSIDs at two sites. The table groups by both values. A client seen more than once belongs only to its winning AP. Counts across incomplete reports are lower bounds, including the number of APs with clients. An absent report cannot establish a zero.

The manager reduces tunnel verdicts and steering modes across all current reports before paging diagnostic rows. The page shows up to 60 APs with observations, including Thread, Zigbee, DHCP, RADIUS, transports, stopped steering and networks set on APs themselves. Each AP's diagnostics stay together. Existing steering history and relay reads remain separate. When only part of an AP-managed SSID group is on the page, the UI shows the membership count and directs the operator to a site or AP. It cannot issue an import or removal for an accidental subset.

## Keeping a page current

The manager searches and orders before paging. The UI resets the cursor on a new sort, search or band. AP diagnostics have an independent cursor. The existing render generation rejects stale replies, and the draft guard protects unsaved edits. Failure offers Retry. No summary error triggers per-AP config requests.

## Checks

Start a fresh R4 fixture with 50 sites of 16 APs and three Sandbox APs. Open Sandbox Overview, Org APs, Org Networks and Org Overview at 5 GHz in each of three fresh Chrome profiles. Measure until page content and two animation frames, counting API reads and decoded bodies through another 1.45 seconds. On run three, measure 41 seconds idle separately on APs and Networks. This fixture does not establish the proposed 5,000-AP performance target.
