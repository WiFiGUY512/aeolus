# Aeolus Wi-Fi Manager

Aeolus manages OpenWrt access points (APs) from one place. This app runs the Aeolus manager on Home Assistant OS. The manager only holds what each AP should run. The APs do the work, and keep serving Wi-Fi when Home Assistant restarts or is off.

This is an early candidate. Try it with a spare AP first.

## Before the first start

Open the **Configuration** tab and set:

- **Admin password:** the password you will first sign in to Aeolus with, at least 12 characters. Home Assistant does not start the app without one. It is read on the first start only.

That is all most homes need. One more option is under **Show unused optional configuration options**:

- **Address for access points:** left out, the app uses this Home Assistant's own address. Set it if your APs reach Home Assistant by another address or by a DNS name.

Then give Home Assistant a fixed address, by a DHCP reservation on your router or a static address. Each AP keeps the address it joined at. If the address changes, the APs keep serving Wi-Fi but stop hearing from the manager until it is back, or until they are joined again.

**Organization** and **Admin account** have defaults you can leave: `Home` and `admin`.

## The first start

1. Start the app, and look at the **Log** tab. It says the Org is made, and which address APs are told to use.
2. Select **Open Web UI**, then **Open the manager** at the top of the page it shows. The manager opens in a new tab. Your browser warns about the certificate, because the manager makes its own and no public authority signed it. See "Checking the certificate" below, then go on.
3. Sign in with the admin account and the password you set.
4. Change your password in Aeolus, from the account menu. The one in **Configuration** was read once, to make your account, and is not read again: after you change it in Aeolus it is only a leftover there.

## Checking the certificate

The manager's certificate has a fingerprint, a line of 64 characters. The **Log** tab shows it when the app starts, on the line `TLS certificate ... sha256=...`. Your browser shows the certificate's SHA-256 fingerprint when you select the warning's details. The two must be the same. If they are, you are talking to your own manager, and can accept it.

APs check the same fingerprint, and are stricter than a browser: an AP only ever talks to the manager whose certificate it was given when it joined.

## Adding an access point

The AP runs OpenWrt 24.10 or later, is on the same network as Home Assistant, and can reach it on TCP port 8443.

1. In Aeolus, open **New APs**. **Found on your network** lists the OpenWrt APs on Home Assistant's own network; the search takes a few seconds and signs in to nothing.
2. Click **Adopt** beside the AP. If it has a root password, Aeolus asks for it and does not keep it.
3. Pick a site and, the first time, the country it is in, and adopt. 6 GHz does not start without a country. The AP installs the Aeolus agent, joins, and takes that site's networks.

An AP on another network is not listed by itself: enter its address, or its network, on the same page.

### Or by hand, from a shell on the AP

The app's **Log** tab shows a line to run on the AP as root, over SSH, each time the app starts. It looks like this, with your own address and fingerprint:

```sh
wget -qO- --no-check-certificate https://192.0.2.10:8443/install | sh -s -- -f <fingerprint>
```

The first download is not checked, because the AP does not know the manager yet. The script it fetches is told the fingerprint, and from then on everything is checked against it. Run it on a network you trust.

The AP installs the Aeolus agent and joins the manager. It waits in **New APs**, and nothing changes on it until you adopt it. Adopt it into a site, and it takes that site's networks. Set the site's country under its **Settings**, **More settings…**, if it has none.

## Taking Aeolus off an access point

An AP can leave again without a factory reset. On the AP, as root over SSH:

```sh
aeolus-setup remove -n
```

says what it would remove and change, and changes nothing. Then one of:

- **`aeolus-setup remove`** takes the agent off. The AP keeps serving the Wi-Fi the manager last gave it, as an OpenWrt AP of its own, and no client is dropped. What the agent did stops, such as steering and channel tuning: the run names what your AP was using.
- **`aeolus-setup remove -r`** puts the AP's settings back as they were before it joined, then takes the agent off. The AP keeps a copy of them the first time it joins. If the old settings would cut the AP off from your network, or its Wi-Fi does not come back on them, the AP goes back to what the manager gave it and nothing is removed.

Either asks before it starts. With `-r`, the AP's address may change and your SSH session end: the run goes on, and `/tmp/aeolus-removed.log` on the AP says what it did.

An AP that joined before it kept such a copy has none, and `-r` says so. For it, use the first line, or restore an OpenWrt backup of your own.

Then delete the AP in Aeolus, from its page. In that order: an AP deleted in Aeolus while it still runs the agent joins again, and comes back in **New APs**.

To come back instead, do not delete it: run the join line on the AP again, and choose **Let it back in…** on its page. It returns as it was.

Uninstalling this app does not touch your APs. They keep serving Wi-Fi with what they were last given. Take the agent off each one first if you do not mean to come back.

## The port

The manager listens on TCP 8443, for the pages and for the APs alike. To use another port, change it under **Network** in the app's configuration and restart the app. APs that join afterwards are told the new port. APs that joined before keep the old one, so choose the port before you add APs.

Nothing may sit between the APs and the manager that ends TLS, such as a reverse proxy: an AP checks the manager's own certificate. So **Open the manager** goes straight to it, on its own port, with its own sign-in.

## Backups

The manager's state is in the app's own data: its databases, its secret key and the certificate your APs know it by. Home Assistant's backups include it. The app is stopped for the moment a backup takes, so its databases are copied whole. Wi-Fi is not affected.

Restore the app from a Home Assistant backup, on the same host or a new one, and it is the same manager: APs know it without joining again, as long as it is at the address they kept. On a new host, give it the old host's address, or point the DNS name at it.

The manager also keeps a backup of itself a day, in its own data, listed on the Org's **Settings**.

## Updating

Update the app as any other, from its page. The manager's own updater is off here. Make a Home Assistant backup of the app first: the update offers one. To go back to the version before, restore that backup.

## If you are locked out

Another owner can give you a temporary password, under **Admin**. If there is none, restore a backup of the app from when you could sign in. Starting the app with other values under **Configuration** does not reset an account: once the Org is made, those are not read.

## In the sidebar: viewing only

Turn on **Show in sidebar** on the app's page, and **Aeolus** is in Home Assistant's sidebar: your access points, clients and alerts, as the manager shows them. Those pages only show. Nothing can be changed from them, and nobody signs in.

- **To change anything,** use **Open the manager** at the top of those pages. It opens the manager itself in a new tab, on its own port, where you sign in with your Aeolus account. That is the manager's address on your own network: it opens where that address can be reached.
- **Open Web UI opens these viewing pages too.** Home Assistant gives an app one button.
- **Who sees it:** Home Assistant's administrators, with no Aeolus account. They see what an Aeolus viewer sees: who is on the Wi-Fi, alerts, settings. Never a passphrase.

Why it only shows: pages that Home Assistant shows inside its own are served from Home Assistant's address, together with every other app's and every custom card's. A script in any of them could act as whoever was signed in to the manager there, and the manager holds every Wi-Fi passphrase you have. So managing keeps a page of its own.

For dashboards and automations, add the **Aeolus Wi-Fi Manager integration**: your access points and alerts as entities. It can only read. It installs from Home Assistant's Marketplace (HACS, before Home Assistant 2026.11), from [a repository of its own](https://github.com/WiFiGUY512/aeolus-homeassistant-integration).

## What this app leaves out

Compared with the manager installed on Debian, Ubuntu or Proxmox:

- **Finding the manager by name** (`aeolus.local`, multicast DNS) is off. APs are found by searching the network, as above.
- **The DHCP relay listener** is off, and **the option 224 listener** (TCP 15002) is not published.
- **TFTP,** for moving some APs to OpenWrt, is not included.
- **The manager's own updater** is off: Home Assistant updates the app.

## What the app may do

It publishes one port, 8443. It does not use the host's network, runs without added privileges, and the manager runs as its own unprivileged user. It asks the Supervisor two things, read-only: this host's address, and which port the manager is published on.

## Using Home Assistant Container, or no Home Assistant?

Apps need Home Assistant OS. Elsewhere, run Aeolus with Docker, or install it on Debian, Ubuntu or Proxmox: see [the installation guide](https://github.com/WiFiGUY512/aeolus/blob/main/docs/install.md).
