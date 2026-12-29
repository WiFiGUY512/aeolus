# 0472. The manager fetches a build's packages itself

- Status: Accepted (Griff, 2026-12-27: "yes, publish the packages and build the other two", and: "if its aeolus packages that are needed they should be included in the installation")
- Date: 2026-12-27
- Proposed by: Griff and Claude, from the first tester's Arista AP. Written up by Claude
- Builds on: 0069 (packages through the manager), 0083 (installing from the manager), 0171 and 0260 (a module feed for each build), 0315 (a build's own package feeds), 0426 (images fetched from a port's releases)

## Context

- **An image built with a kernel of its own needs its own build's packages.** The Arista ports are such images. Their kernel modules are in no feed of OpenWrt's, and OpenWrt's snapshot moves on from the libraries the image has.
- **The manager serves those packages (0171, 0260), but starts with none.** In the lab they were copied in by hand before each flash. They were never published, and the guide did not say they were needed.
- **So an AP on such an image that joins a manager outside the lab does not get the packages it needs.** On 2026-12-27 a tester's did this:
  - It took OpenWrt's snapshot's `ucode-mod-uclient`, which went in. The join said "installed what the agent needs".
  - `usteer`, `vxlan`, `kmod-nft-bridge` and `kmod-veth` could not be installed.
  - The agent then said "ucode-mod-uclient is not installed". Why is not known: the snapshot's module loaded and reached the manager on a C-360 on build 287, also with build 239's libuclient and libubox. The tester's build is not known either.

## Decision

### The packages are published with the build

- **Each release of the port carries a feed for each target,** `feed-<target>.tar.gz`, holding `feed-<target>/` as the builder lays it out.
- **Its `index.json` names them:** `"feeds": [{"target", "kernel", "name", "size", "sha256"}]`. The kernel is the version of the feed's `kernel` package.
- **Two targets can share a kernel,** as the O-105's and the W-118's do. The manager takes the first the index names for a kernel, so the index names the one that serves both: there the ipq40xx one, whose shared packages are byte for byte the O-105's, and which has `ucode-mod-socket`, which the O-105's lacks.

### The manager fetches the one an AP asks for

- **When an AP asks for its build's feed and the manager has none,** the manager fetches it from that build's release, keeps it, and serves it to every such AP after. Nobody copies anything in.
- **It is fetched rather than shipped in the manager,** because a build newer than the manager needs its own packages, and each target's are some 75 MB.
- **While it fetches it answers 503,** and the AP asks again every ten seconds, for ten minutes at the most. A build no release has is a 404, as before; one that could not be fetched, a 502.
- **`--kmod-sources` (`AEOLUS_KMOD_SOURCES`) says where from:** a list of `github:<owner>/<repo>`. Unless set, `github:WiFiGUY512/openwrt-arista-installer`. `off` fetches none.
- **What is kept is checked:**
  - Its size and SHA-256 are those the index gives.
  - It holds indexes and packages in a feed's own places, and nothing else: no links, no path out.
  - It has the kernel package of the kernel asked for.
  - The AP still checks each package's signature against its image's key.
- **Anyone who reaches the manager may ask,** an AP having no token before it joins. So a fetch is only ever of a feed in a release of those repositories, one at a time. Fetched feeds take 1 GB at the most, the least recently asked for going first. A feed put there by hand is never taken away.

### A join stops where a package does not work

- **`aeolus-packages required` checks that what it put in loads,** not only that it is there. Where it does not, the join stops and says so.
- **Where the AP runs a port's build whose packages the manager does not have, it says that this is why,** and what to check.

## Consequences

- **A manager reaches out to GitHub by itself for the first time,** when an AP on a port's image asks for a build it lacks. After that the packages are on the manager, and need no internet (0069).
- **A manager with no way out still takes a feed by hand:** unpack the release's archive under `/var/lib/aeolus/kmods/<build tag>/`.
- **A build that is not published still needs its feed copied in,** as the lab's candidates do.
- **An AP on stock OpenWrt is not affected.**

## Checked

- **Go tests:** a feed fetched, served and not fetched again; the 503 while it is on its way, fetched once however many ask; not published, and down, and tried again; a wrong hash, size, kernel or name, a path out, a link and another kind of file refused, with nothing kept; the least recently asked for taken away, and one put there by hand left.
- **The AP's script against stand-ins:** it waits and takes the build's packages; where the manager cannot have them, the join stops and says why.
- **The real feeds of builds 274 and 287, all 14,** packed as a release has them: each unpacked and served.
- **From the real release, 2026-12-27:** build 274's ipq807x packages, 77 MB, were fetched from GitHub, checked and served in 9 seconds. A build with no release answered 404.
- **On the lab's manager, the same day (v0.445.0):** a C-360 asked for build 274's packages, which the manager did not hold. They were served 4 seconds later, and the AP's `apk` accepted their signature.
- **Not yet:** a first join of an AP by it.
