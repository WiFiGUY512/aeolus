# 0386. Every radio under Radios, every network under Networks

- Status: Accepted (Griff, 2026-11-15: "under radios, I think we need WiFi, BLE, Zigbee, and Thread with all their configurable (whole radio) based options, the same for 'Networks' for the configuration of their individual network configs (provided there are any, I am not sure)")
- Date: 2026-11-15
- Proposed by: Griff. Written up by Claude
- Refines: 0284 (the pages' tabs), 0156 (an AP's Bluetooth radio lent), 0379 and 0384 (an AP's Thread and Zigbee radio, shown and set)

## Context

- **An AP's radios were set in three places.** Its Wi-Fi under Radios; its Bluetooth under Settings, in a panel of its own; its Thread and Zigbee radio under Settings too, in a section added with 0384, and shown on a tab of its own on the AP's page (0379).
- **What each of those radios has to set, and whether it has a network:**
  - **Bluetooth:** whether it is lent to Home Assistant. No network.
  - **Zigbee:** whether the coordinator runs, whether it is lent to a home hub, and who may reach it. Its network, the channel and the devices, is the hub's: the AP is the hub's radio.
  - **Thread:** whether the border router runs, whether it is lent, who may reach it, and the backbone it announces itself on. It has a network: a name, a channel, a PAN ID. A home hub makes it, or gives the border router one it has.

## Decision

- **Radios, Settings, has a card for each radio beside the Wi-Fi bands':** Bluetooth, Zigbee and Thread, each with the switches Aeolus sets of the whole radio, there whether or not anything sets them, with where each comes from and Follow where it is set here; and one line, Home hub, for the addresses the Zigbee and Thread doors are open to, which is one setting for both. They are drafts of the page's one save, with the bands'.
- **Each card says how the radio does:** on an AP's page its own, by its last report; on a folder's, a line for each AP below that has the radio.
- **Networks has the Thread network and the Zigbee network** below the Wi-Fi networks, where an AP here has the radio: Thread's name, channel and IDs, each AP's role in it, its neighbours and its backbone, and on an AP's page the neighbours it hears; Zigbee's as the radio's half alone, with the hub connected to it. Both say who keeps the network.
- **They are in no other place.** Settings loses its Bluetooth panel and its Thread and Zigbee section, and its form of every system setting leaves them out; an AP's page loses its Thread & Zigbee tab, whose parts are now under Radios (the radio) and Networks (the network).
- **The settings themselves do not move:** `system.ble_proxy` and `system.iot_radio` are as they were, so nothing an AP renders changes.

## Consequences

- **An AP's Bluetooth tab stays:** it lists the devices heard (0157), which are neither a radio's settings nor a network.
- **A link to an AP's old Thread & Zigbee tab lands on its Overview.**
- **The Thread network is shown, not set.** Giving a border router a network from Aeolus would have Aeolus hold the network's key: not done (0384).

## Checked

- **In the UI, against seeded reports:** the cards on a folder's Radios and an AP's, with their switches, the Home hub line and each AP's state; a change of three of them previewed as one, each saying its own part; the two networks on a folder's Networks and an AP's, with the neighbours; Settings and its form without them.
- ESLint over every script; the UI's tests.
