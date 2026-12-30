# 0475. The beacon

- Status: Accepted (Griff, 2026-12-29: "ok  pure openwrt (keeps acceptance clean)  aeolus-find or beacon or whatever as an add on")
- Date: 2026-12-29
- Proposed by: Griff: "we goung put in as part of the conversion proces the "aeolus beacon" just a quick apt-get (or whatever) that announces itself". Written up by Claude
- Refines: 0151 (an AP finds its manager by name), 0171 (the port's images carry none of Aeolus), 0474 (adding APs from the manager)

## Context

- The manager finds new APs by searching its own networks and those its APs are on (0474). One on any other network is not found.
- `aeolus-find` (0151) finds the manager by its name from anywhere, and then joined it by itself. That skips the order wanted since: found, clicked, adopted into a site, updated, one restart.
- The images stay plain OpenWrt, so that the port can be accepted upstream.

## Decision

- **`aeolus-find` is the beacon: it announces, and joins nothing.** While the AP has no manager it looks for one as in 0151, each minute for ten minutes and then every ten. It says to each it finds that the AP is there, with its model and release (`POST /v1/hello`). It stops once the AP has a manager. `aeolus-find once` still joins, for one who types it.
- **It is an add-on, never in an image,** nor put on by the conversion script (Griff, 2026-12-29: "no, but make sure it is included in the aeolus information pages right at the top so people can install it, letting them know its unnecessary if their APs are on the same netowrk or a known subnet"). The pages have the commands, run from a PC, so the AP needs no internet: `apk add --allow-untrusted --no-network /tmp/aeolus-find.apk`.
- **It needs only what a plain OpenWrt has.** Asking by multicast DNS takes `ucode-mod-socket`, and is left out where that is not installed.
- **Each release carries it** as `aeolus-find.apk`, one file for every AP, with its SHA-256 in `SHA256SUMS`. It is not signed, as no key of Aeolus' is on a plain OpenWrt.
- **The manager believes little of it.** Anyone on the network can call without a token, so:
  - only a call from a private address is heard;
  - the manager then asks that address for its SSH host key, as a search does, and lists it only where it answers;
  - what it says of itself is shown as text and used for nothing else;
  - at most 256 are kept, four are asked at once, and each no more than once a minute. One that has not called for 25 minutes is dropped.
- **Adopting is as in 0474,** with a click by one who may, and the host key shown.

## Consequences

- An AP on any network that can reach the manager is listed within a minute or so of its start, with its model, where the network's DNS has the name `aeolus`.
- With no such name, on another network than the manager's, it is still added by its address or by a search of its network.
- An older manager does not know the call: the beacon's log says so (`logread -e aeolus-find`), and it goes on.

## Checked

On a virtual AP (OpenWrt 25.12.5, x86) with no internet, and a manager whose own search was off, 2026-12-29:

- The package went on with no internet, and the AP was listed with its model and release within 5 s.
- Other packages could be added and removed with it there.
- With a manager set, the service did not start. Removing the package left none of its files.

**Not proven yet:** a real AP.
