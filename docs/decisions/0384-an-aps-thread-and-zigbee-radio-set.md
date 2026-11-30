# 0384. An AP's Thread and Zigbee radio, set

- Status: Accepted (Griff, 2026-11-14, as relayed by the port's session: "can you tell aeolus to create a tab for thread and zigbee like we have for BLE and yes we need some way to expose that in home assistant, probably have aeolus WiFi management do that as well"; and to Claude, 2026-11-15, "4 yes", of the Home Assistant side and of the AP's adoption)
- Date: 2026-11-15
- Proposed by: Griff. Written up by Claude
- Refines: 0379 (an AP's Thread and Zigbee radio, shown), 0156 (an AP's Bluetooth radio lent to Home Assistant)

## Context

- **0379 showed the radio and set nothing.** An Arista C-460 carries an 802.15.4 chip beside its Wi-Fi, which its firmware runs as a Thread border router and a Zigbee coordinator. Aeolus drew what the firmware says of it; whether each ran, and whether a home hub could use it, was set by hand on the AP.
- **The firmware has one config for it,** `/etc/config/iot-radio`, read on the lab's adopted C-460 on 2026-11-15: whether the radio is on, its Bluetooth, Thread, Zigbee, a door for each of the last two (the border router's REST API, port 8081; the coordinator's serial line over TCP, port 6638), the addresses those doors are open to, and the border router's backbone. Neither door asks a password: the address list is all that guards them, held by a firewall table of the firmware's own. A reload restarts only what changed, and no Wi-Fi.
- **Adoption moves the ground under one of its options.** The backbone is the device the border router announces itself on and routes Thread to. The firmware's own guess is the bridge; Aeolus moves an AP's management to a VLAN of the bridge at adoption (0152), and the bridge has no address from then on.

## Decision

### What a person sets

- **`system.iot_radio`,** in Locations, on a folder or an AP, as the AP's Bluetooth is lent (0156):
  - **`thread`,** on unless set off: the AP runs a Thread border router.
  - **`thread_rest`,** off unless set on: the border router is lent to a home hub, by its REST API.
  - **`zigbee`,** on unless set off: the AP runs a Zigbee coordinator.
  - **`zigbee_tcp`,** off unless set on: the coordinator is lent to a home hub, by its serial line over TCP.
  - **`allowed`:** the addresses the two doors are open to, IPv4 or IPv6, each an address or a block. With none, both stay shut.
- **An AP without such a radio makes nothing of it,** and nothing is refused: it is a setting for a folder of APs of every kind.

### What an AP does

- **The renderer writes the firmware's own config,** where the AP has it, and nowhere else. It is one more package of the config an AP renders, checks with the manager, applies, and takes back if it loses the manager.
- **Aeolus owns what it sets there,** as it does SNMP's (0052): what is unset is as the firmware has it from new, both running and both doors shut. A door someone opened by hand on the AP is shut again unless the settings open it.
- **The backbone is the management interface's device.** A person does not set it yet.
- **The rest is the firmware's:** whether the radio is on at all, its Bluetooth, the doors' ports.

### What is checked and said

- **The manager's render check** holds each of the four switches, and the addresses the doors are open to, to the settings: a door open to someone the settings do not let in is refused.
- **The report gains the backbone,** and the Thread & Zigbee tab says it, with what it means for a home hub.
- **An alert, `iot-radio-down`, a warning:** a daemon of the radio that does not run, or runs and is of no use, on a radio and a side of it that are on, once the AP has been up five minutes. With the one that speaks to the chip down, the others wait for it, and only it is said.
- **Settings has a section, Thread and Zigbee.**

## Consequences

- **An adopted AP's doors shut until the settings open them.** The lab's C-460 had both open by hand, to its home hub; the same is set in Aeolus before its agent takes this.
- **Turning `thread_rest` on or off restarts the border router,** as its firmware does: its Thread devices are a minute or two in coming back.
- **The doors ask no password.** `allowed` is a list of who may open them, on the network they are reached over: not a sign-in.
- **The Zigbee network is the home hub's.** The AP is its radio: Aeolus knows the coordinator runs, and who is connected, and nothing of the devices.
- **The package's name has a hyphen,** and the manager's reader of an AP's config took none in a package's name: it takes one now. Manager before agents, as with each field an agent gains.
- **Every AP's rendered config gains an empty package,** and so another hash; none applies anything for it.

## Not done

- **The backbone on a network a person chooses.** A border router's announcements do not cross a router: where the home hub is on another VLAN than the AP's management, as in the lab, the AP needs an interface on that VLAN for it, with a firewall zone of its own so that the AP does not come to route between the two. It waits on that VLAN reaching the lab's AP, and on agreeing with the firmware's side who makes the interface.
- **The radio's own switch, its Bluetooth and the doors' ports.**
- **An alert for a border router that has lost its Thread network** (detached).
- **A Thread network made or given from Aeolus.** The home hub does that, by the border router's API.

## Checked

- **The renderer and the render check,** with the CI's ucode: an AP with the radio as its firmware has it from new, lent to a hub at an IPv4 and an IPv6 address; one set by hand, under settings that say only that Thread is off, whose doors are shut again; an AP without the radio, under the same settings, which renders nothing. Each config held to another's settings is refused, a door open to one address more among them.
- **The agent's reading of the firmware's word,** with a backbone, and one that is no device's name, which is not passed on.
- **The manager:** the report with a backbone, and one badly said, left out; the alert, for each daemon, each way it is of no use, a side set off, the radio off, an AP just up.
- **On two APs, 2026-11-15, before its release:** the agent compiles, and the reading's test and five render cases give the same output as the CI's ucode, on OpenWrt 25.12.5 (which has no such radio) and on the lab's C-460 (the port's main build), whose own firmware's word was read with its backbone, `br-lan.1`, and both doors as they were set by hand.
- **In the UI,** against seeded reports: Settings' section with its five fields; the tab's backbone; the alert for a coordinator's daemon still waiting.
- **On the lab's C-460 through Aeolus, 2026-11-15, after its release (v0.353.0):**
  - **Nothing changed where the settings said what the AP had.** Both doors had been opened by hand, to the home hub. The same was set in Aeolus ten seconds after the manager had the schema, before the AP's agent updated: the agent rendered the radio's config as it stood and wrote nothing, and the hub's Zigbee connection stayed up.
  - **A change applied as the one package.** A second address let in and the Thread door shut, as a change that ends itself: the AP applied `iot-radio` alone, 35 seconds after the change, and ran the version five seconds later. The firmware's firewall table let both addresses in; the border router started again listening on the AP alone; the Zigbee daemon, the one that speaks to the chip and the hub's connection were untouched, as were the AP's four Wi-Fi networks.
  - **Ended, it went back:** the one address, the door open, the border router started again, within a minute. No report was refused throughout.
  - **The report said the backbone,** `br-lan.1`, and the other nine APs, which have no such radio, render the package empty and applied nothing.

## Not proven

- **A home hub using the Thread door.** No Thread network is on the AP, and Home Assistant's border router integration is not added: the hub is on another VLAN than the AP's backbone (Not done, the first).
- **The alert on a real AP.** No daemon of the lab's radio was down long enough to raise it.
