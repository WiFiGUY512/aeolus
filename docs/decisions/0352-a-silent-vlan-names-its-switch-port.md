# 0352. A silent VLAN names its switch port

- Status: Accepted (Griff, 2026-11-13: "do all of these", of a flag for a VLAN an AP needs that its switch port does not carry)
- Date: 2026-11-13
- Proposed by: Griff. Written up by Claude
- Refines: 0064 (VLAN detection)

## Context

- **Griff asked for a flag when an AP's switch port lacks a VLAN its networks need.** 0064 already raises one: each AP's prober watches the VLANs its networks use on its uplink, and `vlan-silent` says a VLAN nothing arrives on.
- **It said where only as "the switch port".** The C200 came back on the Ruckus ICX8200 "Lab 2", port 1/1/1, after the radio-lab move. Its wired test on VLAN 20 failed at DHCP, and its alert said "VLAN 20 is silent on the uplink: the switch port may not carry it" (2026-11-12). Which switch and port, a person had to look up.
- **The AP already hears the switch say both,** by LLDP (0064): `uplink_neighbor` in its state report has the switch's name, the port, and, where the switch sends them, the VLANs it puts on that port.

## Decision

- **`vlan-silent` names the switch and the port,** from the report's `uplink_neighbor`: "VLAN 20 is silent on the uplink: nothing on it reaches the AP, so Lab 2's port 2.5GigabitEthernet1/1/1 may not carry it".
  - **The port by its name,** as an Arista's `Ethernet17`. **By its description where its name is a MAC,** as a Ruckus ICX names each port by the switch's own MAC, and says `2.5GigabitEthernet1/1/1` in the description.
  - **The switch by its system name,** else its chassis ID.
  - **Where the switch says which VLANs that port carries** and the silent one is not among them, it says so too: "the switch says that port carries VLANs 1 and 50".
  - **With no LLDP heard,** it says what it said before.
- Its key, severity and short words are unchanged, so an alert already open stays open.

## Consequences

- **A person reads the switch and port off the alert,** and goes to that port's config.
- **Only what LLDP says is named.** A switch that sends no LLDP, or an AP whose LLDP is off, gets the old words.
- **Checked:** alerts_test.go: an Arista port by name, a Ruckus port by description, the VLANs a switch says, one that says it carries the VLAN, a switch without a name, and none heard.
