# Aeolus Wi-Fi Manager for Home Assistant

See your Wi-Fi in Home Assistant: every access point, up or down, its clients, and the alerts of an [Aeolus](https://github.com/WiFiGUY512/aeolus) manager, as entities for dashboards and automations.

**It only reads.** It changes nothing on the manager or the access points, it refuses an account that could, and it talks to your manager directly, with no cloud.

Aeolus manages OpenWrt access points of different brands as one Wi-Fi network. It is self-hosted and open source ([AGPL-3.0](LICENSE)). **You need an Aeolus manager first.** It runs on Linux, in a container, or [as an app on Home Assistant OS](https://github.com/WiFiGUY512/aeolus-homeassistant). To look around with nothing installed, there is [a guided demo](https://wifiguy512.github.io/aeolus/tour.html).

## Install

[![Open this repository in the Marketplace.](https://my.home-assistant.io/badges/marketplace_repository.svg)](https://my.home-assistant.io/redirect/marketplace_repository/?owner=@REPO_OWNER@&repository=@REPO_NAME@&category=integration)

Or by hand:

1. In **Settings > Marketplace**, search for **Aeolus Wi-Fi Manager**.
2. Install it, and restart Home Assistant if it asks.
3. **Settings > Devices & services > Add integration > Aeolus Wi-Fi Manager**.

On Home Assistant 2026.10 or older there is no Marketplace: search for it in HACS.

If the search does not find it, select **Add from link** in the Marketplace, or **Custom repositories** in HACS with the type **Integration**, and give `@REPO_URL@`.

It asks for the manager's address, your word that the certificate it shows is your manager's, and an Aeolus account whose only role is **viewer**. It keeps a token, never the password. [INTEGRATION.md](INTEGRATION.md) has every entity, and what each step is for.

If you installed the earlier integration, whose domain was `aeolus`: remove its entry under **Devices & services**, remove the integration, restart, and install this one.

## What you get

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
