# Aeolus on Home Assistant

Two pieces, each of use without the other:

- **The app** runs the manager on Home Assistant OS. It is opened with **Open Web UI**, on its own port. Its guide is [the app's Documentation page](../deploy/homeassistant/aeolus/DOCS.md); how it is made, and what was run on a real Home Assistant, is [0458](decisions/0458-a-home-assistant-app.md).
- **The integration** shows a manager's access points, alerts and client counts in Home Assistant, read-only, and who is home where that is turned on: [its guide](../deploy/homeassistant/INTEGRATION.md), [0460](decisions/0460-a-read-only-home-assistant-integration.md) and [0462](decisions/0462-who-is-home-only-where-it-is-turned-on.md). The manager it watches can run anywhere: the app, [a container](container.md), or [the installer or Proxmox script](install.md#1-the-manager).

**Neither is published yet.** There is no repository to add in Home Assistant and no image to pull: [0459](decisions/0459-where-the-images-and-the-app-are-published.md) says where both will be. Until then they are tried from a release file, as below. This is for trying on a spare Home Assistant and a spare access point.

Why the manager is not in Home Assistant's sidebar, and how an access point's Bluetooth radio is lent to Home Assistant: [0461](decisions/0461-the-manager-in-home-assistants-sidebar-looked-into.md) and [0156](decisions/0156-an-aps-bluetooth-radio-lent-to-home-assistant.md).

## Trying the app from a release file

You need the release files of one release for both architectures, with their `SHA256SUMS`, as [Getting started](getting-started.md#1-fetch-the-manager) fetches them, and a checkout of that release's source.

```sh
sh deploy/homeassistant/make.sh --from <the folder with the release files> --out <a new folder>
```

It checks each file against `SHA256SUMS` and makes a Home Assistant repository in the new folder, with the app in `aeolus/`: 66 MB, the manager for both architectures inside.

Copy `aeolus/` into Home Assistant's local apps folder (the `addons` share, with the Samba or SSH app; on the host it is `/mnt/data/supervisor/apps/local`). Then **Settings > Apps > Install app**, the menu's **Check for updates**, and **Aeolus Wi-Fi Manager** is under **Local apps**. Home Assistant builds it on the device, which fetches the base image, `jq` and `curl` and nothing else. From there, follow the app's **Documentation** tab.

`sh deploy/homeassistant/check.sh <image>` takes the app's image through its first start, its refusals and a restore, without Home Assistant: see its first lines.

## Trying the integration

Copy `deploy/homeassistant/custom_components/aeolus` into the `custom_components` folder of Home Assistant's configuration, restart Home Assistant, and follow [its guide](../deploy/homeassistant/INTEGRATION.md) from "Before you add it".

## What was run, and what was not

[The test matrix](home-assistant-tests.md) has every row, with versions, and what is untested or blocked. In short, on 2026-12-20:

- The app: installed, started, restarted, watched, backed up, restored, replaced, updated and rolled back on Home Assistant OS 18.4 in a virtual machine (x86-64). On arm64, under emulation only.
- The integration: Home Assistant's test harness, on Home Assistant 2026.2 and 2026.10; Home Assistant's own validator; and Home Assistant's core against a real manager over the network. Not yet seen in a running Home Assistant's pages.
- With an access point, once: an Arista C-200 joined to the app's manager with the one line, adopted, and given a network and a guest network on its own VLAN, with a PC as the client on each. Home Assistant's core, against that manager, showed the access point and its client count, the client as home, and the access point going down and coming back. One access point of one make, and one client; a client leaving, and more than one, were tested with made-up clients only.
- No second access point of another make was joined, nothing was done from the manager's pages by a person, and nothing ran on a Raspberry Pi.
