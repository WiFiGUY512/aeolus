# 0488. An AP answers for its own name

- Status: Proposed
- Date: 2027-01-01
- Proposed by: a tester, who wants to reach each AP by name, as arista1.local, and put umdns on them for it. Written up by Claude
- Refines: 0076, 0476 (an AP's hostname), 0151 (the manager as aeolus.local)

## Context

- **Nothing on an AP answers for its name.** It is reached by address, or by a name someone put in DNS.
- **umdns does it, and costs more than it gives.** It is a package matched to the image: on the tester's APs it brought in another build of libubus, which Aeolus then warned of (0317).
- **Passing other devices' names between VLANs is another thing,** and was not what was asked for.

## Decision

- **Each AP answers multicast DNS for its hostname under `.local`,** with its IPv4 address. `aeolus-mdns` is a small daemon of the agent's own, and needs no package the agent does not already use.
- **On the network the AP is managed on, and on no other.** It listens on that one device, so a client or guest network, or an internet gateway's provider, hears nothing of it. Only an asker on that same network is answered.
- **Only when asked.** It announces nothing.
- **Asked for anything else of its name, it says there is none.** A computer asks for an IPv6 address beside the IPv4 one, and may wait for an answer that does not come.
- **The name follows the hostname.** A renamed or readdressed AP answers as it now is within 15 seconds.
- **No AP answers as `aeolus.local`,** whatever its hostname: APs that look for a manager believe who answers to that.
- **Where umdns answers on the same network, the name is left to it.**
- **`system.mdns`, on unless set off,** for a folder or an AP: under Settings, More settings, Agent: "mDNS for its hostname". On, the AP's config is as it was, so an agent update changes no config.

## Consequences

- **Whoever asks has to be on the APs' management network.** Multicast DNS does not cross a router.
- **Two APs with one hostname on one network both answer.** Neither looks first whether the name is taken.
- **A firewall on the AP that turns away what comes from its management network turns this away too.**
- **avahi is not looked for.** With it on an AP both answer, with the same address.

## Checked

- **`agent/test/mdns.uc`:** the name made, who is answered, and each question and answer byte for byte; `TestOwnNameIsAnsweredUnlessSetOff`; the render case `mdns-off`.
- **The daemon on Linux, between two virtual networks,** with OpenWrt's own services stood in for:
  - It answered plain and multicast askers, and the finder of 0151.
  - It said nothing on the other network, nor to another name.
  - It took up a new name, a new address and a device made again.
  - It left the name to umdns, and stopped when turned off.
- **Not checked:** a real AP, or a Windows, Apple or Android device asking one.
