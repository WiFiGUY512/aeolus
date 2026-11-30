# 0389. A Thread network, device by device

- Status: Accepted (Griff, 2026-11-15: "can we also have a thread and zigbee networks 'heard' not like a rogue but see the devices and what they are doing rather than a black box")
- Date: 2026-11-15
- Proposed by: Griff. Written up by Claude
- Refines: 0388 (Thread and Zigbee devices among the clients), 0379 (an AP's Thread and Zigbee radio, shown)

## Context

- **0388 listed what a border router hears itself:** its neighbours, by their addresses. Not a device's name, nor what it is, nor a device behind another router.
- **The border router knows more, and asking it costs the radio nothing.** The radio's firmware, asked on 2026-11-15, added a second read-only call, `iot-radio thread`: the network's routers, the AP's own children, what devices have registered with the border router (each by the name it gave and what it offers, as a Matter device's `_matter._tcp`), and the prefixes the border router announces. No key and no dataset is in it.
- **What is on the air and not the AP's own stays unseen.** One radio serves Thread and Zigbee: a look across the channels takes it off both for seconds, and the firmware's own trial of two kinds of look hung the radio on a unit with live networks (Thread down for two and a half minutes). No look is asked for until its side has proven a gentle one on a bench.

## Decision

- **The agent asks the call at each state report,** where the AP's Thread side is on, and reports it as `iot_thread`: the fields the manager knows, each of its kind, lists cut at 64, and nothing else. A border router that gave no answer says only that.
- **The manager takes it whole or leaves it out,** as the radio's state (0379): the firmware shapes it, and no AP's report is refused for it.
- **Clients, Thread, shows it where an AP says it:**
  - **the devices registered with the border routers here,** each by its name, what it offers, and its addresses;
  - **the mesh,** its routers and the border routers' children: addresses, link quality, signal where the AP hears it itself, when it was heard, and a child that sleeps said so.
- **Where an AP's firmware has not the call,** the neighbours it hears are listed as before (0388).

## Consequences

- **A device's name and its place in the mesh are listed apart.** It registers under an address the mesh's tables do not have, so the two cannot be joined for certain.
- **Of what a service says of itself, the keys alone are passed on,** by the firmware's choice: never the values.
- **A router is listed by each border router that knows the network,** its own row marked.

## Not done

- **The Thread and Zigbee networks heard near an AP:** not until the firmware offers a look that is proven not to cost the networks more than a moment. Nothing in Aeolus can ask for one.
- **Zigbee's devices:** from the home hub, with a key someone gives the manager (0388).
- **What a device sends, frame by frame.**

## Checked

- **The agent's reading,** with the CI's ucode and on two APs (OpenWrt 25.12.5 and the port's main build) to the same output: the firmware's real reply with the AP alone on its network; one with a second router, two children and two registrations; a border router that gave no answer; and one shaped as it should not be, from which a field of the wrong kind, a row with no address, a second line in a name, a 65th child and a network key are each left out.
- **On the lab's C-460, before its release:** its real reply read by the new module: leader, its own router's row, taking registrations, both prefixes.
- **The manager:** the part kept with a report, and one badly said left out and said; sixteen ways it may be badly said, each refused.
- **In the UI, against a seeded report:** a registered Matter device and the mesh's three rows, on a folder's Clients and an AP's.
