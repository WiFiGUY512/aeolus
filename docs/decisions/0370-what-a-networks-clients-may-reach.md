# 0370. What a network's clients may reach

- Status: Accepted (Griff, 2026-11-14, of the gaps a comparison with Arista's CloudVision ranked: "9 is done with the firewall on each AP, for instance no east-west traffic in the AP". Claude took that as: build 9, the per-network firewall, on the AP's own firewall, and put it after 1, 2 and 3 so he could say otherwise)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0039 (a network's Wi-Fi options), 0054 (the MSS clamp: nftables on the bridge), 0082 (a key's VLAN interfaces)

## Context

- **"Guests reach the internet and nothing local" is the common small-site wish.** Aeolus had client isolation alone (`isolation`), which is hostapd's: it keeps two clients of one BSS apart, and nothing else. A guest still reaches the guest on the AP's other radio, the printer, the NAS, and the router's own pages.
- **An Aeolus AP is a bridge.** A network's Wi-Fi joins a VLAN of the uplink's bridge, or a bridge of its own for a tunnel. There is no router on the AP to put rules on.
- **The AP has nftables on the bridge already:** the MSS clamp is a table of the bridge family (0054), which takes kmod-nft-bridge, a package Aeolus installs on every AP.
- **OpenWrt names a Wi-Fi interface by the order it came up in** (`phy0-ap1`), and the names move when radios or modules do. A rule cannot know a network's interfaces by them.

## Decision

### A network says what its clients reach

- **`network.<id>.reach`:** `all`, unless set, or `internet`.
- **`internet` is the internet and nothing local.** Of what such a client sends:
  - **none goes to another client of the network on the AP,** whatever it is: no east-west traffic in the AP. Across its radios the firewall drops it; on one radio two clients talk inside the Wi-Fi driver, where the bridge's firewall sees nothing, so hostapd keeps them apart there (its client isolation, turned on with this);
  - **none goes to the AP itself;**
  - **it finds its gateway** (ARP, IPv6 neighbour discovery), **and asks for an address** (DHCP, DHCPv6), **a name** (DNS, port 53) **and the time** (NTP), wherever those are served;
  - **nothing else goes to an address that is local:** private, shared (100.64/10), link-local, loopback or multicast on IPv4; unique-local, link-local or multicast on IPv6;
  - **the rest passes:** the internet.
- **`network.<id>.reach_also`: what it reaches besides.** Local addresses or subnets, each with a port where one is enough: `192.168.20.60:tcp/631` for a printer.
- **It is a preset, not a rule list.** A site says what it wants in one word, and names its exceptions. Rules by direction, address and port, each to be got right, are what this stands in for.

### Each AP's own firewall holds it

- **The network's Wi-Fi interfaces take a name of their own,** `aw` and five digits of the network's hash and the radio's number, as `awbe5cdr0`. The firewall knows the network by that name, wherever its radios are and in whatever order they came up. It is short enough for a key's VLAN interfaces on it (0082), which the same rules hold.
- **The agent makes one nftables file, `/etc/aeolus/reach.nft`,** from the rendered Wi-Fi config, as it makes the clamp's: a table of the bridge family, `aeolus_reach`, with a chain a network.
- **The agent loads it as it writes it,** before the Wi-Fi it is for comes up under its new names. **The firewall loads it too** (an include, as the clamp's), at each start and reload of its own.
- **Nothing is kept of a conversation:** each frame is judged by itself. So the wire can send to a guest, and the guest cannot answer.
- **An AP without kmod-nft-bridge refuses the config** of such a network: nothing would hold its clients, and it is not offered open.
- **The AP says whether its table is loaded,** in its state report. Where it is not, and the AP could not load it, that is an alert, `reach-open`: the clients reach everything their network does. The AP tries again at each report.

## Consequences

- **A guest network is one setting.** With the passphrase a network already has, or with none, that is most of what a small site means by guests. A portal for them is its own decision.
- **Setting it restarts the network's Wi-Fi on each AP, once,** as its interfaces take their names. Taking it away restarts it again.
- **Other APs' guests are kept apart on IPv4,** where a guest's address is private, as nearly every site's is. **On IPv6, two guests on two different APs with global addresses reach each other:** each AP sees only a frame for a global address. On one AP they do not. Holding that takes knowing the gateway by its MAC, which is not built.
- **A site whose guests have public IPv4 addresses** is held on each AP alone, for the same reason.
- **A name server or a time server that is local answers guests,** on those ports alone. The gateway's own pages do not.
- **After a flash, until kmod-nft-bridge is back,** the table cannot load. It is back before the network where the AP kept its copies (0248); where it did not, the guests are open until it is, and the alert says so.
- **A key's VLAN interfaces (0082) are held by the firewall** as the network's own are; two clients of one key VLAN on one radio are not known to be kept apart by hostapd's isolation, and are not tried.
- **The settings reach an AP only through an agent that knows them.** An older agent renders the network without them, and the manager's check refuses what it renders, so the AP keeps what it runs until its agent is this one.

## Not yet

- **Guests on different APs kept apart on IPv6,** by letting a guest's frames go to its gateway alone.
- **A limit on how much a network's clients may send** (the comparison's rank 4; `rate_limit` is in the schema and unbuilt, 0360).
- **Rules of a site's own** beyond the exceptions.

## Checked

- **The agent's render tests:** a guest network beside one that reaches everything (the names, what they say they reach besides, the firewall's include, and the file itself); and an AP without kmod-nft-bridge, which refuses.
- **The manager's check** holds the rendered config to the same, and its tests pass what the agent renders.
- **The file itself, on the W-318 test unit** (kernel 6.18.60, nftables 1.1.7), 2026-11-14: nftables takes it; and in namespaces of the trial's own, with two guests on two interfaces named as a network's are, a gateway, local hosts and the internet beyond a wire, sixteen things were tried with nothing loaded and with the table loaded. Loaded: a guest reaches neither the other guest (IPv4, nor IPv6 at a global address), nor the AP, nor the gateway's own address or web page, nor a local host, nor another private subnet, nor a unique-local IPv6 address; it reaches the internet on IPv4 and IPv6, a name server on the gateway, and each of the three exceptions, the printer on its one port and not on another; and the wire's ping of a guest gets no answer. Unloaded, all of them pass.
- **The agent compiles on a 25.12 AP's ucode,** with the renderer beside it.
- **A real client over the air,** 2026-11-14, v0.337.0: a throwaway network on the W-318 test unit, and the other test AP's 2.4 GHz radio joined to it as a station (-49 dBm). With `reach: internet` it got its address, a name from its own name server and from one out there, and the internet by ping, port 80 and port 443; and no answer from its gateway (ping, web page), a host on its own subnet, the manager's host, another subnet's gateway, or the AP it was on (ping, SSH). With the setting off, the same client reached every one of them.
- **Found by that trial's planning, not by the namespaces: two clients on one radio.** They talk inside the Wi-Fi driver and never cross the bridge. v0.337.0 left that open unless the network had client isolation on as well; v0.337.1 turns hostapd's on with `reach: internet`, and the manager's check holds the rendered config to it.
- **Not proven: two real clients on one radio kept apart.** The test APs give one station a radio. hostapd's client isolation is what holds them, long established; the rendered config and hostapd's own are checked for it.
