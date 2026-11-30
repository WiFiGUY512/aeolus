# 0357. The switches' ports, by the minute

- Status: Accepted (Griff, 2026-11-13: "do all of these", of choke points past the AP by the switches' own port counters)
- Date: 2026-11-13
- Proposed by: Griff. Written up by Claude
- Refines: 0351 (the wire as a choke point), 0168 (a client's way out, by what the switches say)

## Context

- **0351 sees an AP's own uplink, not past it.** A full link between two switches, or a router's port that cannot keep up, holds every client behind it back, and shows nowhere. 0351 said so: "The switches' own counters would say more; not yet."
- **A switch knows what an AP cannot.** What a port discards of what was to go out is a port that cannot keep up. The AP at the other end of the cable sees only what arrives.
- **The manager already reads the switches** set at a folder (`system.switches`, 0168): Arista's, by eAPI, with a read-only account. It reads them only when someone opens a client's Path, and keeps nothing.
- **The lab's are set at Home:** three switches, one account (2026-11-13).

## Decision

- **The manager asks every switch set its ports, once a minute.** It is the one eAPI request 0168 makes, with `show interfaces` added. Nothing is set on a switch.
  - **Which switches:** those some AP would be read with for a client's Path: the addresses, user and password set together on one node (0168). A switch set at two sites is asked once.
  - **All are asked at once,** each given ten seconds.
- **What a minute came to on a port is kept,** in `switch_minutes`: a row for each Ethernet port that has a link, or lost one.
  - Each row has:
    - its link at the minute's end, its speed and its duplex;
    - the seconds it was counted over;
    - its Mbit/s each way, in being into the switch, and its bytes;
    - its errors;
    - what it discarded of what came in, and of what was to go out;
    - how often its link came or went.
  - **A minute is what the counters moved between two askings.** Askings under 20 seconds or over 10 minutes apart make none, as after the manager or the switch was away.
  - **A port whose counters ran backwards has no minute:** they were cleared, or the switch started again.
  - **Bytes past what the link carries are left out,** the rest of the minute kept, as with an AP's uplink (0351).
  - A VLAN's interface, a port channel, a loopback and the management port are not kept: a port channel's members are.
- **They are kept a week.** A switch has many more ports than an AP.
- **A switch that cannot be read is said in the manager's log** when that begins, with why (it refuses the password, does not answer, has no eAPI), and when it is read again.
- **The ports that matter to Wi-Fi are marked,** each time they are looked at, from what the switch last said and the APs' latest reports. A port is the first of these it is:
  - **an AP's:** an AP of the site says it is plugged in there (its uplink's LLDP, 0064; each port of an uplink of two, 0096), or the switch's own LLDP names an AP there;
  - **the way out:** the switch's default route leaves by it. Behind a VLAN, it is the port its ARP or its MAC table has the router on; a port channel's members;
  - **a switch link:** its LLDP neighbour is another switch the manager reads.
- **What is wrong on a port that matters is an alert,** a warning:
  - `switch-port-full`: it ran at 70% of its link or more on average, either way, in three minutes of the last 15. Not an AP's port: the AP says that of its own uplink, with its busiest five seconds (`uplink-full`, 0351).
  - `switch-port-drops`: it discarded 100 frames or more of what it was to send in the last 15 minutes. This one is the switch's alone to say, an AP's port too.
  - `switch-port-errors`: 10 errors or more in the last 15 minutes.
  - `switch-port-flaps`: its link lost twice or more in the last hour. Not an AP's port.
  - A port that matters to no AP is charted and never alerts: a server's port that runs full is no fault of the Wi-Fi's.
- **A switch not read for five minutes is an alert,** `switch-unread`, with why.
- **A switch's alerts are the Locations node's it is set at,** named by the switch. They are listed under that node and above it, kept in the alert log, and sent where that node's `notify` says. They open the node's Wired › Switches.
- **`GET /v1/switches`** lists the switches read for the APs the caller may view, each with its ports over the last hours; **`GET /v1/switches/port`** is one port's chart, over a week at most.
- **A folder's Wired tab has a Switches part.** Each switch has a compact table:
  - its ports that matter first, then any with something wrong; the rest are a click away;
  - each with what is on it, its link, in and out now and at their busiest against the link, errors, discards and links lost;
  - a port opens its chart over the last day.

## Consequences

- **Each switch gets one read-only request a minute** from the manager, of nine show commands.
- **Only Arista switches are read** (0168). The Ruckus at Lab 2 is not.
- **A switch's own average of a port's load is not used.** It is over five minutes by default; the counters' own movement over the minute is.
- **A minute has no busiest five seconds,** as an AP's uplink has: a port full for ten seconds of a minute shows as its average.
- **Checked:**
  - eapi_test.go:
    - the ports of `show interfaces`: the Ethernet ports alone, in the switch's order, with link, speed, duplex and counters;
    - the ports a default route leaves by: behind a VLAN by ARP, by the MAC table, a port channel's members, a routed port;
    - ReadAll through a TLS server.
  - switches_test.go (conditions): minutes kept once, read by port and time, of one port or all, pruned.
  - alerts/switches_test.go: a way out full and discarding, an AP's port with errors (and not said to be full or flapping), a switch link that lost its link, a port that matters to no AP not judged, the windows' edges, and a switch unread for four minutes and for six.
  - switchports_test.go (api): the list's parts and numbers, the chart, the alerts as the office's and not an AP's, nothing for one who may view no AP there, and an unread switch.
  - The Switches part drawn in the UI harness from a list like the lab's.
  - Against the lab's switches (2026-11-13): two of the three read at once, 15 and 3 ports with links, speeds and rates as they are; the third refused the password, and was said so.
  - switches_test.go (api):
    - no switch asked with none set;
    - each asked once with what is set;
    - a minute's bytes, rates, errors and discards;
    - a link lost, said at the speed it had;
    - counters cleared, no minute;
    - bytes past the link left out;
    - no minute after half an hour away;
    - a switch taken away forgotten.
