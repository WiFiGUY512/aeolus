# 0470. An AP that is the internet gateway

- Status: Accepted (Griff, 2026-12-24: "yes internet only at first", and "start building now", so before the end of 0446's stabilization). Steps 1 and 2 are built, for connections on ports: see As built
- Date: 2026-12-24
- Proposed by: Griff, for a 5G router (Inseego FX4200) that is the way to the internet, the uplink of the rest of the network, and an AP where it stands. Written up by Claude
- Builds on: 0053 and 0284 (an AP's tabs), 0202 (one save a page), 0351 (the uplink), 0442 (a site's own network settings)

## Context

Aeolus manages APs that hang off someone else's router. An AP's uplink leads towards the internet, the agent keeps it, and nothing of a WAN, of addresses or of failover is set anywhere.

A router with a modem breaks that. It is an AP like any other for the rooms around it, but its internet comes in by its modem or a WAN port, and its cable leads down, to the switch and the other APs. People also have more than one way out: cellular with Starlink behind it, or fiber, then Starlink, then cellular.

## Decision

### 1. A job an AP has, not a new kind of thing

- **"Internet gateway" is a job given to an AP.** It stays in the tree where it stands, and its Radios, Networks, Clients and other tabs are as they are on every AP.
- An AP with the job gains one tab, **Internet**, and a chip beside its name. Its Wired tab is called **Interfaces**. No other AP's page changes.
- An AP with a modem is asked about when it is adopted: "Is this your internet connection?" Any other AP can be given the job from its ⋯ menu. Nothing is taken on without a yes.

### 2. Connections, in the order they are used

- **A gateway has a list of internet connections, used from the top down.** Any interface may be any of them: the modem, or any port that is not the cable to the network. None is special, so the primary may be fiber and the modem its last backup.
- They are called **Primary connection, Backup connection, Second backup** and so on, by place. Each says what it is for on mouseover, from the names above it: "In case Cellular goes down", "In case Fiber and Starlink both go down".
- The person names each one. The list has no set length; its limit is the interfaces there are.
- **What a connection asks for depends on its interface**, from a table with a row a kind:
  - A port: how the provider gives an address (automatic, PPPoE, fixed).
  - A modem: the APN, empty for the SIM's own; whether it may roam; a monthly data limit that warns and cuts nothing.
- Moving a connection up or down is the whole of changing which is the primary.
- One connection carries everything at a time. **Sharing traffic over several (load balancing) is not in this.** The list and its order would stay as they are, with a share added to each connection, so nothing here is in its way.

### 3. When it moves, and when it goes back

- **A connection is down when it cannot reach the internet**, not only when its link is. A Starlink dish with no sky, or a modem with signal and no data, both have a link.
- Proposed: checked every 5 seconds, down after three failures in a row, so about 15 seconds. What it checks against is more than one address and can be changed, so no one outside service decides it.
- Backups are checked too, less often, so one that has failed is known before it is needed. On a metered connection the checks are kept small and count towards its limit.
- It goes back to a better connection once that has worked for 5 minutes, or 30, or only when told: a connection that comes and goes must not take the network with it.
- **The gateway does this itself.** The manager may be off or out of reach. The manager is told, shows it, and raises an alert for a move and for a backup that has failed.
- Calls and downloads in progress start again after a move. The page says so.

### 4. Who runs each network

- **Each network says who runs it: another router, or this gateway.** It starts as another router, so giving an AP the job changes nothing for the networks there are.
- Run by this gateway, a network has its address there, whether it gives out addresses (DHCP), and what it can reach: the internet only, the other networks too, or nothing outside itself.
- These are the gateway's, not the network's: a second site has other addresses and the same networks. Names, keys and VLANs stay in Networks.
- Where another router serves a network already, taking it over says to turn that off first.

### 5. Where it shows

- **Overview and Internet begin with the way out, a step a cell:** Internet, Connection, Backup, This gateway, Your network. The step that is broken is red.
- **Interfaces lists every way in and out, the modem first,** beside the ports: its link or signal, and what it is used for. A free one can be given to the internet from there.
- On a gateway, "uplink" is not said: its cable is "Your network".

### 6. What keeps it safe

- **A change to the internet is tried, and undone by the gateway itself** if no connection works within 90 seconds, as the agent does now where it cannot reach the manager. If none worked before the change, a working internet is not asked for; reaching the manager still is.
- The cable to the network cannot be given to a connection.
- A port given to the internet leaves the network's bridge first. If the network's own DHCP server answers on it, it is not used, and the page says the cable goes back into the network.
- A connection whose addresses overlap a network's is refused, and says which. Starlink's and many carriers' boxes use 192.168.1.x.
- Nothing is let in from the internet. The gateway's own pages and SSH do not answer there.
- The PPPoE password and a SIM's PIN are sealed, as every secret is. The SIM's and modem's numbers are shown to admins alone.
- The largest packet each connection carries is worked out and kept to: cellular often carries less than 1500 bytes.

## What it needs

- **In the agent:** the job, a renderer for `network`, `firewall` and `dhcp` on a gateway, the checks and the move, the modem's state in the report. "Uplink" is now two things, the way to the internet and the cable to the network: every use of it has to be looked at, the undo and the bridge's VLANs first.
- **In OpenWrt:** the modem as an interface. This is not Aeolus's to work around (a fault there is reported to the port).
- **To be chosen by trying it:** route metrics with the agent's own checks, or mwan3. The first is less to install; the second already does load balancing.

## Not in this

- Load balancing; one network kept to one connection.
- Letting things in from the internet (port forwarding), VPNs, traffic shaping, a person's own firewall rules.
- Wi-Fi as an internet connection (joining someone else's network). It would be one more kind of interface in the table.
- Two gateways that stand in for each other.

## In order

The network this was asked for starts with the internet only: its router and its DHCP server go on as they are, so step 3 is not needed there first.

1. The job, and one connection on a port, with the undo, on a bench AP with a WAN port. It needs no modem.
2. A backup on a second port, the checks and the move.
3. Networks run by the gateway.
4. The modem, once the FX4200 or another router with one runs OpenWrt with it as an interface.

## Open

- The FX4200 runs OpenWrt, its modem started, but no SIM has registered on it: cellular data there is unproven, and OpenWrt has no interface for that modem yet. Its Wi-Fi is not netifd's either, so the agent has not been tried on it.
- Carriers that give IPv6 alone (464XLAT). A modem may translate by itself; this is not known of the FX4200's.
- The 15 seconds, the 5 minutes and the 90 seconds are proposals. They work as set (Measured, below); whether they suit a real provider is not known yet.

## As built (steps 1 and 2)

- **Plain route metrics with the agent's own watcher, not mwan3:** nothing more to install. `aeolus-gateway`, a daemon apart from the agent, looks every 5 seconds at the connection in use and every 30 at the others, by pinging two of the check addresses over each. Three misses in a row are down.
- **A connection's port leaves every bridge and VLAN** and has a firewall zone of its own, which lets nothing in and hides the network behind the connection's address. Without a firewall that is on, the AP refuses the job.
- **The network's own router keeps its work.** The gateway keeps its address there, and sends the private ranges (10/8, 172.16/12, 192.168/16) back to that router, so replies reach networks it does not know itself. The router's route to the internet is set by the person: the page says which address.
- **An address that overlaps the network's is let go of**, and asked for again every ten minutes, or at once when its cable is taken out and put back. This is also what a cable plugged back into the network looks like.
- **The undo:** the agent waits for the manager as before, and, where a connection worked before the change, for one to work after it.
- **The AP keeps a name like any other, and has a gate beside it** wherever it is listed: a closed gate, green while the internet works, red and crossed while it does not, grey while that is not known (Griff, 2026-12-24: "a regular name, but have a moniker, like a gate emblem next to it that is green or red for working or not", and of a first one that stood open: "lets use a closed gate"). It takes the place of a chip that said Internet gateway.
- What the AP's own config had that the job sets aside, as a stock `wan` interface, is kept and put back when the job is taken away. The ports go back as spare ports, on nothing.
- Every AP says whether its firewall is on, whether it can use PPPoE and which ports are free, so the manager says what is missing before a change is sent.
- Four alerts: no internet (critical), on a backup, a connection down, and the watcher not running.
- A site cannot give the job, only an AP: its connections are its own ports.
- Reverting an AP to its site leaves its gateway settings: they have no site to come from.

### Measured

On a virtual router with stock OpenWrt 25.12.5 (x86, 2026-12-24), between a network with its own router and three simulated providers. Not yet on an AP with radios, nor with a real provider.

- The provider stops working, its link up: a client was offline 12 s. The cable pulled: under a quarter of a second. Both cables pulled and one put back: back within half a second of it. One UDP flow followed every move.
- The primary and the backup pulled at once: 5 s to the third.
- A reboot with the manager off: a client online again in 21 s.
- An update of the agent: not one request lost.
- From a provider's side, nothing answered: ping, SSH, DNS, the web pages, nor anything in the network when routed to it.
- A change that left no internet was undone after 93 s, and one during which the manager could not be reached after 96 s. The network and firewall config came back the same, as they did when the job was taken away.
- DHCP, a fixed address and PPPoE with a sign-in each worked, and large transfers over PPPoE.

Two faults it found, both mended: a connection let go of for its addresses was never tried again, as letting go turns its port off; and the agent rendered its config again at each look, as it compared its place on the network with another form of it.

### The modem (step 4, begun 2026-12-24)

- **A connection may be a modem:** `how: cellular`, with `port` naming the modem, and an APN and a SIM PIN only where they are needed. It takes any place in the order.
- **OpenWrt's own protocol for the modem does the work.** The agent has a table of them, a row a kind. The first is `qmi`, for USB modems. A modem whose protocol is not installed is not offered.
- **The FX4200's is the second row,** `qrtr`, the protocol its port has for the modem in the router's own chip. That belongs to the port: it brings the session up, and gives netifd the address, the route and the MTU. It has not carried data yet: that waits for a SIM that registers.
- **The page says why a modem has no service** in plain words, from what OpenWrt says: no SIM, a wrong PIN, no carrier, no internet from the carrier. A protocol that has a sentence of its own, as `qrtr` does (netifd keeps it as the error's data), is quoted instead: it knows this SIM, this place and what the carrier answered. While the modem starts, the page says what it waits for and for how long at most; once it failed, when it is tried again.
- **A PIN is never tried twice by Aeolus,** as a few wrong ones lock the SIM. OpenWrt gives up on a modem that failed, and does not start it again even with its settings changed, so the watcher does: 20 seconds after they change, or every 10 minutes. After a refused PIN, only another PIN counts as a change.
- Not there yet: keeping a modem off other carriers' networks (OpenWrt's `qmi` cannot), the monthly data limit, and signal and carrier on the page. Each comes with something that applies it.

Not built: networks run by the gateway, and the question at adoption. IPv6 is not carried over these connections yet.
