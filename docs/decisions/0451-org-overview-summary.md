# 0451. Org Overview reads one AP page and a radio summary

- 2026-12-14. Accepted for release.
- Continues [0445](0445-fleet-scale-data-retrieval.md) and [0450](0450-org-clients-summary.md). Griff approved Org Overview during stabilization.

## The Org's question

Both R4 and Classic ask the manager for [one Overview summary](../api.md#overview-of-a-location-0445-0451). The shell still reads the tree, names, account and fleet. Alerts, usage, assurance, roaming and client health retain their own histories and failure handling. The picker passes the same number of hours to the summary and usage. Classic's strip still covers a day. The band changes the AP table and airtime. The client figure covers every band.

The manager filters the APs by view rights first. It takes contact times, running versions, last reports and one band's recent radio measurements in a single read transaction. It shares the movement and presence calculation with Org Clients. When checking held configurations it uses the in-memory settings and the report already read. No per-AP config request or additional per-AP state query is needed. No config document goes to the browser.

Only current reports contribute clients. An unread or unheard AP makes the count a lower bound. A good empty report can say zero. With no usable report, the client figure is unknown. AP contact, a current report and a confirmed config version are separate observations. A held AP that is offline counts as offline on the AP card. Its held config can still need attention in Alerts.

## Measurements and paging

The manager reduces samples as it reads them. It keeps a noise floor over 15 minutes by the existing noise rules and a busy reading where a measured minute ended within five minutes. The busiest radio supplies the one hour-long chart sent to the page. This lifts 0448's 60-AP airtime cutoff for the Org. Missing readings stay blank. Sites and folders keep their current behavior.

The manager orders the whole visible scope before returning 60 APs. R4 offers all nine sorts. Classic starts with the busiest APs. A change of band, window, look or order resets paging. The page render generation discards late replies. Each page is live, so a change in the fleet can move an AP between pages. A failed read offers Retry without falling back to independent config reads. The limits in 0450 still apply.

## Repeating the comparison

Run the R4 development fixture at `UIDEV_SCALE=50` and `UIDEV_SCALE_APS=16` on each revision. In a fresh browser profile open Sandbox Overview, Org Clients, then Org Overview at 5 GHz over a day. Measure to the cards and two animation frames. Count all API requests and decoded body bytes through another 1.45 seconds. Repeat three times. On the third pass, clear resource timings and leave Overview idle for 41 seconds. Check Site 02 Clients separately. These are loopback measurements with synthetic reports.
