# Aeolus for Home Assistant

**Different brands. One managed Wi-Fi network.**

[Aeolus](https://github.com/WiFiGUY512/aeolus) manages OpenWrt access points from one place: the same networks, passwords and VLANs on every access point, whoever made it. It is self-hosted and open source ([AGPL-3.0](LICENSE)), with no per-AP charges, no account and no cloud. Your access points keep serving Wi-Fi by themselves when the manager, or Home Assistant, is off.

This repository puts the manager on Home Assistant OS, as an app. An integration, from a repository of its own, shows your Wi-Fi in Home Assistant. Use either, or both:

| | What it is | Install with |
|---|---|---|
| **Aeolus Wi-Fi Manager** (an app) | The manager itself, running on Home Assistant OS, with an entry in the sidebar if you want one | Home Assistant's app store, from this repository |
| **Aeolus Wi-Fi Manager** (an integration) | Your access points, alerts and client counts as entities, for dashboards and automations, and who is home if you turn that on. Read-only | The Marketplace, from [its own repository](https://github.com/WiFiGUY512/aeolus-homeassistant-integration) |

Want a look first? [The guided demo](https://wifiguy512.github.io/aeolus/tour.html) is a made-up hotel's Wi-Fi, in your browser, with nothing to install.

[![The manager's overview page, in the demo's made-up hotel: five access points up, 24 clients, one failed join and one alert.](https://wifiguy512.github.io/aeolus/hotel-overview.png)](https://wifiguy512.github.io/aeolus/tour.html)

**This is an early version.** Try it with a spare access point first. What was tested, and what was not, is at the end of this page.

## What you need

- Home Assistant OS or Supervised, on a 64-bit machine (amd64 or aarch64), for the app. The integration works on any Home Assistant.
- One or more access points running OpenWrt 24.10 or later, on a network that reaches Home Assistant on TCP port 8443.
- Each access point's root password, if it has one: once, to add it.

## Install the manager

[![Add this repository to your Home Assistant.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=@REPO_URL_ENCODED@)

Or by hand: **Settings > Apps > Install app**, the menu's **Repositories**, and add `@REPO_URL@`.

1. Install **Aeolus Wi-Fi Manager**.
2. On its **Configuration** tab, set an admin password of at least 12 characters.
3. Start it, and look at the **Log** tab: it says the address access points are told, the manager's certificate fingerprint, and a line that joins an access point by hand, if you would rather.
4. Select **Open Web UI**, then **Open the manager** at the top, and sign in as `admin`.
5. Open **New APs**. It lists the OpenWrt access points on your network: click **Adopt** beside one, and pick a site.

The app's **Documentation** tab has the rest: checking the certificate, adding an access point, backups, moving to another machine.

Give Home Assistant a fixed address first (a DHCP reservation will do). Each access point keeps the address it joined at.

## The integration

[Aeolus Wi-Fi Manager for Home Assistant](https://github.com/WiFiGUY512/aeolus-homeassistant-integration) shows your access points, alerts and client counts as entities, and has two automations ready to import. It only reads. It is installed from Home Assistant's Marketplace, and its page has the steps.

## In the sidebar: viewing only

Turn on **Show in sidebar** and Aeolus is in Home Assistant's sidebar: access points, clients and alerts, to look at. To change anything, **Open the manager** at the top of those pages opens the manager itself, on its own port, with its own certificate and sign-in.

It only shows, on purpose. Pages that Home Assistant shows inside its own are served from Home Assistant's own address, together with every other app's and every custom card's, and a script in any of them could act as whoever was signed in to the manager there. A Wi-Fi manager holds every network's passphrase. So Home Assistant gets a look, and no more.

## Bluetooth

An access point that has a Bluetooth radio can lend it to Home Assistant as a Bluetooth proxy, as an ESP32 does: set **Bluetooth for Home Assistant** on for it in Aeolus, in Locations, under System, and add the access point in Home Assistant under **ESPHome**, by its address. Tried on one model so far, the Arista C-360. It listens and scans; it makes no connections.

## What was tested

| | |
|---|---|
| The app on Home Assistant OS 18.4, a virtual machine, x86-64 | Install, first start, restarts, the watchdog, backup, restore, replacement, update and back: passed |
| The app from this repository | On the same virtual machine, with v0.433.0: this repository added, the app installed with its image pulled, and started: passed. Then updated to v0.434.0 from this repository, and, removed with its data, restored from Home Assistant's backup: passed, with the same certificate each time. Neither release changes what the manager keeps |
| The app's image on arm64 | Passed **under emulation**. Not yet on a Raspberry Pi or any arm64 hardware |
| The integration | Home Assistant's test harness, on Home Assistant 2026.2 and 2026.10, and Home Assistant's core against a real manager: passed. Not yet installed from the Marketplace into a running Home Assistant by its author |
| With an access point | Once: an Arista C-200 joined to the app's manager with the one line, adopted, a network and a guest network on its own VLAN broadcast, a PC on each. Home Assistant's core then showed the access point, counted the client, and saw the access point go down and come back: passed. One access point, one make, one client |
| **New APs** in the app | It finds OpenWrt devices on real networks, from Home Assistant OS in a virtual machine: passed. Adopting one with a click has been tried with a manager outside Home Assistant, not yet from the app |
| Presence | That one client showed as home, on its access point. Leaving, and more than one client, in Home Assistant's test harness only, with made-up clients |
| The manager itself | In daily use on the author's own network, on Arista, OpenWrt One and Netgear access points |

The full list, with versions, and what is still untested: [the test matrix](https://github.com/WiFiGUY512/aeolus/blob/main/docs/home-assistant-tests.md).

If you try it, say how it went: [issues](https://github.com/WiFiGUY512/aeolus/issues).

## Security

- The manager makes its own certificate. Check its fingerprint the first time, as the app's Documentation says. Access points check it every time.
- The app runs unprivileged, on one port, and the manager in it does not run as root.
- Home Assistant is given a token that can only read, and removing the integration revokes it.
- Found a security problem? Report it privately, from the **Security** tab of [WiFiGUY512/aeolus](https://github.com/WiFiGUY512/aeolus/security).

This repository is made from each Aeolus release by a script; the source, and where to send changes, is [WiFiGUY512/aeolus](https://github.com/WiFiGUY512/aeolus), under `deploy/homeassistant`.
