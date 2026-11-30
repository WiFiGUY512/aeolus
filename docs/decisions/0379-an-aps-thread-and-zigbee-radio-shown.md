# 0379. An AP's Thread and Zigbee radio, shown

- Status: Accepted (built under Griff's standing word to keep developing Aeolus. His ask came by the session porting OpenWrt to the Arista C-460, which relayed it on 2026-11-14, and was not typed to this one: "can you tell aeolus to create a tab for thread and zigbee like we have for BLE and yes we need some way to expose that in home assistant, probably have aeolus WiFi management do that as well". This is the first part: the tab, which shows. Setting the radio, and Home Assistant, wait)
- Date: 2026-11-14
- Proposed by: Griff, as relayed. Written up by Claude
- Refines: 0156 (an AP's Bluetooth radio lent to Home Assistant), 0157 (what an AP's Bluetooth radio hears), 0290 (a report taken as much as it can be)

## Context

- **Some APs carry a radio for the low-power networks of things beside their Wi-Fi.** The Arista C-460 has a Silicon Labs EFR32MG24: one 802.15.4 chip that runs Thread and Zigbee, and Bluetooth with them.
- **The OpenWrt port of that AP drives it,** with the chip's daemons: one that speaks to the chip, an OpenThread border router, a Zigbee daemon, and a bridge that gives the AP a Bluetooth device.
- **It says how the radio is on ubus:** `iot-radio status`, read-only and with no credentials in it. Its shape was agreed with that port's session, and this was built against three replies taken from a real unit on 2026-11-14: with no Thread network, with one just made, and with it attached.
- **That reply is the firmware's to shape.** It will grow, and an agent or a manager may be older than the firmware beside it.
- **Aeolus read every part of a state report as strictly as the whole:** a field the manager did not know had the whole report refused, as 0290 found for lists and mended for them.

## Decision

### The AP passes on what its firmware says

- **Where ubus has `iot-radio`, the agent asks its status with each state report,** and reports `iot_radio`. An AP without it reports nothing.
- **Only the fields the manager knows, each of the kind it expects.** A field of another kind is left out, text is cut to a length, and what the agent does not know is not passed on. So a firmware grown past its agent loses a field, and never a report.
- **What it says:**
  - the chip, and whether the radio is switched on;
  - what the chip runs: Bluetooth alone, or Thread and Zigbee with it;
  - each daemon: up and since when, started and still waiting, or not running; whether the link to the chip is up; and, of the border router, whether it answers (added the same night, with the firmware's second release: one that runs and gives no answer in two seconds says so, and the tab shows it as of no use);
  - the Bluetooth device it gives the AP;
  - **Thread:** the AP's role in a Thread network (leader, router, child, detached, or none); the network's channel, name, PAN ID and extended PAN ID; its own short address and partition once attached; whether it is the network's border router; and its neighbours, each with its role, addresses, signal and how long since it was heard;
  - **Zigbee:** whether the radio's half of a coordinator runs. Not the Zigbee network, its channel or its devices: those are kept by the software that uses the radio, and the AP does not know them;
  - **the two doors another uses the radio by,** as Home Assistant does: the border router's REST port, and the Zigbee daemon's TCP port. For each, whether it is open, to whom, and who is on it.
- **Short addresses are written one way,** four hex digits without `0x`: OpenThread prints a neighbour's with it and the AP's own without.
- **Not the Thread network's key, nor any credential.** The firmware's reply has none, and the agent would not pass one on.

### The manager takes it whole, or leaves it out

- **`iot_radio` is a part of the report:** one object, taken whole or left out whole. One the manager cannot read, or that does not pass its check, is left out, and the rest of the report is kept.
- **It is said as a list's bad element is** (0290): in the answer to the AP, and by the alert `report-trimmed`, keyed `report-trimmed:iot_radio`, which says it was not as the manager knows it.
- **Parts are a list of their own beside the report's lists,** for the next thing a firmware says of itself.
- **Kept with the report,** as long as reports are. Nothing else is stored.

### Where it is shown

- **An AP that says it has such a radio has a tab, Thread & Zigbee,** before Health, as one that says what its Bluetooth radio hears has Bluetooth.
- **The radio:** its chip, what it runs, each daemon as a chip of its own, and its Bluetooth device.
- **Thread:** the AP's role, whether it is the border router, the network, its neighbours as a table, and the door for Home Assistant with the address to give it.
- **Zigbee:** whether the radio is ready for a coordinator, the door for ZHA or zigbee2mqtt, and who is connected. It says the network is not the AP's to know.

## Consequences

- **Nothing is set.** The radio's switches are the AP's own (`/etc/config/iot-radio`), and Aeolus renders none of them yet.
- **As fresh as the AP's last report:** five minutes at most. A daemon that stops is seen then, and raises no alert yet.
- **An image must offer `iot-radio status`.** The C-460 port's does. The chip's firmware is under its maker's licence, so that image is not a public one.
- **Asking costs one ubus call a report,** which fails at once on an AP without the radio. A plugin that hangs holds the report for as long as ubus waits: the C-460's waited without limit on a border router stopped in its tracks, and its second release answers in two seconds at most, measured on the unit.
- **Manager before agents,** as whenever the report gains a field.

## Not yet

- **Setting it from Aeolus:** the radio on or off, Thread, Zigbee, each door and who is allowed, as settings of the AP rendered into `/etc/config/iot-radio`. The renderer must then keep what the image set beside it: its firewall zone and rules, and the Bluetooth service it turned off.
- **Home Assistant:** adding the border router and the Zigbee radio to it. It is Griff's Home Assistant, and waits for his word.
- **An alert** where a daemon is not running, or the AP has fallen off its Thread network.
- **A folder's view** of its APs' radios, and Thread devices as clients.
- **Bluetooth on this chip:** its controller refuses the legacy scan the Bluetooth reader asks for (0281). An extended scan is owed.

## Checked

- **The agent's module, with the CI's ucode and on OpenWrt 25.12's (musl), to the same output:** the three replies of a real C-460; neighbours as the plugin's code writes them; both doors open; the radio off; daemons starting and stopped; and a reply shaped as none should be, of which each wrong field is left out and the rest kept.
- **The agent compiles on OpenWrt 25.12.5.**
- **The manager:** the radio as the agent writes it, kept; switched off; one with a field the manager does not know, left out and said, with the report's clients kept and the alert raised; what is no object; a report with none; and each bound of the check.
- **The tab, in the UI's harness,** from a report as the agent writes it.
- **Not seen yet on a real AP through Aeolus.** The C-460 runs its image from RAM and is not adopted. Its port's session will say when one is installed.
