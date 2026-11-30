# 0382. A LAN port left out of the bridge, brought in

- Status: Accepted (built under Griff's "Both" of 2026-11-14, as the first step of gap 8's second half, sign-in on an AP's wired ports: the test AP's LAN ports could not be set at all)
- Date: 2026-11-15
- Proposed by: Claude, on the word of the session that ports OpenWrt to the Arista APs
- Refines: 0053 (Ethernet ports), 0093 (ports drawn as jacks)

## Context

- **Aeolus sets a port only where it is in the bridge the AP's uplink is in** (0053), and never took a port into that bridge. A setting for a port that is not there is for an AP that has no such port, and nothing is done.
- **An AP may have LAN ports its config has on nothing.** The lab's Arista W-318, a wall-plate AP with three LAN ports, has only its uplink in its bridge:
  - its board says all four are LAN ports (`/etc/board.json`);
  - an older image left the three out on purpose, so that a cable from one of them back to the uplink's switch made no loop;
  - a sysupgrade keeps the config, so the unit still has that layout on an image whose default has them in.
- **Such a port is down, and nothing sets it.** Aeolus did not list it, so the Wired tab did not show the AP had it, and the hosts on an AP's ports (0378) could not see what was plugged into it.

## Decision

- **A spare port is one the board has as a LAN port that the AP's network config has on nothing:** in no bridge, under no interface, with no VLAN or other device made on it. It is not the uplink, and it is there as a device. A section that only turns the port off or sets its speed puts it to no use, and it is still spare.
- **The agent says its spare ports** in each state report, after the ports in use, each marked `spare`; sixteen at the most.
- **A setting that gives a spare port a mode brings it in.**
  - `native`, `access` or `trunk`: it joins the uplink's bridge, with the VLANs its mode says, as any port of that bridge is set (0053, 0335).
  - `tunnel`: it goes on its tunnels' bridges (0058).
  - With no mode set, it stays out. Turning it off or setting its speed alone takes it nowhere.
- **Once in, it is a port like any other.** A setting left unset leaves it where it is, as 0053 has it: Aeolus does not take it out again.
- **Only what the board calls a LAN port.** A WAN port, or any device the board does not list, is never brought in by this.
- **The Wired tab draws it** with the others, as spare, and says what a mode does and what to look out for.

## Consequences

- **0053's "Aeolus never adds a port to the bridge" has one exception:** a port the board itself counts as LAN, that nothing else uses, when a person sets it.
- **A loop is possible.** A cable from the port back to the switch the uplink is on loops, unless spanning tree runs on the AP's bridge (`uplink.stp`, 0095). The port's details say so. Nothing is refused for it: a fresh OpenWrt has its LAN ports in the bridge the same way.
- **The render check needs nothing new.** It judges a port that is in the bridge of what the AP rendered. An agent from before this renders nothing for a spare port, and the check has nothing to judge.
- **Manager before agents:** the report's ports gain a field. A manager from before this leaves such a port out of the report and says so (0290).
- **A helper on the unit that edits the same config must not also be used.** The W-318's image has one for its LAN ports. Two hands on one port undo each other.

## Not done

- **Taking a port out again** when its settings are unset.
- **A port outside the board's LAN list,** such as a WAN port a person wants bridged.

## Checked

- **The agent's module** (`aeolus.ports`), with the CI's ucode and on three real APs, to the same output: a W-318 as it is, with one port brought in, with a VLAN made on one, with an interface on one; a port turned off by a section of its own; a C-200, whose one port is its uplink; an R7800 with a port on a tunnel; a port that is not there; a board that names its ports in a line; names that are none; forty ports.
- **On the real files of three APs, 2026-11-15:** the W-318 has lan1, lan2 and lan3 spare; the C-200 and the R7800 have none. The agent compiles on OpenWrt 25.12.5 and on the port's builds.
- **The renderer and the render check** (`spare-port`): a spare port set native joins the bridge untagged in the uplink's untagged VLAN; one set access joins on its VLAN, which the uplink then carries tagged; one nothing sets stays out; one that is neither in the bridge nor spare is not on the AP.
- **The Wired tab, in the UI's harness:** the spare port drawn as spare, and its details.
- **On the lab's W-318, 2026-11-15, after its release:** it reported lan1, lan2 and lan3 spare. lan2 and lan3, set native on that AP alone, joined its bridge, untagged in the uplink's VLAN, and came up; lan1, which nothing set, stayed spare. The AP kept its address, its networks and its daemons.
