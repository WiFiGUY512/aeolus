# 0373. How fast a network's clients go, what class they ride, and how slow a radio speaks

- Status: Accepted (Griff, 2026-11-14: "do the rest", of the gaps a comparison with Arista's CloudVision ranked, after 1, 2, 3, 6 and 9 were built; asked which rest, he said both the proofs still open and the six gaps not yet chosen. This is 4: rate limits, minimum data rates and QoS marking)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0360 (settings no AP applies are not offered: a network's limits were two of them), 0370 (the names the firewall knows a network's Wi-Fi by), 0089 (a radio's generations and 802.11b's rates)

## Context

- **A guest network that one client can fill is the common complaint of a small site.** Aeolus has had `network.*.rate_limit` in its schema since its first days, and no AP acted on it; 0360 stopped offering it.
- **An Aeolus AP is a bridge, with nftables on it already:** a table of the bridge family holds what a network's clients may reach (0370), by names its Wi-Fi interfaces take for the purpose.
- **A radio's slow rates cost the air.** A beacon at 1 or 6 Mbit/s, and a far client served at that, take many times the airtime of the same bytes at 24. OpenWrt has a setting for it, its cell density, which Aeolus did not set.
- **The Wi-Fi's own four queues go by a packet's DSCP.** Nothing in Aeolus set one.

## Decision

### A network's limits

- **`network.<id>.rate_limit.down_kbps` and `up_kbps`: the most each client is sent, and sends.** A client is its MAC. 0, or unset, is no limit.
- **`total_down_kbps` and `total_up_kbps`: the most all the network's clients on one AP together.** It is each AP's own: the APs do not share a count, and a site of four passes four times it.
- **What is over is dropped, not queued,** with a second's worth at the limit let through in a burst, so a page still starts at once. TCP slows to the limit within a second or two.
- **What is sent to all at once, a broadcast, is no one client's,** and counts against the network's total alone.

### A network's class

- **`network.<id>.traffic_class`:** `as-marked`, unless set, or one of three.
  - **`background`:** all of it under everything else on the air, as for guests and devices that only move bulk.
  - **`best-effort`:** every mark cleared, so no client of the network claims a class above the ordinary.
  - **`voice`:** all of it first, for a network of handsets and nothing else.
- **The AP writes the class on every packet of the network, both ways,** as a DSCP (CS1, CS0, EF). To a client, that is the queue the packet waits in on the air. From one, it is what the wire is told; whether the wire heeds it is the wire's.
- **It is a class a whole network rides, not rules by port or application.** A site says what a network is for in a word.

### How an AP holds both

- **One more file of nftables' the agent makes from the rendered Wi-Fi,** `/etc/aeolus/traffic.nft`, a table of the bridge family, `aeolus_traffic`, loaded by the agent as it writes it and by the firewall at each start of its own. The agent's code for reach's file became one mechanism for both, a row a kind.
- **The network's Wi-Fi interfaces take the names 0370 gave.** A key's VLAN interfaces (0082) are the network's clients too, and are held with it.
- **An AP without kmod-nft-bridge refuses such a network,** so that no one takes a limit for held that is not.
- **The AP says whether the table is loaded,** in its state report; where it is not and could not be, the alert `traffic-open`.

### A radio's slowest rate

- **`radio.<band>.min_rate`: 6, OpenWrt's own, 12 or 24 Mbit/s.** The rates under it are not offered to clients, and beacons go at the slowest left.
- **It is OpenWrt's cell density** (2 and 3), which both generations of its Wi-Fi scripts know.
- **Not on a 2.4 GHz radio that still allows 802.11b,** whose rates are all under 12: the manager says so as it is set.

## Consequences

- **Setting a limit or a class restarts the network's Wi-Fi on each AP, once,** as its interfaces take their names; a network with `reach: internet` or a portal has them already. A radio's slowest rate restarts the radio.
- **A limit is per AP and per MAC.** A client that roams starts a fresh count at the next AP; a phone that changes its MAC is another client.
- **A limit is a ceiling, not a share.** Ten clients each under their limit can still fill the air between them; the total is the tool for that.
- **Dropping is cruder than queueing.** Traffic that does not slow down, as some video and most floods, loses what is over; what does, settles a little under the limit.
- **A raised slowest rate shrinks the cell.** A client at the edge that only held on at 6 Mbit/s is no longer served there. That is the purpose in a dense room, and a loss in a house with one AP.
- **The settings reach an AP only through an agent that knows them:** an older agent renders the network without them, the manager's check refuses that, and the AP keeps what it runs.

## Not yet

- **A limit from RADIUS,** a client at a time.
- **A share of the air,** which is the driver's airtime fairness, not a rate.
- **Queueing in place of dropping.**
- **Rules by port or application,** and 802.1p on the wire.
- **A slowest rate a network,** which hostapd keeps a radio.
- **A schedule for a network,** its SSID on by the hour and the day, of the same part of the comparison.

## Checked

- **nftables on the W-318 test unit** (kernel 6.18.60, nftables 1.1.7) takes the file and loads it: a count a MAC with a rate and a burst, a DSCP written on IPv4 and IPv6, a whole network's limit.
- **The agent's render cases:** a guest network held each client and all together and riding background, a network of handsets riding voice, one left alone, and a radio at 12 Mbit/s; and an AP without the module, refused.
- **The manager's check** holds the rendered config to the same.
- **The manager:** the slowest rate against 802.11b, the alert.
- **The agent compiles on a 25.12 AP's ucode.**
- **A real client held to a rate, over the air** (2026-11-14, v0.340.0: a throwaway network on the W-318 test unit's 2.4 GHz radio, the other test AP its client, against the site's speed server):
  - **Each limit held:** set to 5 Mbit/s down and 2 up, it moved 5.0 and 4.8 down, 2.0 and 2.1 up; set to 20 and 10, 19.5 down and 10.0 to 10.3 up; with no limit, some 140 down and 170 up.
  - **A limit changed, or taken away, did not restart the Wi-Fi:** the client stayed on through each.
  - **The class is written both ways:** with `background`, every IPv4 packet to the client and from it carried CS1 after the table, 31,000 of them, and none anything else.
  - **With the network held to the internet alone as well (0370),** both tables were loaded and both held: 7.8 Mbit/s at a limit of 8, the internet reached, its gateway and the manager's host not, the speed server by `reach_also`.
  - **Ended, nothing was left:** the folder, the network and both tables gone.
- **Not measured: which of the air's four queues a packet waits in.** The test APs have no tool that counts them; the mark is what the kernel's Wi-Fi goes by.
