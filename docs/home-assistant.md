# Aeolus on Home Assistant

Two pieces, each of use without the other:

- **The app** runs the manager on Home Assistant OS, on its own port, and shows it in Home Assistant's sidebar to look at ([0464](decisions/0464-in-home-assistants-sidebar-viewing-only.md)). Its guide is [the app's Documentation page](../deploy/homeassistant/aeolus/DOCS.md); how it is made, and what was run on a real Home Assistant, is [0458](decisions/0458-a-home-assistant-app.md).
- **The integration** shows a manager's access points, alerts and client counts in Home Assistant, read-only, and who is home where that is turned on: [its guide](../deploy/homeassistant/INTEGRATION.md), [0460](decisions/0460-a-read-only-home-assistant-integration.md) and [0462](decisions/0462-who-is-home-only-where-it-is-turned-on.md). The manager it watches can run anywhere: the app, [a container](container.md), or [the installer or Proxmox script](install.md#1-the-manager).

**Each is installed from a repository of its own** ([0468](decisions/0468-the-integration-is-aeolus-wifi-manager.md)). The app: add [`WiFiGUY512/aeolus-homeassistant`](https://github.com/WiFiGUY512/aeolus-homeassistant) in Home Assistant's app store. The integration: add [`WiFiGUY512/aeolus-homeassistant-integration`](https://github.com/WiFiGUY512/aeolus-homeassistant-integration) in the Marketplace, or in HACS before Home Assistant 2026.11. Each front page has the steps. The app's image is pulled ready-built, for amd64 and arm64, from GitHub's registry, where the manager's own image is too: [0459](decisions/0459-where-the-images-and-the-app-are-published.md) says how each is made from a release's own files, and how to check where one came from.

This is an early version. Try it on a spare Home Assistant and a spare access point first.

Why Home Assistant's sidebar shows the manager and does not manage it, and how an access point's Bluetooth radio is lent to Home Assistant: [0461](decisions/0461-the-manager-in-home-assistants-sidebar-looked-into.md), [0464](decisions/0464-in-home-assistants-sidebar-viewing-only.md) and [0156](decisions/0156-an-aps-bluetooth-radio-lent-to-home-assistant.md).

## The app from a release file, without the repository

For a release that is not in the repository yet, or a Home Assistant that reaches no registry. You need the release files of one release for both architectures, with their `SHA256SUMS`, as [Getting started](getting-started.md#1-fetch-the-manager) fetches them, and a checkout of that release's source.

```sh
sh deploy/homeassistant/make.sh --from <the folder with the release files> --out <a new folder>
```

It checks each file against `SHA256SUMS` and makes a Home Assistant repository in the new folder, with the app in `aeolus/`: 66 MB, the manager for both architectures inside.

Copy `aeolus/` into Home Assistant's local apps folder (the `addons` share, with the Samba or SSH app; on the host it is `/mnt/data/supervisor/apps/local`). Then **Settings > Apps > Install app**, the menu's **Check for updates**, and **Aeolus Wi-Fi Manager** is under **Local apps**. Home Assistant builds it on the device, which fetches the base image, `jq` and `curl` and nothing else. From there, follow the app's **Documentation** tab.

`sh deploy/homeassistant/check.sh <image>` takes the app's image through its first start, its refusals and a restore, without Home Assistant: see its first lines.

## The integration by hand, without the Marketplace

Copy `deploy/homeassistant/custom_components/aeolus_wifi_manager` into the `custom_components` folder of Home Assistant's configuration, restart Home Assistant, and follow [its guide](../deploy/homeassistant/INTEGRATION.md) from "Before you add it".

## What was run, and what was not

[The test matrix](home-assistant-tests.md) has every row, with versions, and what is untested or blocked. In short, on 2026-12-20:

- The app: installed, started, restarted, watched, backed up, restored, replaced, updated and rolled back on Home Assistant OS 18.4 in a virtual machine (x86-64). On arm64, under emulation only.
- The integration: Home Assistant's test harness, on Home Assistant 2026.2 and 2026.10; Home Assistant's own validator; and Home Assistant's core against a real manager over the network. Not yet seen in a running Home Assistant's pages.
- With an access point, once: an Arista C-200 joined to the app's manager with the one line, adopted, and given a network and a guest network on its own VLAN, with a PC as the client on each. Home Assistant's core, against that manager, showed the access point and its client count, the client as home, and the access point going down and coming back. One access point of one make, and one client; a client leaving, and more than one, were tested with made-up clients only.
- No second access point of another make was joined, nothing was done from the manager's pages by a person, and nothing ran on a Raspberry Pi.

And on 2026-12-22, with v0.433.0:

- The images, built by GitHub's runner for amd64 and arm64: pulled signed out and checked on x86-64, the manager's from v0.432.0 to v0.433.0 and back. The arm64 images were built, and run by nobody.
- The app from the repository: added to the same Home Assistant OS virtual machine's store, installed with its image pulled and not built, and started. With v0.434.0 the same day: the app updated from 0.433.0 to 0.434.0 through the repository, and, removed with its data, restored from Home Assistant's backup; each time the same certificate, and the admin signs in. Home Assistant's pages were not tried, and the integration was not installed through HACS.
