# 0473. An AP stuck on its network lock restarts itself

- Status: Accepted (Griff, 2026-12-29: "lets make sure it never gets stuck, I dont see a readson to alert for it")
- Date: 2026-12-29
- Proposed by: Griff and Claude, from the Gate AP's night. Written up by Claude

## Context

- **A driver can keep the kernel's network lock (rtnl) for ever.** On 2026-12-29 the Gate AP's 2.4 GHz radio (mt7603e, Linux 6.12) stopped answering its driver at 3:36 AM. hostapd, `iw`, rpcd and three of the agent's daemons waited on the lock until Griff had the AP restarted at 12:36 PM.
- **Nothing on the AP can end it:** what holds the lock cannot be killed.
- **OpenWrt's watchdog does not see it.** procd goes on feeding it.
- **The agent and the prober used all of the CPU meanwhile,** reading `carrier`: this kernel tries such a read again at once while the lock is held.

## Decision

**The agent's daemons do not spin.** `aeolus.uplink` tells a link by `operstate`, which needs no lock, and reads speed and duplex once a link. A test holds the rest of the agent to it.

**`aeolus-unstick` restarts the AP.** It is a service of the agent's, in plain shell, and uses nothing that waits on the lock itself.

- **Once a minute a child reads the speed of the AP's Ethernet ports,** which needs the lock. It has ten seconds, and is then killed.
- **After five minutes without one answer, the AP is restarted.** One answer starts the count again.
- **The restart is the kernel's own (sysrq),** after what is not written yet is given ten seconds. An ordinary restart stops the network first, which waits on the lock.
- **What the kernel says of who waits on what is kept** in `/etc/aeolus/unstuck`, for whoever mends the driver, and the time before that in `unstuck.1`.
- **In the first hour after such a restart the next takes half an hour.** A fault that is there at every start leaves the AP reachable between restarts.
- **In a test window (0344) it does not restart the AP** until the window ends: its owner may be looking at the fault.

- **While an image is written to flash by hand** (`mtd`, `dd` and such), it waits half an hour at most. An upgrade needs no such care: OpenWrt stops every service, this one too, before it writes.

**There is no alert.** The AP's own log says what it did.

## Consequences

- **A hang such as the Gate AP's costs about seven minutes** in place of a night.
- **Every client of the AP is dropped by the restart,** those on a radio that still worked too. With the lock stuck none of them could roam or join.
- **A fault that keeps the lock five minutes and would then have ended by itself** is a restart too. None is known: the longest the porting session has seen is about a minute, a radio's firmware recovery with many stations.
- **Not covered:**
  - a radio that stops sending while the lock is free (B259);
  - an AP whose Ethernet ports say no speed at all: it is not looked at;
  - the driver's fault itself, which is the port's or OpenWrt's to mend.

## Checked

- With the lock really held on Linux 6.6: the look is noticed, its child killed, and the restart ordered (the order went to a file).
- On six APs, Linux 6.12 and 6.18, with the restart taken out: every look answered within a second.
- `TestUnstick`: each rule above, by a stand-in clock.
- **Not tried:** the whole of it on an AP that hangs. The same sysrq restart is what ended the Gate AP's hang.
