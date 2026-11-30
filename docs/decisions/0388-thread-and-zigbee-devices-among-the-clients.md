# 0388. Thread and Zigbee devices among the clients

- Status: Accepted (Griff, 2026-11-15: "we need some clients for zigbee and thread too"; and "can we also have a thread and zigbee networks 'heard' not like a rogue but see the devices and what they are doing rather than a black box")
- Date: 2026-11-15
- Proposed by: Griff. Written up by Claude
- Refines: 0386 (every radio under Radios, every network under Networks), 0379 (an AP's Thread and Zigbee radio, shown)

## Context

- **0386 put the radios beside the Wi-Fi's under Radios, and their networks under Networks.** Their devices were nowhere: Clients had the Wi-Fi's, and the Bluetooth devices heard (0157).
- **What an AP knows of those devices today:**
  - **Thread:** its border router's neighbours, the children and routers it hears itself, each by its addresses, its role, when it was heard and how strongly. The firmware says them with the radio's state (0379). A device further in the mesh, behind another router, the AP does not say; nor a device's name, which it registers with the border router.
  - **Zigbee:** nothing. The AP is the radio of a coordinator that runs in the home hub: the hub's software knows the devices, and the AP passes what they say without reading it.
- **What is on the air near an AP,** the Thread and Zigbee networks that are not its own, an AP does not say at all yet.

## Decision

- **Clients has a part for Thread and one for Zigbee,** on a folder's page beside Bluetooth, and on the page of an AP that has the radio.
- **Thread:** the devices the border routers here hear, each with the network, its addresses, its role, when it was heard and its signal, and on a folder's page which AP heard it. With none, it says why: no border router, no network on it yet, or alone on its network.
- **Zigbee:** that the devices are the home hub's to list, and for each AP with the radio, whether its coordinator is ready and which hub is connected.

## Consequences

- **A Thread device shows once for each border router that hears it.**
- **Zigbee's part lists no device.** It says where they are, which is more than nothing and less than was asked.

## Not done, and what each waits on

- **A Thread device's name and what it offers, and the devices behind other routers:** the border router has them (what devices register with it, and the mesh's own tables). The radio's firmware has to say them in what it reports.
- **Zigbee's devices:** from the hub, which means Aeolus reading Home Assistant with a key someone gives it, as it reads a DNS server's log (0154) or the switches (0168).
- **The Thread and Zigbee networks heard near an AP,** not its own: the radio can look for them, off its own channel for a moment, as a Wi-Fi radio scans. The firmware has to offer the look and its results.
- **What a device is doing,** frame by frame: the radio serves two networks and cannot also listen to everything; and what it would hear is sealed but for the addresses.

## Checked

- **In the UI, against seeded reports:** the two parts on a folder's Clients and an AP's, with two Thread devices heard by one AP, and the Zigbee radio's half.
- ESLint over every script.
