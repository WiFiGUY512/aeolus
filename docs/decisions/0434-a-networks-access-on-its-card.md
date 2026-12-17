# 0434. A network's access on its card

- Status: Accepted (Griff's standing word on Aeolus's own development; "go ahead", 2026-12-10)
- Date: 2026-12-10
- Proposed by: Claude, from the deployment walkthrough's "Where the pieces are hard to see today"
- Builds on: 0070 (per-user keys), 0098 (a network's RADIUS server), 0371 (a guest portal), 0372 (vouchers), 0432 (a place offers sets)

## Context

- **Who gets on a network, and how, was spread across the card and two pages.**
  - The security was one row among the card's settings, and the portal another, further down.
  - The card had a count of per-user keys that opened to the list, with a "manage" link to the services folder's page. Keys were added many at once only on that page.
  - The vouchers and the portal's guests were lines at the card's foot.
  - The RADIUS server an Enterprise network's clients sign in at was not on the card at all.
- **The walkthrough named this:** "PPSK keys and vouchers live in two different places." It asked for both under the network they belong to, as its Access.

## Decision

- **A network's card has an Access section**, under one heading, after what the network is and how it travels. It holds:
  - **Security**: moved from the card's settings.
  - **Signs in at**: for WPA Enterprise, the RADIUS server and its port, and the second server if one is set. Where MAC authentication is on without Enterprise, the row is called "Devices' MACs at". Secrets are never shown.
  - **Per-user keys**: on a WPA2-PSK network. It opens to the list, where keys are added, rotated and revoked, and now **added many at once** too, with the passphrases shown once and offered as a CSV file, as on the folder's page. The "manage" link is gone: there is nothing left that only the folder's page can do.
  - **Portal**: what the guests do, agree on a page or type a voucher's code. It is moved from the card's settings.
  - **Vouchers** and **Portal guests**, as before.
- **The services folder's page keeps its per-user keys panels for now.** The keys belong to the folder that offers the network (0070). An operator who works only from that folder keeps them there until the page gets its tabs, the walkthrough's next item.

## Consequences

- **One place answers "who can get on this network, and how"**: the network's card, on any Locations folder or AP that offers it.
- **The card is a little longer on a network with keys or a portal**, by the Access heading. The rows are the ones it had, plus Signs in at.
- **A narrow card scrolls its key list sideways**, rather than cutting it off.

## Status of this

- **Seen in the UI harness:**
  - A WPA2-PSK network's Access shows its 2 keys. Opened, it has Add key and Add many.
  - A click-through network shows its portal and its guests.
  - A voucher network shows its portal, its vouchers and its guests.
  - An Enterprise network shows "Signs in at 10.20.0.5:1812, then 10.20.0.6".
