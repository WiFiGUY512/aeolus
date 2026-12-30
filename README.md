# Aeolus

**[Explore Aeolus](https://wifiguy512.github.io/aeolus/)** · [Quick start](https://wifiguy512.github.io/aeolus/guide.html) · [Guided demo](https://wifiguy512.github.io/aeolus/tour.html)

**On Home Assistant?** Aeolus installs as an app. Add [`WiFiGUY512/aeolus-homeassistant`](https://github.com/WiFiGUY512/aeolus-homeassistant) in Home Assistant's app store and install **Aeolus Wi-Fi Manager**: see [On Home Assistant](#on-home-assistant).

Aeolus manages Wi-Fi on access points that run [OpenWrt](https://openwrt.org/). It is free software, made so that anyone's OpenWrt hardware can do what commercial Wi-Fi systems lock behind their own boxes and licenses.

It has two parts:

- **The manager:** one Go program with a web interface. It holds what every AP should run, and runs on a small Linux host, a virtual machine or a Proxmox container, or as an app on Home Assistant OS.
- **The agent:** scripts on each OpenWrt AP. The agent takes its settings from the manager, renders them as OpenWrt config, checks and applies them, and reports back.

The manager stays out of the data path. If it is down, the APs keep serving Wi-Fi as they were set. Nothing needs the internet to run.

## What it does

- **Networks:** SSIDs with WPA2 and WPA3, Personal and Enterprise, and per-user keys, on VLANs or VXLAN tunnels.
- **Roaming and band steering:** 802.11r, k and v.
- **Radios:** channels and power, planned by the APs themselves.
- **Clients:** a view of each one, with how it joined and why it left.
- **Tests and alerts:** tests over the wire and, on APs with a spare radio, through the air, with alerts on problems.
- **Settings:** share networks through profiles, customize individual sites and review which APs a change reaches. The change log records who applied it and when.

## Getting started

> **APs on another network than the manager's?** Install the small [`aeolus-find`](docs/getting-started.md#aeolus-find) package on them, and they show up in the manager by themselves. You don't need it where the APs are on the manager's own network, or on a subnet you know: the manager finds those with a scan.

You need:

- **A host for the manager:** Debian 13 or Ubuntu with systemd, amd64 or arm64, such as a small PC, a virtual machine or a Raspberry Pi 4 or 5. Or a **Proxmox VE** host, which makes a container for it. Or **Home Assistant OS**, where the manager is an app: see [On Home Assistant](#on-home-assistant).
- **Compatible OpenWrt APs**, each set up as a plain access point on your network ([OpenWrt's "dumb AP" guide](https://openwrt.org/docs/guide-user/network/wifi/dumbap)).

Mix brands and models in one fleet. Share an SSID across sites, set a network just for one building and use optional LAN ports on a room AP for wired devices. [Hardware tried](docs/hardware.md) covers stock OpenWrt 25.12 and the Arista port. The agent also targets OpenWrt 24.10, which still needs a hardware test.

**1. Put up the manager.** As root on the host, paste this. It fetches the newest release for the host's architecture, checks it against its `SHA256SUMS` and unpacks it. A fresh Debian may need `apt install -y curl` first.

```sh
TAG=$(curl -fsSL https://api.github.com/repos/WiFiGUY512/aeolus/releases/latest | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p')
F=aeolus-$TAG-linux-$(dpkg --print-architecture); echo "$F"
curl -fLO https://github.com/WiFiGUY512/aeolus/releases/download/$TAG/$F.tar.gz
curl -fLO https://github.com/WiFiGUY512/aeolus/releases/download/$TAG/SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS && tar -xzf $F.tar.gz
```

Then install it, with whichever line fits the host:

```sh
sh $F/deploy/install.sh                  # Debian or Ubuntu: on this host
sh $F/deploy/proxmox.sh --bridge vmbr0   # Proxmox VE: in a new Debian 13 container
```

It asks for a name for your setup (the Org), your account and a password. At the end it prints the manager's address and the line that joins an AP to it.

**2. Add your APs.** Open the manager's address, sign in, and make a site. Then open **New APs**. APs running OpenWrt on the manager's network are listed there by themselves: click **Adopt…** beside each and pick its site. For an AP it does not find, as root on the AP (`ssh root@<the AP's address>`), paste the line the installer printed. The AP waits in **New APs**.

**3. Add a network.** Adopt any AP still waiting in New APs with **Adopt into a site…**. Then click **Add a network** on the site's **Networks** tab.

[Getting started](docs/getting-started.md) walks through each step, and what to do when something is wrong. From a checkout of this repository, `sh deploy/install.sh` builds the manager first.

Behind NAT or a load balancer, `--advertise` tells the manager the address APs reach it at. For those who run everything as containers, or in Kubernetes, each release has an image, `ghcr.io/wifiguy512/aeolus`: see [Aeolus in a container](docs/container.md). It is not the way for a home, as it does not update itself.

### On Home Assistant

On Home Assistant OS the manager installs as an app, in place of step 1. In Home Assistant's app store, add this repository:

```
https://github.com/WiFiGUY512/aeolus-homeassistant
```

Install **Aeolus Wi-Fi Manager**, set a password in its Configuration, and start it. Its Log gives the line that joins an AP, and **Open Web UI** opens the manager. Steps 2 and 3 are the same.

[An integration](https://github.com/WiFiGUY512/aeolus-homeassistant-integration), installed from Home Assistant's Marketplace (HACS, before Home Assistant 2026.11), shows your APs in Home Assistant. It only reads: it changes nothing on the manager or the APs.

Both are an early version. Try them on a spare Home Assistant and a spare AP first. [Aeolus on Home Assistant](docs/home-assistant.md) has the steps, and [what was tested](docs/home-assistant-tests.md) says what was run and what was not.

More:

- [Installing](docs/install.md)
- [Aeolus in a container](docs/container.md)
- [Aeolus on Home Assistant](docs/home-assistant.md)
- [Hardware](docs/hardware.md)
- [How Aeolus holds a network](docs/concepts.md)
- [The API](docs/api.md)
- [The decisions behind it](docs/decisions)

## Building

```sh
go build ./cmd/aeolus
go test ./...
```

`sh deploy/release.sh <tag>` makes a release's files.

## Ideas and problems

**Suggest a feature**, at the top right of every page in the manager, sends an idea along with the page it came from. Problems and ideas can also go in this repository's issues.

## License

Aeolus is free software under the GNU Affero General Public License, version 3: see [LICENSE](LICENSE). Using it means taking it on those terms.

- **You may** run it, study it, change it and share it, for any purpose.
- **A copy you share,** changed or not, goes under the same license, with its source and this license.
- **A changed copy you run for others over a network,** such as a hosted manager, offers them its source too.

No one may take it closed: any version of Aeolus, by anyone, stays free under the AGPL.
