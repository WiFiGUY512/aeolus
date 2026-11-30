# 0387. A border router's backbone on a VLAN of its own

- Status: Accepted (Griff, 2026-11-15, as relayed by the port's sessions: "the AP should already be a trunk and can have whetever vlan is on that trunk"; and "4 yes" to Claude, of the Home Assistant side of Thread and Zigbee)
- Date: 2026-11-15
- Proposed by: Griff. Written up by Claude
- Refines: 0384 (an AP's Thread and Zigbee radio, set), 0386 (every radio under Radios)

## Context

- **A Thread border router announces itself on its backbone,** the network it routes Thread to: by router advertisements and multicast DNS, neither of which crosses a router. So whatever is to reach its Thread devices, a home hub above all, has to be on that network.
- **0384 made the backbone the AP's management network.** In the lab the home hub is on another VLAN than the APs are managed on, so the border router could be lent and still be of no use to it.
- **The lab's switch did not carry that VLAN to the AP** until 2026-11-15, 17:27: the AP's port was tagged for it, and the switch's own uplink was not. The AP said so all along: "VLAN 20 silent on the uplink".
- **Agreed with the port's side, which owns the radio's firmware:** Aeolus makes the AP's interface on the VLAN and names its device as the backbone; the firmware makes the firewall zone for whatever device the backbone names, forwarding only to and from Thread.

## Decision

- **`system.iot_radio.backbone_vlan`:** the VLAN the border router's backbone is on. Unset, or the VLAN the AP is managed on, the backbone is the management network, as before.
- **The AP takes an interface on that VLAN,** `aeolus_thread`, on the uplink's bridge, with the VLAN tagged on the uplink as for a network on it. The radio's own config names its device as the backbone.
- **IPv6 alone,** by the network's own router advertisements, with no route out and no DNS servers taken from it. Thread is IPv6. An IPv4 address there would have the AP answer whatever is on that VLAN, the manager and the hub among it, from an address that is not its management's: its own traffic would leave the way it is managed by.
- **In no firewall zone of Aeolus's.** The zone is the firmware's.
- **The VLAN is watched on the uplink** as a network's is: one that goes silent is said.
- **The manager's check** holds the radio's backbone to a device on that VLAN, and the interface to IPv6 alone with no route out; it refuses the interface unasked, and on an AP without the radio.
- **The Thread card under Radios has the VLAN,** blank for the management network.

## Consequences

- **Changed, the border router starts again** on its new backbone: its Thread devices are a minute or two in coming back.
- **A bridge that does not filter VLANs cannot,** as with any VLAN of the uplink (0152): the AP says so, and its config is not applied.
- **Where the hub's network has no IPv6 router,** the interface has a link-local address alone, which is what the border router needs: it announces a prefix of its own there.
- **The doors stay where they were:** a hub reaches the border router's API and the Zigbee coordinator at the AP's management address.

## Not done

- **An IPv4 address on the backbone,** for a hub that finds border routers by multicast DNS over IPv4 alone.
- **A Thread network made or given from Aeolus** (0384).

## Checked

- **The renderer and the check,** with the CI's ucode: a backbone on a VLAN the AP is not managed on, with its interface, the VLAN on the uplink and its watch, and the radio's config naming the device; one set to the management's own VLAN, where nothing is made and what was made earlier goes. Each held to another's settings is refused, as are an IPv4 address there, a route out, and the interface on an AP without the radio.
- **On two APs before its release** (OpenWrt 25.12.5 and the lab's C-460): the agent compiles, and seven render cases give the CI's output.
- **On the lab's C-460 through Aeolus, 2026-11-15, after its release (v0.356.0):** `backbone_vlan` 20 set on the AP, the home hub's VLAN.
  - **Applied in half a minute,** as `network` and `iot-radio` together, and ran six seconds later. The AP had its interface on `br-lan.20` with a link-local address and no IPv4 one; its own way out, and its way to the manager, stayed its management's.
  - **The border router started again on it** (`-Bbr-lan.20`), and the radio's firmware made its zone for the device, forwarding to and from Thread alone. The Zigbee daemon, the hub's Zigbee connection, the four Wi-Fi networks and the agent's daemons were untouched.
  - **Then Home Assistant took the border router,** added by its address as before: it made a Thread network on it, and within a minute the AP was that network's leader and its way to the IP network, on channel 15. The interface took an address of the prefix the border router announces on the VLAN, which has no IPv6 router of its own.
- **The switch, not the AP, had kept the VLAN from it:** the AP's port was tagged for it and the switch's own uplink was not. The AP had said "VLAN 20 silent on the uplink" since it was adopted, and said "present" within a minute of the switch's change.

## Not proven

- **A Thread device reached from the hub through it.** None is on the network yet.
