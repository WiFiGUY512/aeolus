# 0378. The hosts on an AP's own ports

- Status: Accepted (Griff, 2026-11-14: "do the rest", of the gaps a comparison with Arista's CloudVision ranked. This is the first half of 8: wired hosts on AP ports. Sign-in on those ports is its second half, and is not here)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0053 (Ethernet ports), 0058 (tunnel ports), 0066 (the Clients tab, which left "clients on wired ports" for later), 0068 (the DHCP the manager is relayed), 0153 (a name a person gives a client), 0290 (a report taken as much as it can be)

## Context

- **A device plugged into an AP's spare port is as much the AP's client as one on its radio.** A camera on a wall plate, a printer under a desk, a television behind an AP. Aeolus set the port's VLAN (0053), and said whether it had a link and at what speed. It did not say what was on it.
- **The relayed DHCP (0068) knows wired devices a subnet at a time,** where a relay copies their requests to the manager. It does not know which AP, or which port.
- **The bridge a port is in already knows.** It learns each host's MAC, and VLAN, from the frames the host sends, and forgets it five minutes after the last. Where an AP's ports are a switch's, the switch learns, and the kernel reads its table.
- **ucode's rtnl reads both,** on OpenWrt 25.12 and on the snapshot the Arista port is built on. OpenWrt installs it with its Wi-Fi scripts.

## Decision

### The AP says who is on its ports

- **Every poll, the agent reads what the bridges have learned on its Ethernet ports that are not its uplink:** the ports of the uplink's bridge, and its tunnel ports (0058). Not its Wi-Fi interfaces, whose clients are reported as they are.
- **A port is an Ethernet one.** Not a device Aeolus made, as a tunnel carried into the uplink's bridge is (0335); nor a tunnel or a Wi-Fi interface the AP's own config put in a bridge, by what the kernel says the device is. What a tunnel has learned is at its far end.
- **It is asked only where such a port has a link.** Most APs have one port, their uplink, and ask nothing.
- **A host is one MAC on one VLAN.** The VLAN is 0 where the port's bridge has none, as a tunnel port's.
- **A host is listed for 15 minutes after it was last heard,** while its port's link is up: a printer asleep is still plugged in, and the bridge alone would have it come and go every five minutes. A port whose link goes down loses its hosts at once.
- **A switch's own table says no time.** A host it has is heard now, for as long as the switch has it.
- **A host on two ports, as while it is moved, is where it was heard last.**
- **64 hosts of a port are listed, the latest heard first,** and 256 of an AP: a port with a switch behind it has as many as the switch has.
- **The state report gains `wired`:** each host's `port`, `mac`, `vlan` and `ago`, the seconds since it was last heard. An agent that looks says the list, empty where no host is there. One without ucode's rtnl, or older, says nothing.
- **A host that comes, goes or moves is news,** and a report goes at the next poll, as for a Wi-Fi client: on a port with 8 hosts or fewer. The comings and goings behind a switch wait for the next report, or the AP would report every minute.

### The manager keeps them, and says who each is

- **Each host is kept by its AP, MAC and VLAN:** the port it was last heard on there, when it was first and last heard, and whether its AP's latest report lists it. A host its AP lists no more is no longer there. A report without the list changes nothing.
- **They are forgotten with the clients' attempts,** by when each was last heard.
- **What is kept of a port the AP no longer says it has goes with the port,** and a host a report lists on what is none of its ports is left out.
- **`GET /v1/wired` lists them,** those there now first and then the latest heard, below a Locations node, found by part of a MAC, a name or an address, or by a port's name. A host is there now where its AP's latest report lists it and the AP has reported in the last 15 minutes.
- **Who it is, from what else is known of its MAC:**
  - the name a person gave it (0153). A wired host is named as a Wi-Fi client is, by who has the clients right on an AP it is on;
  - its host name and address, as the DHCP the manager is relayed heard them (0068), else as it had them as a Wi-Fi client;
  - its maker, and a guess at what it is (0067);
  - that it is another of Aeolus's APs, plugged into this one;
  - that it was a Wi-Fi client of an AP in the last ten minutes: it is then behind another AP on that port, or a device with both.
- **One of a report's hosts the manager cannot read is left out, and the rest kept** (0290).

### Where it is shown

- **Clients gains a third list, On AP ports,** beside On now and Everyone seen: the host, its AP, port and VLAN, its address, when it was heard, and when first. Rename is there.
- **Interfaces, on an AP's page:** a port's jack says how many hosts are on it, and the port's panel lists them.
- **The MCP adapter gains `list_wired`.**

## Consequences

- **No AP's config changes.** The agent reads, and reports.
- **Manager before agents,** as whenever the report gains a field: an older manager refuses a report with `wired`. The release does them in that order.
- **A host that sends nothing for 15 minutes is listed as gone until it speaks,** where the bridge does the learning. Its port's link says it is still plugged in.
- **A host behind another AP or a switch on a port is a host on that port.** The list says where it is one of the APs, or a Wi-Fi client; it does not say which of a switch's ports.
- **An address is known only where the manager is relayed the subnet's DHCP, or the device was once on Wi-Fi.** A camera with a fixed address on a subnet no relay copies has a MAC, a maker and a port.
- **Nothing here stops a host.** A port is turned off as before (`ports.<name>.enabled`).

## What the first release showed

- **v0.346.0, 2026-11-14:** all nine of the lab's APs took the agent within two minutes. Eight have no port but their uplink with a link, asked the kernel nothing, and said an empty list.
- **The ninth, a WAC104, listed the camera on its spare port,** from its switch's table, with its maker and the guess "camera".
- **It also listed, as on a port, the far end of a tunnel carried into its bridge (0335):** the agent had taken the tunnel's device, which is in the uplink's bridge, for one of the AP's ports. So had the state report's list of ports since 0335, where it was drawn as a jack.
- **Fixed in v0.346.1:** such a tunnel is no port, in the report's ports or here; a device is looked on by what it is and not only where it is; and the manager lets go what it kept of a port that is gone.

## Not yet

- **Sign-in on a port:** 802.1X, or by MAC, against a RADIUS server, and a VLAN from the server. It is the second half of the gap. It needs hostapd's wired driver in the APs' build, and a wired device on a bench AP to prove it.
- **DHCP read on the ports themselves,** as the prober reads it on Wi-Fi (0067), for a host's name and what it is where no relay copies its subnet.
- **A wired host's traffic,** and its port's counters.
- **A notice of a new host on a port.**
- **The header's Find** finds a wired host by a name a person gave it, and not yet by its MAC.

## Checked

- **The agent's module, with the CI's ucode and on OpenWrt 25.12's (musl), to the same output:** the bridges' own addresses, group addresses, entries set by hand and Wi-Fi clients left out; a quiet host remembered until 15 minutes and then let go; a port unplugged; a host that moved, and an older entry that does not move it back; one MAC on two VLANs; a switch's own entries, beside the bridge's of the same host; 74 hosts behind a port, 64 listed; and what is news.
- **The agent compiles on OpenWrt 25.12.5.**
- **rtnl's answer, read on real APs:** a bridge's learned entries with their VLAN and time on a W-318 (snapshot) and an R7800 (25.12.5); and on a WAC104 (25.12.6), whose ports are a switch's, a camera on a spare port, which only the switch's table had.
- **The manager:** a report's hosts kept and listed, the latest first; one that cannot be read left out; a host moved, gone, and back; a report without the list; an empty list; an AP silent for 20 minutes; a host that is on Wi-Fi too, and one that is another AP; named by who may, found by name, MAC and port; more than 256 refused; a store from before gains the table.
