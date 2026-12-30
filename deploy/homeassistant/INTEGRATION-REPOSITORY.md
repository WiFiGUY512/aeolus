# Aeolus Wi-Fi Manager for Home Assistant

**Enterprise Wi-Fi. On your terms.**

Aeolus runs the Wi-Fi of your OpenWrt access points as one network, whoever made them, and **it installs inside Home Assistant**. It is self-hosted and open source ([AGPL-3.0](LICENSE)), with no cloud, no outside account and no license to buy.

[![The Aeolus manager's overview page, in the demo's made-up hotel: five access points up, 24 clients, one failed join and one alert.](https://wifiguy512.github.io/aeolus/hotel-overview.png)](https://wifiguy512.github.io/aeolus/tour.html)

*The manager, in [the guided demo](https://wifiguy512.github.io/aeolus/tour.html): a made-up hotel's Wi-Fi, in your browser, with nothing to install.*

What Aeolus does:

- **Networks, set once:** WPA2 and WPA3, Personal and Enterprise, and per-user keys, on VLANs. Every access point of a site gets them.
- **Roaming and band steering:** 802.11r, k and v.
- **Channels and power,** planned by the access points themselves.
- **Every client:** how it joined, how long each step took, and why it left.
- **Tests and alerts:** each access point tests DHCP, the gateway and DNS on every network.

Your access points keep serving Wi-Fi by themselves when the manager, or Home Assistant, is off.

## Two parts, both in Home Assistant

| | What it does | Installs from |
|---|---|---|
| **1. The app** | Aeolus itself, the manager: everything above. It opens in its own browser tab | Home Assistant's app store |
| **2. This integration** | Shows your access points, clients and alerts in Home Assistant, for dashboards and automations. It only reads | The Marketplace, on this page |

The Marketplace does not install apps, so the app has [a repository of its own](https://github.com/WiFiGUY512/aeolus-homeassistant).

## 1. Install the manager

On Home Assistant OS or Supervised, on a 64-bit machine:

[![Add the Aeolus app repository to your Home Assistant.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2FWiFiGUY512%2Faeolus-homeassistant)

Then install **Aeolus Wi-Fi Manager** from the app store, set a password on its **Configuration** tab, and start it. [The app's page](https://github.com/WiFiGUY512/aeolus-homeassistant) has the steps, and how an access point joins.

**Rather have it outside Home Assistant?** It also runs on [a Linux host, a virtual machine, a Proxmox container](https://github.com/WiFiGUY512/aeolus#getting-started) or as [a container image](https://github.com/WiFiGUY512/aeolus/blob/main/docs/container.md). The integration works the same with any of them. If you have a manager already, go on to step 2.

## 2. Install this integration

[![Open this repository in the Marketplace.](https://my.home-assistant.io/badges/marketplace_repository.svg)](https://my.home-assistant.io/redirect/marketplace_repository/?owner=@REPO_OWNER@&repository=@REPO_NAME@&category=integration)

Or by hand:

1. In **Settings > Marketplace**, search for **Aeolus Wi-Fi Manager**.
2. Install it, and restart Home Assistant if it asks.
3. **Settings > Devices & services > Add integration > Aeolus Wi-Fi Manager**.

On Home Assistant 2026.10 or older there is no Marketplace: search for it in HACS.

If the search does not find it, select **Add from link** in the Marketplace, or **Custom repositories** in HACS with the type **Integration**, and give `@REPO_URL@`.

It asks for the manager's address, your word that the certificate it shows is your manager's, and an Aeolus account whose only role is **viewer**. It keeps a token, never the password. It changes nothing on the manager or the access points, refuses an account that could, and talks to your manager directly. [INTEGRATION.md](INTEGRATION.md) has every entity, and what each step is for.

If you installed the earlier integration, whose domain was `aeolus`: remove its entry under **Devices & services**, remove the integration, restart, and install this one.

## What the integration adds

- **For the manager:** whether anything needs attention, how many access points there are and how many are down, Wi-Fi clients on now, critical alerts and warnings, and an event for each new alert.
- **For each access point:** connected, needs attention, settings applied, clients, and firmware.
- **Who is home**, only if you turn it on, in the integration's **Configure**. You then choose which clients to follow.

Two automations, ready to import:

| | |
|---|---|
| **An access point is down**, and back | [![Import this blueprint.](https://my.home-assistant.io/badges/blueprint_import.svg)](https://my.home-assistant.io/redirect/blueprint_import/?blueprint_url=@REPO_URL_ENCODED@%2Fblob%2Fmain%2Fblueprints%2Fautomation%2Faeolus%2Faccess_point_down.yaml) |
| **A new alert** | [![Import this blueprint.](https://my.home-assistant.io/badges/blueprint_import.svg)](https://my.home-assistant.io/redirect/blueprint_import/?blueprint_url=@REPO_URL_ENCODED@%2Fblob%2Fmain%2Fblueprints%2Fautomation%2Faeolus%2Fnew_alert.yaml) |

[examples/](examples) has a dashboard view to start from.

## What was tested

**This is an early version.** It passes its tests in Home Assistant's test harness, on Home Assistant 2026.2 and 2026.10. Home Assistant's core has also run it against a real manager with one access point and one client: it counted the client, and saw the access point go down and come back. Its author has not yet installed it from the Marketplace into a running Home Assistant. [The test matrix](https://github.com/WiFiGUY512/aeolus/blob/main/docs/home-assistant-tests.md) has the rest.

If you try it, say how it went: [issues](@REPO_URL@/issues).

This repository is made from each Aeolus release by a script; the source, and where to send changes, is [WiFiGUY512/aeolus](https://github.com/WiFiGUY512/aeolus), under `deploy/homeassistant`.
