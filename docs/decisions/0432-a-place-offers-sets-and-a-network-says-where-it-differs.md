# 0432. A place offers sets, and a network says where it differs

- Status: Accepted (Griff's standing word on Aeolus's own development; from the deployment walkthrough, 2026-11-30)
- Date: 2026-12-10
- Proposed by: Claude, from the walkthrough's "Where the pieces are hard to see today"
- Builds on: 0320 (a services folder's Applies at), 0046 and 0048 (a network made in one services folder), 0284 (the mockup's density)

## Context

- **Writing out a deployment step by step (a home with 4 APs, and an MSP's apartment complex) showed seven places where the model is sound but the screens hide how it fits.** This decision takes two of them.
- **Giving a place its sets had two doors with two names.** A Locations folder's Networks tab had a **Service folders** row. A services folder's page had **Applies at**, with **Apply at…**. They are one relation, seen from either end.
- **A site's variant could not be seen from the network.** An MSP's Leasing office takes a folder inside the customer's set, where Residents is turned off. That difference was shown only on the subfolder's own page. Someone reading the network on the customer's folder saw no sign of it, and the Leasing office's card did not say what it does differently.

## Decision

- **One word on both sides: a place *offers* sets, and a set is *offered at* places.**
  - The Locations row is **Offers**.
  - The services folder's panel is **Offered at**, and its button is **Offer at…**.
  - The previews, the Add a network form and the change log say "offers" too.
  - The noun stays "services folder". Renaming the Services tree is a separate question.
- **A network's card has a Differs row where it is set otherwise than where it is made.**
  - **Folders below:** for each services folder below the one the card comes from, the row says the places that offer it and what it sets, with a link to it. For example: "At Leasing office, from Services › Lobby off: Broadcast off".
  - **This folder:** when the card comes from a folder inside the set that sets things of its own, the row says what that folder sets, and that the rest comes from the folder where the network is made.
  - **Hidden values:** a secret is said only as "its own".
  - **No difference:** the row is not drawn.
- **The folders below are read once for the tab, not once for each card.** A folder that broke hierarchy is left out, because it is a branch of its own. Delete already treats it the same way (0048).

## Consequences

- **Fewer words to learn.** Both doors to the same relation read the same, and the getting-started guide says it that way.
- **A variant is seen where the network is read**, on both the customer's folder and the place that takes the variant.
- **A Networks tab reads each services folder below the ones it offers, once.** A deep Services tree costs one read per folder below.

## Status of this

- **Seen in the UI harness:**
  - Sandbox's Lobby card says "At Leasing office, from Services › Lobby off: Broadcast off".
  - Leasing office's card says "Here, from Services › Lobby off: Broadcast off · the rest as Services › Sandbox".
  - The Lobby off folder's page shows **Offered at** with **Offer at…**.
- **Still open from the walkthrough:**
  - Access, meaning keys, portal, vouchers and guests, all under the network.
  - The services folder page's tabs.
  - Library sections for RADIUS servers, portal pages and tunnels.
  - Naming the Services tree for what it holds.
