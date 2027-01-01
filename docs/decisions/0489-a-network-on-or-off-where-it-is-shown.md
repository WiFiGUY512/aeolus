# 0489. A network on or off where it is shown

- Status: Proposed
- Date: 2027-01-01
- Proposed by: Griff: "I dont have an ability to easily switch an ssid on or off for a location or even on a single AP without editing them". Written up by Claude
- Refines: 0051 (switches on a network's card), 0442 (a site's own over its profiles')

## Context

- **A site or an AP could already turn a network off for itself:** the field is `network.<id>.enabled`, Broadcast. It was found only in the network's Edit form.

## Decision

- **Each card on a Networks tab has a switch beside its SSID:** whether the network is broadcast there.
  - On an AP's page it is for that AP alone; on a site's, for it and what is below; on a profile's, wherever the profile is used.
- **It is a draft of the page's one save (0204),** as the card's other switches are. The preview names the APs it reaches, and says that turning it off disconnects the network's clients.
- **Switched back, a site or an AP follows what is above it again:** what it set is taken away where that gives the same, and not set the other way.
- **Locked above, or for a viewer, the switch shows what is in force** and cannot be pressed.
- **A test network has no such switch:** it is on only for a time, from its own panel (0179).

## Consequences

- **An AP that set it for itself keeps that** when its site's switch is moved, as with every setting.
- **The switch at a site says what the site has,** not that an AP below differs.
- **Nothing changes in the config, the agent or the API.**

## Checked

- **On a manager of its own, with made-up APs:** off and on again at an AP and at a site, on at an AP whose site has it off, the Edit form open beside it, and a network locked by its profile. What was sent, and the APs each preview named, were as above.
- **Not on a real AP.** What an AP does with the field is as it was.
