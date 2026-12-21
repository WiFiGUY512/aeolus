# 0455. The address APs are told to use

- Status: Accepted (Griff, 2026-12-17: "build the advertised address setting now", an exception to the stabilization of 0446)
- Date: 2026-12-17
- Proposed by: Claude, from a question about running the manager behind NAT and in Kubernetes. Written up by Claude
- Refines: 0083 (installing from the manager), 0151 (an AP finds its manager), 0375 (the manager's certificate, renewed)

## Context

Every call between an AP and the manager is the AP's (0007). It polls, it holds a line open (0145), and the web terminal rides on those calls (0198). The manager never connects to an AP. So it can sit behind NAT, a load balancer or a Kubernetes service, as long as every AP reaches one address of it.

The AP keeps that address in `aeolus.agent.url`. It gets it from the installer it runs (0083), which names the address the AP fetched the installer at. Behind a translation, two things go wrong:

1. **The fetch address may not be one to keep.** The finder (0151) finds the manager by name on the LAN, a person may paste a line built on another network, and in a cluster the manager cannot know which outside address is its own.
2. **The agent checks the certificate by name.** On a lab AP, a call to the manager's address that its certificate names answered 200. The same address written as one 32-bit number, which the certificate does not name, failed TLS. An address the certificate does not hold is no address at all to an AP.

## Decision

- **The setting:** `aeolus serve -advertise <host[:port]>`, or `AEOLUS_ADVERTISE` in serve.env. It is a DNS name or an IP address, with a port or without (8443). It is checked as the manager starts: no scheme, no path, nothing a shell script or a URL could be led astray by.
- **What APs are given:** the installer names `https://<advertised>` once the certificate served covers its host. Until then it names the address it was fetched at, as before. An AP is never given a name its manager's certificate does not hold.
- **A new certificate:** one made at the first start names the advertised host, besides the names `-hosts` gives.
- **An older certificate** does not change by itself:
  - The renewal of 0375 makes the next certificate with the current one's names and the advertised host.
  - The APs fetch it as they call.
  - It is served once every AP holds it: by hand with **Serve it now**, or by itself a month before the current one ends.
  - The certificate card on the Org's **Settings** says which address APs are told to use, and whether the certificate served covers it. The manager logs the same as it starts.
- **The installer:**
  - `aeolus-install --advertise <host[:port]>` keeps it in serve.env, and restarts the service when it changes.
  - It prints the join line with the advertised address once the certificate covers it.
  - `proxmox.sh` hands it on after `--`.
  - `aeolus fingerprint -covers <host>` fails where the certificate does not name the host; the installer uses it to tell.
- **The API:** `GET /v1/system/certificate` gives `advertise`, and `covers` on each certificate.

## Consequences

- A manager with nothing set works as it did.
- Behind NAT, an operator sets the outside address once, and renews the certificate if it was made before the setting. Every AP joined from then on keeps an address that reaches the manager.
- Set it only to an address every AP reaches. An AP on the LAN given an outside address that the router does not loop back will join, and then never be heard from.

## Not yet

- **APs joined before keep the address they joined at.** Moving them needs the agent to take a new URL from the manager, an agent change held for the stabilization. Until then, join them again, or set `aeolus.agent.url` on each.
- **One address only:** there is no separate address for the LAN and for outside.
- **No setting on the pages.** It is a setting of the host, as `-hosts` is.

## Checked

- **Name checking:** on a lab AP, the agent's TLS checks the name. The manager's address in its certificate answered 200; the same address as a 32-bit number, not in it, failed TLS (uclient error 4).
- **Tests:**
  - parsing: names, IPv4, IPv6 with and without brackets, ports, and what is refused;
  - the installer's URL before and after the certificate covers the address;
  - the renewal adding it;
  - the first certificate naming it;
  - `fingerprint -covers`.
- **The installer's parsing** of the address, under bash and dash.
