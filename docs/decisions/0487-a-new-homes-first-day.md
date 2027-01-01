# 0487. A new home's first day: its country, its own restarts, and its one network

- Status: Proposed
- Date: 2026-12-30
- Proposed by: Claude, from a run of the published Home Assistant app as a new user has it (v0.454.0, a stock OpenWrt 25.12.5 AP)
- Refines: 0209, 0351, 0474

## Context

Three things a new user met on the first day:

- **Nobody asked for the country.** `system.country` is unset on a new Org. OpenWrt 25.12 then writes `00` on a 6 GHz radio, which hostapd refuses, so 6 GHz never starts, and nothing said why.
- **A just-adopted AP warned `uplink-flaps`,** of a cable or a connector. Aeolus had restarted its network itself.
- **`shared-with-wifi` stood for good on an ordinary home.** The guide puts the main network on VLAN 1, where the AP is managed too.

## Decision

### The country

- **It is asked for where an AP is adopted,** beside its site, only where that site has none. There is no guess: Adopt waits for one to be picked.
- **It is set on the site, before the AP goes there,** so the AP's first config has it. Not on the Org: that would restart the Wi-Fi of APs in other sites.
- **Adopting an AP joined by hand** says in its review that the site has none, and where to set it.
- **A warning, `no-country`,** on an AP with radios while no folder of its sets one. It says what it costs, 6 GHz first where the AP has it.
- `POST /v1/add/look` says which sites have none (`no_country`), and `POST /v1/add/join` takes `country`.

### Links lost to Aeolus's own restarts

- **The manager knows when they are:** as the AP enrolls, and before it says how an apply went.
- **Up to two links lost in each are not counted:** within a minute of enrolling, and from five minutes before an apply is said to a minute after. An apply waits up to 90 seconds for the manager and 150 for the Wi-Fi before it is said.
- **Two, not all:** a cable that keeps failing meanwhile is still said. One restart takes the link once, and an apply that finds a tunnel gone restarts the network again.
- **By the manager alone:** the agent is as it was, so it holds for APs on older agents too. The minutes keep every loss, and Wired, Uplink shows them.

### An AP managed on its Wi-Fi's network

- **No warning where the AP has one private network for everything:** there is no other VLAN to manage it on, so the warning asked for what the home does not have. That is:
  - every network it has on is on the one VLAN the AP is managed on, with no tunnel, no fallback, and no VLANs for some of its clients;
  - none of them takes in strangers: none is open or OWE, has a guest portal, keeps its clients apart, or lets them reach the internet alone;
  - every SSID the AP reports there is one of them.
- **Else it warns as before (0209).** So an open or guest network beside the home's on that VLAN is warned of.
- **The guide says to give a guest network a VLAN of its own.**

## Consequences

- **An AP whose country was set on the AP itself, and not in Aeolus, warns `no-country` too.** The manager cannot see it. Setting it in Aeolus ends the warning.
- **A home that adds a second VLAN is warned again** about its main network: it then has VLANs, and could manage its APs on one of their own. One that will not can acknowledge the warning (0369). Leaving VLAN 1 out of the warning altogether was the other way; it would also hide a network put there by mistake on a site that keeps VLAN 1 for its APs.
- **Up to two real losses right at a join or an apply go unsaid.**

## Checked

- `TestCountryAtAdoption`, `TestCountryKept`, `TestNoCountry`, `TestUplinkOwnRestarts`, `TestManagedOnTheOneNetwork`, `TestOneNetwork`, `TestOpenNetworkOnManagement`, `TestFirstDay`.
- **On a virtual OpenWrt 25.12.5 AP, adopted from the page:** the join took its link once, two seconds after it enrolled, and the first apply once, ten seconds before it was said: the two that made the warning, and none now. Its link then pulled twice: warned.
- **Not checked:** a real AP; a 6 GHz radio; the two Wi-Fi warnings on an AP with radios, as the virtual one has none.
