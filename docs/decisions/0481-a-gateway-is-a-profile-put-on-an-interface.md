# 0481. A gateway is a profile, put on an interface

- Status: Accepted (Griff, 2026-12-30, "Build it")
- Date: 2026-12-30
- Proposed by: Griff: "being the gateway just means its the gateway of last resort, the exit so to speak. and then the interface it is on", "maybe we should have a profile designated 'gateway' and then apply it to a port. then in that gateway profile we can add dhcp/dns/ntp/etc that the gateway tends to provide (but not necessarily)", "it should go Gateway services>gateway>interface. if its selected on any interface all the others go grey", and "we might split them up later but for now lets keep this simple, if they choose to have another dhcp/dns server then they can turn it off in the gateway services". Written up by Claude
- Refines: 0470 (an AP that is the internet gateway), 0085 (what a template may set)

## Context

- **0470 built the way out** (connections in order, checks, failover, the undo) as settings of one AP. Nothing of it can be kept once and used on many.
- **It planned DHCP as part of a network "run by this gateway".** The exit and the services a gateway tends to give are two things: either may be there without the other.
- **Two cases have to work.** 30 networks, each with an FX4200 as its gateway and an AP. And 30 FX4200s as the APs of one network, one of them its gateway, the modems of the rest off.

## Decision

### Three layers

1. **Gateway services:** DHCP, DNS, NTP. Each is on in a new Gateway profile, and is turned off there by someone who has another server for it.
2. **The gateway:** the way out. How it gets its address, and what it's checked against. It holds the services.
3. **The interface:** a port or a modem the gateway is put on.

The first two are one thing to a person, a **Gateway profile**, kept with the other profiles. They may be split up later. The third is set on the AP, or in its template.

### One gateway an AP

- **Each port and modem that can be a way out has one choice:** a Gateway profile, Backup, Off, or not set. Not set, Aeolus leaves it as it found it, so adopting an AP never cuts off a connection in use.
- **With a gateway on one interface, Gateway is grey on all the others,** and says which has it. Backup and Off stay open to them: a second way out is a backup of the gateway, in the order the person gives (0470).
- **To move the gateway,** it's taken off the one and put on the other in one change.
- **An AP whose site already has a gateway elsewhere** is warned before it's given one. It isn't refused: a site may hold more than one network.

### Services belong to the gateway, not to the interface

- They carry on when the gateway moves to another interface, and while a backup is in use.
- **They answer on inside networks alone.** They serve every network the gateway has an address on; choosing among them can come later. None ever answers on a way out: a DHCP server there would answer the provider's other customers.
- **Before DHCP starts on a network,** the gateway looks for another DHCP server there. If one answers, it doesn't start, and the page says which, and that DHCP can be turned off in the profile. So the default is safe on a network that has a server.

### Templates

- **A template may set what an interface is:** the modem to a Gateway profile, or off. An AP's own setting comes before it.

| | Template | The AP's own |
|---|---|---|
| 30 networks, each with its gateway | Modem: Gateway profile | nothing |
| One network of 30 APs, one gateway | Modem: off | on that one, Modem: Gateway profile |

### What stays out of the profile

- **A SIM's PIN and a PPPoE sign-in:** each is one line's, so the AP's own.
- **Address ranges** are in the profile, and a site may have its own over them (0442).
- **The order of the backups** is the AP's.

## In order

1. The profile with the way out alone, and the choice on each interface. A gateway set up under 0470 becomes a profile and an interface that has it, with nothing sent to its AP that changes what it does: its services are off, as it gives none today.
2. The choice in templates, with a modem's Off.
3. DHCP, then DNS, then NTP.

Each step is tried in the virtual router lab first. The FX4200 that carries the house isn't used for it.

## Built: step 1 (2026-12-30)

- **`gateways.<id>`** is a profile, in Locations, made at the Org: name, how the address is given, APN, when to return from a backup, and what it's checked against. A site or an AP may set any of these its own way.
- **`exits.<port>`** says what a port or modem is: `use` (`gateway`, `backup`, `none`), its `profile`, a backup's place, and what is one line's own (PIN, sign-in, fixed address). It's set on an AP or in a template, never on a site. A template can't set what is one line's own.
- **The manager works out the `gateway` of 0470 from them,** so the agent is unchanged, and so are its checks, failover and undo.
- **Gateways of 0470 are moved when the manager starts,** each only where its AP would be sent the very same after. The manager may make those changes in its own name and no others of the kind.
- **Tried in the virtual router lab:** the move under a gateway in use (no request missed, no interface restarted), a cable pulled and put back, the gateway moved to another port, and both cases of the table.
- **Off means it isn't a way out.** It didn't switch the modem's radio off until step 2.

## Built: the choice in templates, of step 2 (2026-12-30)

- **A template's page has its interfaces:** each port and modem its APs say they have, how many have it, and the same choice as an AP's. With the gateway on one, it is grey on the rest.
- **Moving it is one change:** a batch (0203) may hold a template's sets and unsets.
- **Where more than one AP of a site would be a gateway** the preview warns, as it does on an AP.
- **An AP without the port** is named in the preview, and keeps what it runs.

## Built: a modem's Off, of step 2

- **OpenWrt turns the modem off; the manager only says so** (Griff, 2026-12-30: "it seems like openwrt should be the one to turn the modem off, while the manager tells it to"). The agent speaks to no modem.
- **OpenWrt's setting is its own config, `modem`:** a section with `ifname` and `disabled`, which its `modem-power` service goes by, with Aeolus or without. That package is the OpenWrt port's. It puts the modem in its low-power mode (the radio off, the modem still answering), holds it there through restarts, and has an interface over it refused with `MODEM_DISABLED`.
- **The manager sends an AP the names that are Off (`exits_off`),** and the agent writes a section, `aeolus_<name>`, for each that is a modem of the AP's. Off no longer, the section goes, and OpenWrt turns the radio on.
- **The AP reports what the modem says,** not what was asked: off, failed and why, or not there.
- **On an AP without the package,** Off means only that the modem isn't used for the internet, and the page says so.

## Open

- Whether an inside network that a gateway serves needs its address set per site from the start, or only where two sites are linked.
