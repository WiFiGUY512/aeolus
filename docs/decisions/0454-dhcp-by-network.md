# 0454. DHCP by network

Accepted 2026-12-15. Extends [0065](0065-client-dhcp-watch.md) and [0452](0452-org-aps-and-networks.md).

## What the operator sees

Griff asked for a compact network summary and expandable AP details. In a ten-AP deployment the same two DHCP servers took up twenty rows. A client labelled as having no address also had an address in the client list. The two views used different observations.

The Networks tab groups the latest reports by network ID and SSID. Each network lists its reporting AP count, distinct server addresses, answered and unanswered requests, and status. The numbers describe each AP's ten minutes ending at its last report. Server addresses can remain in the AP's observations for longer. Expand a network for the AP links, report ages, server MACs, clients and individual counts.

- One AP with requests and no replies stays visible in red even when other APs receive replies. Competing replies from different servers to the same transaction stay red too. A list of several servers alone is normal.
- Some requests missed while others succeeded on an AP is shown in amber. A quiet network is neutral. Partial coverage is called out and does not earn a Healthy label.
- **No DHCP Request** includes a client watched from joining with no request seen for at least 60 seconds. **Static IP** means the AP observed IPv4 usage and can include a client reusing its lease. **Unknown IP** means the AP had no IPv4 address observation for this association. The client list can still show a remembered address. Neither label alone triggers a failure warning.

## Scope and cost

The Org calculation covers all permission-filtered current reports before any network or diagnostic paging. It uses the existing Networks summary. Sites and individual APs use their existing reads. The summary shows affected networks first. AP detail pages show affected APs first and carry up to 12 APs in the UI. When the current Org page has only part of a network the manager pages that network separately. Expansion never reads individual AP configurations.

The DHCP relay panel, alert policy, AP observation rules and database schema stay unchanged.

## Checks

Exercise silent and partially answered requests, competing replies, one server retransmitting an answer, two servers answering different requests, missing reports and a tenant without access to the failing AP. In a large deployment place a failure beyond the first diagnostics page. Confirm the summary still names the problem, the failing AP comes first and paging retains the network. Check neutral client labels and fit at 390 px.
