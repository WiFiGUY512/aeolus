# 0435. A services folder's page in tabs

- Status: Accepted (Griff's standing word on Aeolus's own development; "go ahead", 2026-12-10)
- Date: 2026-12-10
- Proposed by: Claude, from the deployment walkthrough's "Where the pieces are hard to see today"
- Builds on: 0284 (a Locations folder's tabs), 0320 (where a services folder applies), 0432 (offered at; Differs), 0434 (a network's Access)

## Context

- **A services folder's page was a raw list of fields.** Each network was a panel of rows, every value with its "here" and Follow, with no shape. Below that came Applies at and a per-user keys panel for each WPA2-PSK network.
- **The same networks, seen from a place (Locations › Networks), are cards.** Each card shows what the network is, how it travels, its Access (0433) and where it differs (0432), with Edit and the switches. The folder where the networks are made showed none of that.
- **The walkthrough asked for the page's tabs.** In the mockup they were Networks, PPSK, Captive portal, Applies at and All settings.

## Decision

- **A services folder's page has three tabs: Networks, Offered at and All settings.**
  - **Networks** (the default) draws the folder's networks as Locations › Networks draws them. Each is a card with Edit, Delete and the switches, its Access and its Differs, and **Add a network** puts one in this folder.
    - The page is no AP's, so every band is drawn as one the network may be offered on, never "no radio here".
    - A VXLAN network's tunnels are those in force at the Org and at each place that offers this folder.
  - **Offered at** is the panel 0320 and 0432 made, with Offer at….
  - **All settings** is the list it was, with each value's origin and Follow.
- **PPSK and Captive portal are not tabs of their own.** Since 0434 a network's keys, portal, vouchers and guests are its card's Access, on the Networks tab. A tab for each would say the same again.
- **The per-user keys panels go from the page.** Everything they did, Add many included, is in the card's Access.
- **Moving to another services folder in the tree keeps the tab**, as Locations does.

## Consequences

- **A network reads the same where it is made and where it is offered.**
- **An operator who works only from a services folder (a leasing office's keys, say) finds the keys under the network's Access on the Networks tab**, as on a place's Networks tab.
- **The Networks tab reads each place that offers the folder once, for its tunnels.**

## Status of this

- **Seen in the UI harness on Sandbox's services folder:**
  - Networks draws the three networks as cards with their Access, and Lobby's Differs.
  - Edit opens the form. The tunnel picker lists Sandbox's tunnels, and the VXLAN path draws in full.
  - Offered at and All settings draw as before, and the tree's links keep the tab.
