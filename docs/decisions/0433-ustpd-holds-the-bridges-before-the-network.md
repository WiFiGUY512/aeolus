# 0433. ustpd holds the bridges' spanning tree before the network

- Status: Accepted (Griff asked for the fix, 2026-12-10)
- Date: 2026-12-10
- Proposed by: Griff, from the build 258 flashes. Written up by Claude
- Refines: 0248 (packages back before the network), 0095 (spanning tree on the AP's bridge)

## Context

- **On the first boot after the sysupgrade from -239 to -258 (2026-12-07), both household C-360s logged `br-lan: failed to start userspace STP (64512)`.** That was the Garage (.167) and the Living Room (.138).
  - On the Living Room, early put back 18 packages at 21.45 s, and the kernel's line came at 23.71 s.
  - Both ended right: `stp_state` 2 (userspace) and ustpd running. Before that, the kernel ran its own STP for a while.
  - The Garage's next boot, a plain one, did not show it. Nor did the C-260's sysupgrade boot, though its spanning tree settings are the same (`stp '1'`, `stp_proto 'rstp'`).
- **How a bridge's spanning tree reaches ustpd** (netifd `bridge.c`, ustp `ubus.c`, 2026-12):
  - netifd sends a bridge's settings (name, protocol, times, priority) to everyone watching `network.device`. Then it creates the bridge with STP on.
  - The kernel then runs `/sbin/bridge-stp br-lan start`, which is `ubus call ustp bridge_state`.
    - ustpd says yes only if it already holds that bridge's settings.
    - Otherwise it answers "not found", and the kernel runs its own 802.1D STP.
  - ustpd looks for `network.device` when it starts, then once a second until it is there.
    - Once ustpd watches, it calls netifd's `stp_init`.
    - netifd then sends each bridge's settings again and turns its STP off and on, so the kernel asks ustpd again.
- **64512 is exit 252: ustpd was up, but held nothing of br-lan.**
  - When a call fails and stderr is not a terminal, ubus's command line exits with the status negated. 252 is −4, ubus's "not found", from ustpd's `bridge_state`.
  - If ustpd had not been on ubus at all, the lookup would have failed with exit 4 (1024).
- **So the trouble is when ustpd starts, not whether it starts.**
  - early starts it at S11, before netifd (S20). apk's own install script enables and starts it too.
  - Started that early, ustpd watches netifd only up to a second after netifd is up, and netifd creates its bridges sooner. It is a race, which the C-260 happened to win.
  - On a plain boot, ustpd starts at S50, after netifd is up, so it watches at once.
- **The other causes looked at do not fit:**
  - The init script was enabled: apk's install script enables it, and the link's time is that boot's.
  - procd did not hold the start back: ustpd answered.
  - There is nothing else behind 252.
- **So making sure ustpd runs and answers before early returns would not be enough.** It already did both.

## Decision

- **early gives ustpd each bridge's spanning tree settings before the network starts.**
  - Once early has started ustpd, it waits up to 5 s for ustpd on ubus.
  - Then it calls `ustp add_bridge` for each bridge netifd will hand to ustpd: a device section of type bridge, with `stp` on and `stp_kernel` off.
- **The settings are the ones netifd sends:**
  - the name;
  - `stp_proto`, where it is set;
  - `forward_delay`, `hello_time` and `max_age`;
  - `ageing_time`, where it is set;
  - `priority`.
  - Where the config sets none, netifd's defaults: 8, 1, 10 and 0x7000. A priority above 0xffff is left to netifd's default, as netifd leaves it.
- **If ustpd is not up within 5 s, or will not take the settings, early says so and goes on.** The kernel then runs spanning tree until ustpd watches, as before.

## Consequences

- **After a sysupgrade, the kernel hands a bridge's spanning tree to ustpd as netifd creates it.** No "failed to start userspace STP" line, and no stretch of the kernel's 802.1D on the uplink, whose ports would wait twice the forward delay (0095).
- **netifd still starts spanning tree anew once ustpd watches,** within a second of the bridge's creation.
  - This is ustpd's `stp_init`, which happens wherever ustpd comes up after a bridge.
  - RSTP starts again with the same settings, on a bridge a second old.
- **The settings ustpd holds first come from the config, not from netifd.** They can differ only if netifd changes its defaults, and netifd's own replace them within that second.
- **A plain boot is as before:** early does nothing.
- **A bridge in an interface section (the old syntax) is not given to ustpd.** Aeolus renders spanning tree only on device sections (0095).
- **early can take up to 5 s longer,** but only when ustpd fails to come up.

## Status of this

- **Covered in the package script's tests** (`TestPackagesEarlyGivesUstpdItsBridges`), which fail without the fix:
  - ustpd is started, waited for, and given br-lan's settings and another bridge's own, in that order, before the network.
  - It is not given a bridge with `stp_kernel`, a bridge without STP, or a device that is no bridge.
  - If ustpd is not up, early says so, gives nothing and finishes. If ustpd is not enabled, early does not wait for it.
- **Checked read-only on the Living Room C-360 (2026-12-10):**
  - Under its BusyBox ash, the new code reads br-lan's settings as exactly what netifd holds for it: forward_delay 8, hello_time 2, max_age 10, priority 28672, rstp.
  - The live ustpd's `add_bridge` takes those fields.
- **Not yet seen on an AP through a sysupgrade.** That needs a flash, which is Griff's call.
  - **The bench test:** an AP with `uplink.stp` on, on an agent release with this fix, in a self-ending maintenance window. Sysupgrade it. Or, without a flash, do as 0248's test did: take ustp out (`apk del ustp`), take restore's done mark away (`/usr/lib/aeolus/packages`) and reboot.
  - **Then check:**
    - `dmesg` has "ustpd holds the spanning tree settings of br-lan before the network comes up" and no "failed to start userspace STP".
    - `/sys/class/net/br-lan/bridge/stp_state` is 2.
  - The old code lost the race on two of three sysupgrade boots, so do the reboot form a few times.
