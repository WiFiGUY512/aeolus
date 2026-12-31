# Aeolus on Home Assistant: what was tested

Every row is one thing that was run, or one that was not. Four words are used, and only these:

- **Passed**: run, and it did what the row says.
- **Failed**: run, and it did not. What was done about it is beside it.
- **Blocked**: cannot be run yet, and why.
- **Untested**: could be run, and has not been.

Three more words say what kind of run it was. **Physical** is real hardware of that architecture. **Emulated** is another architecture's program run by qemu on x86-64: it shows the program starts and behaves, and nothing about speed or the board. **Simulated** is a stand-in for the other side (a made-up Supervisor, a made-up manager): it shows our side's logic, and nothing about the real other side.

A build that succeeds is not a test, and no row here is one. One access point has been joined, once, with one client: the last table says what that showed, and what it did not.

Last changed 2026-12-30. Aeolus v0.429.0 unless a row says otherwise.

## The container image

Run with `deploy/container/check.sh`, on Debian 13 under WSL 2 on an x86-64 PC.

| What | With | Result | Kind |
|---|---|---|---|
| First start, sign-in, restart, kill, backup in place and onto a new volume, same identity after each: 17 checks | podman 5.4.2, rootless, amd64 | Passed | Physical x86-64 |
| The same, then a newer build, then back: 19 checks | podman 5.4.2, rootless, amd64 | Passed. No schema change between the two builds | Physical x86-64 |
| The same 19 checks | Docker 26.1.5, rootless, amd64 | Passed | Physical x86-64 |
| The same 19 checks, the arm64 image | podman 5.4.2, qemu-user 10 | Passed | **Emulated** |
| `compose.yaml` as its comments say: refuses with no address, up, sign-in, down and up again | Docker Compose 2.26.1 | Passed | Physical x86-64 |
| The password file as `docs/container.md` first said (mode 0600) | podman 5.4.2 | **Failed**: the manager, not being root, could not read it. The guide was corrected | Physical x86-64 |
| First start with no password file | podman 5.4.2 | Passed: a one-time token is written inside the volume, readable by the manager only, and is in no log | Physical x86-64 |
| Docker 23 to 25, and Docker run as root | | Untested | |
| A pair of releases with a schema change between them, forward and back | | Untested: no such pair to hand | |
| arm64 hardware | | Untested | |
| The workflow that builds and publishes the images, for v0.432.0 and v0.433.0 (2026-12-22): both check scripts on the amd64 images, then both images for amd64 and arm64, and a provenance record for each | GitHub's runner, ubuntu-24.04 | Passed. The arm64 images were built there under emulation, and run by nobody | Physical x86-64 for what was run |
| The published images pulled signed out: `ghcr.io/wifiguy512/aeolus` 0.432.0, then 0.433.0, then back, 19 checks; 0.433.0 by itself, 17 | Docker 26.1.5, rootless, amd64 | Passed. No schema change between the two | Physical x86-64 |
| Where each published image came from: `gh attestation verify`, all four | gh 2.102.0 | Passed: the public repository, its workflow, its main branch | |
| The published arm64 images, run | | Untested | |

## The Home Assistant app

On Home Assistant OS 18.4 (Supervisor 2026.12.4, Core 2026.12.3, Docker 29.8.2), a KVM virtual machine on an x86-64 host. A real Supervisor; a virtual machine, not a Raspberry Pi. The app was installed from Home Assistant's local apps folder and built on the device, but for the rows of 2026-12-22, which say where it came from.

| What | Result |
|---|---|
| Install from local apps: in the store, built in 14 s, security rating 5, not privileged, no host network | Passed |
| First start with the options as shipped | **Failed**: Home Assistant refused the empty optional address. Fixed: the address is no longer listed until it is set |
| First start with a password: Org made, sign-in over the pinned certificate, the manager not root, the password in no log or container setting | Passed |
| The join line in the app's Log | **Failed**: it named no port where the address had none. Fixed |
| The address taken from the Supervisor when none is set | Passed, with two faults found and fixed: it used an interface Home Assistant is retiring, and the manager inherited the Supervisor's token |
| Restart, rebuild, and a reboot of the host: same keys and certificate, up by itself | Passed |
| Published on another port, and back | Passed |
| The watchdog: the manager killed, and the manager frozen | Passed. Killed: back in seconds. Frozen: restarted after about 4 minutes |
| A Home Assistant backup of the app, a change, a restore | **Failed**: the restored files were readable by all, and the manager refuses a secret key like that. Fixed: modes are set at every start |
| The same, with the fix | Passed: the change is gone, same keys, serving in 3 s |
| The app removed with its data, then restored from the backup | Passed |
| Update to a newer build with a backup, then restore that backup | Passed. No schema change between the two builds |
| The icon, the logo and the Documentation page as Home Assistant serves them | Passed |
| The Configuration form, **Open Web UI** and the Log tab, in Home Assistant's pages | Untested: read over the Supervisor's API only |
| **The sidebar's pages (0464), build `43121261`:** updated to it with a backup; Home Assistant gives the app an ingress address and rates it 7 | Passed |
| The sidebar's port asked from the Supervisor's own container: a viewer with no sign-in, the page addressed relatively and framed by its own site; `POST` refused; the installer, the terminal and `/mcp` not there | Passed |
| The same port asked from the host and from three other containers | Passed: `403` each |
| The manager's own port after it: still asks for a sign-in, still refuses to be framed | Passed |
| The sidebar's pages through the Supervisor's proxy, and seen in the frame in Home Assistant's pages | **Blocked**: the Supervisor makes an ingress session only for a Home Assistant user, and the test machine has none yet. With no session the proxy answered `401` |
| The sidebar's pages in a frame under a prefix, with the demo's data: 126 requests, all under the prefix; two pages drawn | Passed, **simulated**: a stand-in proxy on a PC, not Home Assistant |
| **The sidebar again (2026-12-30), build `8b7f2ecc`:** updated to it; **Show in sidebar** turned on over the Supervisor's API, and Home Assistant lists Aeolus among its sidebar's entries. The port's gates as above: `403` to the host, `404` to the installer, `405` to a change | Passed |
| **A new person's whole way, app v0.454.0 from its repository (2026-12-30):** a stock OpenWrt 25.12.5 on the same network is listed by itself, looked at, adopted into the Org's site by the request the page's **Adopt** sends, and has that site's network on 2.4 and 5 GHz; a country set reaches it; its Wi-Fi goes on with the app stopped, and it is back in touch when the app starts; `aeolus-setup remove -r -w` puts it back as it was | Passed, with a **virtual** AP and simulated radios: 66 s to adopt the first, 9 s with its packages kept. No Wi-Fi client, no real radio, and the pages not clicked in a browser |
| The app on arm64, or on a Raspberry Pi | Untested. Its image passed 15 checks **emulated and simulated** (qemu, and a made-up Supervisor), which is not this |
| The app's published image, v0.433.0, pulled signed out: 15 checks | Passed, **simulated** (a made-up Supervisor), with Docker 26.1.5 on x86-64 |
| The app pulled ready-built from the registry (2026-12-22, v0.433.0): the made app folder in local apps under another name, installed, first start | Passed: the Supervisor pulled the image and built nothing; the manager ran as its own user and answered |
| The app from the published repository (2026-12-22, v0.433.0): the repository added to the store, the app offered, installed, given its options over the Supervisor's API, started | Passed: version 0.433.0, no update pending, icon, logo, Documentation and changelog served, no warning from the Supervisor. Removed afterwards |
| An update of the app installed from the repository (2026-12-22): 0.433.0 installed and started, the store reloaded, 0.434.0 offered and taken | Passed: the Supervisor pulled the new image; same certificate, the admin signs in, serving v0.434.0. No schema change between the two |
| A Home Assistant backup of the app installed from the repository, the app removed with its data, the backup restored (2026-12-22) | Passed: back as 0.433.0, as backed up, with the same certificate and the admin signing in, and 0.434.0 offered again |
| Restore onto a machine with another address | Untested |
| An update across a schema change, and back | Untested: no such pair to hand |

## The integration

| What | With | Result | Kind |
|---|---|---|---|
| The whole suite, 36 tests: adding it (a viewer taken, an admin refused, wrong and temporary passwords, lockout, the fingerprint compared, no manager, the same manager twice, signing in again); every entity; an access point down and back; alerts; a renamed or flashed access point; client counts; the manager away, and asked less often; presence; both blueprints; the examples; diagnostics | Home Assistant 2026.2.3, Python 3.13, pytest-homeassistant-custom-component 0.13.316 | Passed | **Simulated** manager, answering with the demo's recorded answers |
| The same 36 | Home Assistant 2026.10.4, Python 3.14, pytest-homeassistant-custom-component 0.13.375 | Passed, after three things it found were fixed | **Simulated** manager |
| Home Assistant's validator, hassfest: manifest, strings, config flow, pictures | The official hassfest image | Passed: no invalid integration | |
| The integration's client against a running manager, with a viewer's token, 11 checks: the pin, a wrong pin refused, sign-in, the viewer check, a token made, the session ended, the reads, both summaries, a change refused, the token revoking itself | Manager v0.429.0 in a container | Passed | Real manager, with **no access points and no clients** |
| Home Assistant's core adding the integration over the network, turning presence on, and removing it; an admin refused; another certificate refused | The same manager; Home Assistant 2026.2.3 and 2026.10.4 | Passed. No token left at the manager afterwards | Real manager, no access points |
| Home Assistant's core against a manager with a real access point and a real client on its Wi-Fi (`tests/test_live_ap.py`): the access point's device, with its model and firmware, and its entities; the client counted, by the manager and by the access point; with presence on, the client's tracker, enabled as a person would, saying home, on that access point and network | The app's manager in Home Assistant OS 18.4, an Arista C-200, a Windows 11 PC's Intel BE200 as the client; Home Assistant 2026.2.3 | Passed | Real manager, **physical** access point and client. Home Assistant's core in its test harness, not a running Home Assistant |
| The same access point's agent stopped for a minute and started again, watched from Home Assistant's core | The same | Passed: the access point's entity said off within 14 s of the stop, and on within 4 s of the start, asking every 5 s (the integration itself asks every 30 s). The manager stayed in reach, so nothing went unavailable | The same |
| The integration's client, 11 checks, against that manager with the access point on it, and again after it had left | The same | Passed. With its one access point gone the manager said one down and gave no client count (which the integration shows as unknown, not as zero: simulated above) | The same |
| Presence with more than one client, a client leaving, or a client moving between access points, for real | | Untested: these are simulated above | |
| The integration in a running Home Assistant, seen in its pages | | Untested | |
| Home Assistant 2026.12 | | Untested: the test harness does not carry it yet | |
| Install from the Marketplace, or through HACS before Home Assistant 2026.11; a blueprint imported from its button | | Untested. The repository is there since 2026-12-22, and both files answer at the addresses the buttons name; neither button was pressed in a Home Assistant | |

## With access points

Run once, on 2026-12-20, with the access point's owner's say: an Arista C-200 (the OpenWrt port for Arista access points, build 271) that was serving a household under another manager, lent for about a quarter of an hour and put back. The manager was the app in Home Assistant OS 18.4 on a virtual machine; the client a Windows 11 PC's Intel BE200. Each step was made through the manager's API, as its pages make them, not by a person clicking through the pages.

| What | Result | Kind |
|---|---|---|
| The access point joined with the one line the manager's page gives | Passed: 15 s from the line to the agent running. It checked the manager's certificate against the fingerprint in the line, and then waited in New APs: its Wi-Fi went on as it was, clients and all, until it was moved into a site | **Physical** access point |
| New APs searching for access points from the app, on Home Assistant OS 18.4 in a virtual machine, 2026-12-30, a build after v0.452.0 | Passed: it searched the virtual machine's own network, not Home Assistant's inner one, where every release to v0.452.0 looks. No access point is on that network, and none was listed. Asked to search the network the access points are on, it listed 7 devices that run OpenWrt | **Physical** devices, only looked for: none was signed in to |
| An access point found there and adopted with a click, from the app | Untested. It was done with a manager outside Home Assistant, on a virtual access point (decision 0474) | |
| Adopted: moved into a site | Passed: running what the manager gave it 25 s later | The same |
| A test network of the site (WPA2, on a VLAN), broadcast, and a client on it | Passed: the access point said it ran the change 60 s after it was made, with the network on the air on both bands; the client joined in under a second and had its address 2 s later | **Physical** access point and client |
| From the join line to a client online | 5 minutes 14 seconds, the time between steps included; the access point's own part of it was about 100 seconds | The same. Not the published steps on a clean Home Assistant: see the next row |
| A clean Home Assistant, following the published steps, to a first client online, timed | Untested | The steps are published since 2026-12-22; nobody outside has followed them yet |
| A guest network on its own VLAN, its clients let to the internet alone | Passed: the client had an address of that VLAN's own range; none of three pings each to a host on the wired network, the manager on another VLAN, or its own gateway was answered, and all three to each of two internet addresses were. The access point's own rules were read, and refuse local addresses from that network | **Physical** access point and client |
| The access point put back on the manager it came from | Passed: its kept token was taken, with nothing to approve; the same settings version, its household networks on the air again within a minute, its 22 settings files holding the same lines as before, and its own clients joining it again | **Physical** |
| A second access point of another make joined beside it | Blocked: one access point was lent | |
| The same from the manager's pages, by a person | Untested | |
| An access point's Bluetooth radio lent to Home Assistant | Tried earlier on one model, the Arista C-360, with a manager outside Home Assistant (decision 0156). Untested with the app | |

Two things this run does not show. The access point already had an Aeolus agent of the same release, from the manager it came from, so the join line replaced files with the same files: a join onto stock OpenWrt, where the agent and its packages are installed new, is in daily use outside Home Assistant and is **untested** with the app. And the manager had no kernel module feed for that access point's build, which a network over a VXLAN tunnel would have needed; the two networks here ride VLANs, which need none.

The manager itself, outside Home Assistant, is in daily use on the author's own network, on Arista, OpenWrt One and Netgear access points. That is use, not a row of this matrix.
