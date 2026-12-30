# 0474. Adding APs from the manager

- Status: Accepted (Griff, 2026-12-29: "yes, build it, start with finding and joining")
- Date: 2026-12-29
- Proposed by: Griff: "unless we can discover with aeolus and have it push what we need with a u/p loging to the AP". Written up by Claude
- Refined by: 0475 (the beacon)
- Refines: 0083 (installing from the manager), 0463 (New APs says how to add one), 0472 (a build's packages)

## Context

- **An AP joins by a line run on it as root, over SSH.** A person has to find the AP's address, open a terminal and paste it, once an AP.
- **What stops a join is found out late.** A tester's two APs ran builds no packages are published for. The line ran, installed half of what it needed and failed with a message about a module.
- **An AP with two ports in its bridge, as a new C-250, C-260 or C-360 has, could not tell which is its uplink,** and the line stopped there.

## The order it is to work in

Griff, 2026-12-29: "1. convert AP using our arista script (single line) then find autoimatically in aeolus, then click and adopt in aeolus, then place in location structure, downloads all firmwares and configs firmwares and bounces once, then strarts workign".

1. The AP is converted to OpenWrt with one line, on a PC.
2. The manager finds it by itself.
3. A person clicks it, and adopts it into a site in the same step.
4. The AP takes its firmware, its packages and its config, restarts once, and serves.

Step 4 goes in another order than he wrote it, for one restart: the firmware first and the restart with it, then the packages and the config, which need none. What is still owed is under Not yet.

## Decision

- **New APs has a panel, Found on your network.** It lists the APs the manager found, and has one thing to click beside each: Adopt. That says what the AP is, and asks its site. The line stays below it, to run by hand.
- **Finding** (`POST /v1/add/find`):
  - It asks every address of the manager's own private IPv4 networks for SSH. Of a network larger than a /22, only the /24 the manager is in is searched.
  - And every address of the /24 each AP it has called from in the last 7 days, where that is private: a new AP is often put beside the others, on a network the manager reaches and is not on. (Added 2026-12-29: in Griff's lab the manager is on one network and the APs on another, so the first real AP was not found.)
  - It lists what has OpenWrt's SSH server (dropbear) or OpenWrt's web page.
  - It runs every 5 minutes, and again when New APs is open and the last one is over 20 s old. It signs in to nothing. `AEOLUS_FIND_APS=off` leaves it to the page. An AP on any other network is looked for at its address, or by searching a private network a person names, as `192.168.5.0/24`, a /22 at the widest, once: the first AP of a manager on a network of its own, or in a container.
  - `AEOLUS_FIND_NETWORKS` (or `-find-networks`) names networks to search in place of the manager's own. (Added 2026-12-30: in a container its own network is the container host's, with no AP on it. The Home Assistant app asks the Supervisor for the host's networks and gives them, so its New APs lists what is on the home's network.)
- **Signing in** (`POST /v1/add/look`): as root with no password first, and with the user and password asked for only where the AP refuses that. It only reads. It says the model, the release, whether the AP has joined a manager, and whether its build's packages are here or published.
- **Joining** (`POST /v1/add/join`, followed on `GET /v1/add`):
  - The manager runs its own installer (0083) on the AP over that connection, with its certificate's fingerprint in it. Then the AP joins by itself through `aeolus-enroll start`, so a lost connection does not stop it.
  - An AP that has joined another manager is not taken from it.
  - One on a build with no packages is brought to a build that has them first. Where none is published for its model, it is refused before anything is put on it.
  - Once joined, the AP is moved into the site picked, in the name of the person who clicked and with their rights as they are then. The change log judges it as it does a move made on a page. Where that fails, the AP waits in New APs, as any that enrolls does (0033).
  - An AP this manager had adopted before is not moved: it is let back in on its own page (0223).
- **Its firmware first, so that it restarts once:**
  - Before it joins, the AP is brought to the release its site names for its kind (0367, 0425). Where the site names none, it is left on what it runs, unless its build has no packages (0472). Then it gets the newest build its port publishes for its model (0426), never a testing one, and never OpenWrt's own in place of a port's.
  - The page says which release, before the person clicks Adopt.
  - The image goes to the AP over the same connection. It is written only where it came whole, by its SHA-256, and the AP's own `sysupgrade -T` takes it. The AP keeps its settings.
  - The join goes on once the AP has restarted, answers with the host key it had, and runs that release. DHCP may give it another address then, as it did the first real AP (2026-12-29: a newer build names itself to DHCP in another way): where it has not answered for 30 s, it is looked for on the /24 around its old address by its host key. No other device is given a password. Where it does not come back in 10 minutes, the page says so.
  - The site's flashing hours and turns (0367) are for APs that serve. A new one serves no one, and is updated at once.
- **The uplink:** of several ports in the bridge, `aeolus-enroll` takes the one with a link, where one alone has. Else the page asks which. It took the bridge's first port before, whatever the cable was in: the kernel lists a bridge's ports under it as it does a VLAN's parent, and the script followed that link for either.

### What keeps it safe

- **It needs the shell right on the Org,** an admin's: it is a shell as root on whatever is signed in to.
- **The password is not kept.** It is held for the request, or until the join is over, and is in no log, no store and no answer.
- **No password goes to a device before its host key was shown.** Finding gives the key without naming a user. Signing in goes on only where the device still answers with that key. The first time, the key is trusted as it is seen, as with `ssh`; the page shows its fingerprint.
- **Only addresses on private networks** are signed in to, given as numbers.
- **It is not among the MCP tools.**

## Consequences

- An AP that runs OpenWrt is added with no terminal.
- The manager connects to an AP here, where otherwise every connection is the AP's (0007). It signs in only when a person clicks. The search knocks on port 22 of its own networks by itself.

## Not yet

- **The network starts anew once at the join** on an image whose netifd does not take up VXLAN by itself (0269), a few seconds on the cable. It is not a restart of the AP.
- **The port is asked for after the update,** as the agent's script that knows it goes on after it.
- An AP still on its maker's firmware: the PC installer does that.
- IPv6 networks are not searched. An IPv6 address can be typed in.

## Checked

- **Against a virtual AP, 2026-12-29** (OpenWrt 25.12.5 as downloaded, x86, its LAN address alone changed), with a new manager beside it:
  - The AP was listed by itself once it had booted. Adopt, a site and Adopt again had it joined and in its site about 10 s later.
  - With a root password set, it was asked for, and only then. A wrong one was refused. The password was in no file or log of the manager's.
  - A device that answered with another host key was refused before the password was sent.
  - With two ports in the bridge and both with a link, the page asked which. Before the fix to `aeolus-enroll` it took the first.
- **On a C-360, read only:** its bridge and its switch's ports have the `lower_*` links the fix is about.
  - With House naming a release and the AP saying it ran an older one, the page said so, and the AP was flashed with OpenWrt's own 25.12.5 image. It was back in 28 s, and joined and in House 17 s of work after that. It started twice in all: once as it was made, and once for the update.
- **On a real C-360, 2026-12-29,** wiped and on a build with no packages: it was found by itself, and one click brought it to the published build, in one restart. Then two things stopped it, both since mended:
  - It came back at another address, and the manager waited at the old one.
  - The manager was reached by its name, and OpenWrt's dnsmasq drops an answer that is a private address (0040). The installer now lets it answer for the manager's name, where the certificate cannot be had without.
- **Both of those against a virtual AP,** 2026-12-29: from one click it was updated, came back at another address, reached the manager by name, joined, and was in its site, in 44 s.
- **Not proven yet:** a real AP brought all the way by one click.
