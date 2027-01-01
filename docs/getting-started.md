# Getting started

[Quick start for a one-AP pilot](https://wifiguy512.github.io/aeolus/guide.html) · [Try the manager with sample data](https://wifiguy512.github.io/aeolus/tour.html)

From a release file to Wi-Fi on your own access points. Aeolus is the manager; your APs run OpenWrt and an agent that takes their settings from it.

> **APs on another network than the manager's?** Install the small [`aeolus-find`](#aeolus-find) package on them, and they show up in the manager by themselves. You don't need it where the APs are on the manager's own network, or on a subnet you know: the manager finds those with a scan.

## What you need

- **A host for the manager:** Debian 13 or Ubuntu with systemd, on amd64 or arm64, with 2 GB of memory and 16 GB of disk. A small PC, a virtual machine or a Raspberry Pi 4 or 5 on a 64-bit OS all do. Or a **Proxmox VE** host, which makes a container for it. On **Home Assistant OS** the manager is an app instead, and steps 1 and 2 are Home Assistant's own: see [Aeolus on Home Assistant](home-assistant.md).
- **One or more compatible OpenWrt APs** ([hardware](hardware.md)), wired to your network.
- **A network** where the APs get an address by DHCP and reach the manager on TCP port 8443.

## 1. Fetch the manager

As root on the host, paste this. It finds the newest release at `https://github.com/WiFiGUY512/aeolus/releases/latest` and fetches its file for the host's architecture, `aeolus-<tag>-linux-amd64.tar.gz` or `-arm64`, with the `SHA256SUMS` beside it. It then checks the file and unpacks it. A fresh Debian may need `apt install -y curl` first.

```sh
TAG=$(curl -fsSL https://api.github.com/repos/WiFiGUY512/aeolus/releases/latest | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p')
F=aeolus-$TAG-linux-$(dpkg --print-architecture); echo "$F"
curl -fLO https://github.com/WiFiGUY512/aeolus/releases/download/$TAG/$F.tar.gz
curl -fLO https://github.com/WiFiGUY512/aeolus/releases/download/$TAG/SHA256SUMS
sha256sum -c --ignore-missing SHA256SUMS && tar -xzf $F.tar.gz
```

The check says `OK` for the file. Anything else means the file is not the one that was made: run the block again.

**Given the file by someone, or with no internet on the host:** put the file and its `SHA256SUMS` in one directory, run `sha256sum -c --ignore-missing SHA256SUMS` and `tar -xzf` the file there, and set `F` to its name without `.tar.gz`.

## 2. Put up the manager

In the same directory, as root.

On a Debian or Ubuntu host:

```sh
sh $F/deploy/install.sh
```

Or on a Proxmox VE host, which makes a Debian 13 container for it and installs it there. `--bridge` is the bridge your network is on; add `--vlan <tag>` if that network is tagged:

```sh
sh $F/deploy/proxmox.sh --bridge vmbr0
```

It asks for:

- **The Org:** an ID for your whole setup, such as `home` or your family name, in lowercase letters, digits and hyphens.
- **Your account:** the first admin, such as your first name, in the same letters.
- **Your password:** twice, never shown. Twelve characters or more.

It ends with three things worth keeping:

- **The manager's address,** `https://<address>:8443/`.
- **Its certificate's SHA-256.** The APs check the manager against it.
- **The line that joins an AP to it.**

Nothing is built and nothing is fetched but curl, if the host lacks it.

## 3. Sign in

Open the manager's address in a browser. The manager makes its own certificate, so the browser warns the first time. Its certificate viewer shows a SHA-256 to compare with the one the installer printed. Then sign in with your account and password.

## 4. OpenWrt on the APs

Aeolus does not put OpenWrt on an AP.

- **Stock OpenWrt 25.12** has been tried on the models in the [hardware list](hardware.md). The agent also targets 24.10, which still needs a hardware test.
- **One on its maker's firmware:** OpenWrt's Firmware Selector, `https://firmware-selector.openwrt.org/`, finds the image for its model. The OpenWrt wiki page for the model says how to flash it.
- **Arista units** run an OpenWrt port with images and an installer of their own, at `https://github.com/WiFiGUY512/openwrt-arista-installer`.
  - Such an AP needs packages made for its build. The manager downloads them by itself, about 75 MB, when the first AP on that build joins, so the manager must be able to reach `github.com` then. That join takes some minutes longer.

Set each AP up as a plain access point on your network, not as a router. Its own DHCP server is off, and its LAN takes an address from your router. OpenWrt's guide to a "dumb AP", `https://openwrt.org/docs/guide-user/network/wifi/dumbap`, does exactly this. A reservation in your DHCP server keeps each AP at one address.

Each network of yours can be on a VLAN of its own. If you want that, the switch port the AP is on should be a trunk: your management network untagged, the others tagged. With one flat network, a plain port is fine.

## 5. Join each AP

**From the manager:** open **New APs**. The manager looks by itself on its own networks and on those its APs are on, and lists them under **Found on your network**. Click **Adopt…** beside one, name it if you like (its hostname stays as it is), pick its site and, the first time, the country it is in, and click **Adopt**. The country is set for the whole site: it decides the channels and power the radios may use, and 6 GHz does not start without it. (Sites are made in step 6; an AP adopted into your Org can be moved into one later.) Where the site names a firmware release, or the AP's own build has no packages, it is updated first, and restarts once; the page says so before you click. It asks for a user and password only where the AP has a password set; a new OpenWrt has none. An AP on any other network, as the first one may be, is looked for by its address, or by the whole network, as `192.168.5.0/24`, there too.

<a id="aeolus-find"></a>**An AP the manager cannot find: `aeolus-find` (optional).** With this package on, an AP announces itself to the manager and is listed under New APs, whatever network it is on. It is not needed on the manager's network or a subnet you can scan.

- It only announces. It never joins by itself, and stops once the AP has a manager.
- It finds the manager by the DNS name `aeolus`: add that name to your DNS, with the manager's address. The AP must reach the manager on TCP 8443.
- It needs OpenWrt 25.12 or later, which has `apk`.

From a PC, as the AP needs no internet, with the AP's address in place of `192.168.1.1`:

```sh
curl -LO https://github.com/WiFiGUY512/aeolus/releases/latest/download/aeolus-find.apk
curl -LO https://github.com/WiFiGUY512/aeolus/releases/latest/download/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
scp -O aeolus-find.apk root@192.168.1.1:/tmp/
ssh root@192.168.1.1 apk add --allow-untrusted --no-network /tmp/aeolus-find.apk
```

**Or by hand,** on each AP, as root (`ssh root@<the AP's address>`), paste the line the installer printed. The manager shows the same line, to copy, under **New APs → Or by hand**:

```sh
wget -qO- --no-check-certificate https://<manager's address>:8443/install | sh -s -- -f <fingerprint>
```

- **Use the manager's IP address, not its name.** OpenWrt's DNS refuses a name that answers with a private address.
- **"No one uplink port found"** means the AP's bridge has more than one port. Run the line again with `-u <port>` added after `-s --`, naming the port your network is plugged into. `ip link` lists them, such as `lan1` or `eth0`.

Either way the AP installs the agent and joins the manager. One joined by hand waits in **New APs**, and nothing changes on it until you adopt it.

## 6. Sites, profiles, and adopting the APs

Everything in the manager hangs from your Org, in two trees ([how Aeolus holds a network](concepts.md)), each a section on the left:

- **Sites:** where your APs are. It starts with your Org alone. **New APs** sits above it, apart: an AP waits there, with no config, until you adopt it into a site.
- **Profiles** let you share a set of networks between sites. A site can also have networks of its own.

Make a site for your APs, say `House`:

1. Open your Org under **Sites**.
2. Click **New site…**, give the name, then **Review** and **Apply**.

Then adopt each AP that waits in New APs into that site. One you adopted from **Found on your network** is in its site already:

1. Open **New APs**. Its list, "Waiting to be adopted", has each AP that joined.
2. Open an AP, and click **Adopt into a site…**.
3. Choose your site, then **Review** and **Apply**.
4. The first time, set the site's country: **Settings → More settings… → Country**. The APs warn while there is none.

An adopted AP takes its settings from its site. It installs the packages Aeolus needs through the manager, which fetches each from OpenWrt once and keeps it, and restarts its Wi-Fi once.

## 7. Your first network

Open **Sites → House → Networks → Add a network**. This creates a network for House, the sites below it and their APs. It leaves shared profiles unchanged.

- **SSID:** the name phones see.
- **Security:** **WPA2**, or **WPA2/WPA3** where your devices are new enough.
- **Passphrase:** 8 to 63 characters.
- **Bands:** leave them as they are. 6 GHz carries WPA3 alone, so a WPA2 network stays off it by itself.
- **Traffic:** **Primary type** **VLAN**. For **Primary VLAN**, use **1** for your main network as it comes untagged to the AP; else the VLAN your switch carries the network on. Give a guest network a VLAN of its own: the APs are managed on your main one, and warn where guests share it.

Choose **Review**. Check which APs the change reaches. If the scope and network settings are correct, choose **Apply** and keep the change number.

### Sharing networks between sites

- To share a network, open **Profiles**, create or select a profile and choose **Networks → Add a network** there. Use **Used at → Use at…** to assign it to the sites that need it. Review the affected APs before applying.
- A site's **Networks → Uses** row lets it inherit the selection from above, choose profiles with **Set here**, or select **No profile**. A site can still use networks defined at the site or inherited from a parent site.
- Editing a shared network at a site customizes it for that branch. The profile stays unchanged. A locked field keeps its profile value. **Use the profile’s** removes the site’s custom settings for that network.
- Use a profile for per-user keys and guest vouchers.

## 8. Check it

- **Your site's APs tab:** each AP's **State** is **In sync** once it runs what it was given, and **Out of sync** while it catches up.
- **Health:** anything wrong, rogues, and the client tests.
- **Join the network** from a phone.

## An AP as the internet gateway

Only if you want one. The AP needs its firewall on and a free Ethernet port for each provider.

1. Plug the provider's box into a free port of the AP. Keep the AP's cable to your network where it is.
2. On the AP's page open **⋯**, then **Make it the internet gateway…**
3. Pick the interface: a port, or the modem. Pick a Gateway profile, or make a new one there: a name, and how the provider gives the address, Automatic for most. Add a backup if you have one. Save.
4. When the Internet tab says **Working**, set your router's route to the internet to the address that tab gives. Until you do, your network keeps the internet it has.

A Gateway profile is kept under **Profiles** and can be used on any AP. An AP has one gateway: to move it, set what each port is under **Interfaces** and save once.

If the change cuts the AP off from the manager, it puts its old settings back after 90 seconds. To undo it by hand, point your router back first, then choose **Stop being the internet gateway…** in **⋯**.

## Updates

- **The APs** take their agent from the manager by themselves.
- **The manager** is updated with a newer release file, for now. The manager says when one is out. Fetch it with the block in step 1, then, in the same directory:
  - **On the manager host:** `aeolus-install --from $F.tar.gz`
  - **On the Proxmox host:** `sh $F/deploy/proxmox.sh --ctid <the container's ID>`
- **What is kept:** the settings, the history and the certificate the APs check the manager against.

## Taking Aeolus off an AP

An AP can leave again without a factory reset. On the AP, as root:

```sh
aeolus-setup remove -n
```

says everything it would remove, change and leave, and changes nothing. Then one of:

- **`aeolus-setup remove`** takes the agent off and leaves the AP running the config Aeolus last gave it, as an OpenWrt AP of its own. Nothing of its network or its Wi-Fi is reloaded, so no client is dropped.
  - What the agent did stops with it, such as steering, channel tuning and a guest portal. The run names what your AP was using.
  - A transmit power set in the manager is written into the AP's own Wi-Fi settings, so a radio keeps it when it restarts, and LuCI shows it. It is not loaded at once: a radio may restart once, the next time settings are saved and applied on the AP.
  - The packages the join installed stay installed, and a later sysupgrade does not bring them back. So set the Wi-Fi up again in LuCI before one.
- **`aeolus-setup remove -r`** puts the AP's settings back as they were before it joined, then takes the agent off.
  - The AP keeps a copy of its settings the first time it joins. An AP that joined with an older agent has none, and `-r` says so: use the line above, or restore a backup of your own with `sysupgrade -r <backup>` and a reboot.
  - The old settings are checked before they stay: the AP must still reach its gateway by wire, and every radio that was serving must serve again. If not, the AP goes back to what Aeolus gave it, the agent runs again, and nothing is removed.
  - The AP's address may change and your SSH session end. The run goes on without it. `/tmp/aeolus-removed.log` on the AP says what it did.
  - An AP that had its Wi-Fi off before it joined, as OpenWrt comes, is not given those settings back unless you add `-w`.

Either asks before it starts; `-y` does not ask.

Then delete the AP in the manager, from its page. Do it in that order: an AP deleted in the manager while it still runs the agent enrolls again, and comes back in **New APs**.

To come back instead, do not delete it: run the join line on the AP again. The manager knows the AP, and its page offers **Let it back in…**, which returns it as it was.

What stays on the AP either way: the packages the join installed, the full wpad among them, and any SSH keys you set through the manager. The manager's own key is removed.

## When something is wrong

- **On the manager host:**
  - `journalctl -u aeolus -f` follows the manager's log.
  - `aeolus fingerprint` says its certificate's SHA-256 again.
  - On Proxmox, `pct enter <id>` opens a shell in its container.
- **On an AP:** `logread -e aeolus` shows what the agent is doing.
- **An AP that never shows in New APs:**
  - It cannot reach the manager on port 8443.
  - Or the manager's address in the line is a name, not an IP address.
- **A lost password:** as root on the manager host, these print a temporary one, to change at the next sign-in. The manager is stopped meanwhile, as it holds its database while it runs:

  ```sh
  systemctl stop aeolus
  aeolus password -account <you>
  systemctl start aeolus
  ```
- **Backups:** the manager makes one of itself a day, on its own disk, and **Admin**, **This manager** lists them. Set a passphrase there, with **Edit…**, and download one now and then: a disk that is lost takes the backups on it too. `aeolus restore -from <the backup>`, on the manager host with the service stopped, puts one back.
- **More:** [install](install.md) has the installer's options, the uplink and VLANs, and updates. [How Aeolus holds a network](concepts.md) explains sites, profiles, inheritance and the change log.
