# 0390. A Bluetooth scan that leaves a shared radio its air

- Status: Accepted (Griff's standing word on Aeolus's own development; asked for by the port's side, which owns the radio's firmware, 2026-11-15)
- Date: 2026-11-15
- Proposed by: the port's session for the Arista C-460. Written up by Claude
- Refines: 0385 (a Bluetooth radio scanned the extended way), 0156 (an AP's Bluetooth radio lent to Home Assistant)

## Context

- **The proxy scans without a pause.** It has the controller listen 10 ms of every 10, as `hcitool lescan` does: on an AP whose Bluetooth controller has its radio to itself, that costs nothing and misses nothing.
- **An Arista C-460's Bluetooth is not a radio of its own.** One chip serves Thread, Zigbee and Bluetooth, and since 0385 the proxy scans there too.
- **On 2026-11-15 that radio failed twice in an evening** with the proxy's scan running: it stopped completing transmissions under the firmware's own trial of a look across the channels (Thread down for two and a half minutes), and reset by itself twenty minutes later (its Zigbee side deaf for an hour after, unseen by anything). The cause of neither is shown. A scan that never leaves the radio free is the one thing both had beside them, and the 802.15.4 side needs air time too.

## Decision

- **Where the controller is the Bluetooth of the AP's Thread and Zigbee radio, and Thread or Zigbee is on, the proxy listens 30 ms of every 320:** what ESPHome's own proxies hold beside their Wi-Fi. The firmware's word of the radio says which controller is its Bluetooth.
- **It asks at each start of a scan,** so a radio whose Thread and Zigbee are turned off is scanned without pause again, and one where they are turned on is not.
- **Elsewhere the scan is as it was.**
- **And a stop says what it is:** stopped, as at each update of the agent, the proxy said "no longer lent". It says it is stopping, and that its scan starts again with it.

## Consequences

- **On such an AP an advertisement is heard about one time in ten.** A device that advertises every second is heard every ten or so: enough for presence and sensors, as with any ESPHome proxy, and slower to show a device that speaks seldom.
- **Only the extended scan can be slowed** (0385): `hcitool lescan` has no setting for it. The one shared radio the lab has is scanned the extended way.

## Not proven

- **That the scan was the cause.** The port's side watches the radio with it slowed.

## Checked

- **`aeolus.hciscan`,** with the CI's ucode and on two APs (OpenWrt 25.12.5 and the port's main build), to the same output: a radio that is shared, by the firmware's word, and six that are not; the scan's settings on one, listening and actively.
- **The proxy compiles on both builds;** a C-360 and an R7800 say their controller has its radio to itself.
