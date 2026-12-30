# 0467. Taking the agent off an AP

- Status: Proposed. The AP's half is built and tested without an AP; nothing of it has run on one
- Date: 2026-12-22
- Proposed by: Claude, from the beta invite for the Home Assistant app (0458), which has to tell a person trying Aeolus that the only way back is an OpenWrt backup made before joining, a reset and a restore
- Refines: 0038 (`remove-ap`), 0080 (`aeolus-setup`), 0083 (installing from the manager), 0069 (packages through the manager), 0137 (the AP's own networks that Aeolus's take the place of)

## Context

A person joins an AP with one line. There is no line that undoes it. The manager's `remove-ap` (0038) takes the AP out of the tree and revokes its token; on the AP nothing changes, and the agent, told `401`, enrolls again and waits in New APs.

### What the join puts on an AP

| What | Where | Put there by |
| --- | --- | --- |
| The agent's programs, modules, init scripts, hotplug scripts, sysupgrade keep list | `/usr/sbin/aeolus-*`, `/usr/libexec/aeolus-*`, `/usr/share/ucode/aeolus/`, `/etc/init.d/aeolus`, `aeolus-early`, their `/etc/rc.d` links, `/etc/hotplug.d/*/*aeolus*`, `/lib/upgrade/keep.d/aeolus` | `install.sh`, the manager's installer (0083), the `aeolus-agent` package, and every agent update since (0079) |
| LuCI's Aeolus page, where LuCI is | `/www/luci-static/resources/view/aeolus/`, its menu and ACL files, `/lib/upgrade/keep.d/luci-app-aeolus` | the installer |
| What the agent keeps | `/etc/aeolus/` (token, the manager's certificate, the running version, per-user keys' version, copies of packages for after a sysupgrade, the bundle before the last update), `/etc/config/aeolus`, `/usr/lib/aeolus/` | `aeolus-setup`, the agent |
| What it leaves as it runs | `/var/run/aeolus*`, `/tmp/aeolus-*` | its daemons |
| The manager trusted for downloads | `/etc/ssl/certs/aeolus-manager.crt`, `/etc/apk/ca.pem` (ca-bundle's with the manager's) | `aeolus-packages` |
| The feeds pointed at the manager | `/etc/apk/repositories.d/distfeeds.list` or `/etc/opkg/distfeeds.conf`, and `/etc/apk/repositories.d/aeolus-kmods.list` | `aeolus-packages` (0069, 0171) |
| Packages | usteer, snmpd-ssl, vxlan, kmod-nft-bridge, kmod-veth, udebugd, ucode modules; on demand ustp and tcpdump-mini; and **the full wpad in place of the image's wpad-basic** | `aeolus-packages`; their names in `/etc/aeolus/packages` |
| The manager's SSH key, and those set in the manager | `/etc/dropbear/authorized_keys` | the agent (0197) |
| The manager's name on dnsmasq's `rebind_domain` | `/etc/config/dhcp` | `aeolus-enroll`, the renderer |
| **The AP's config** | `/etc/config/` `wireless`, `network`, `firewall`, `system`, `dhcp`, `usteer`, `snmpd`, `iot-radio`: sections named `aeolus_`, the radio options a setting names, the uplink bridge's VLANs and spanning tree, the time zone and time servers | the renderer, once the AP is adopted |
| What it turns off or adds to in the image's own | the port's `dfs-look`, stopped and kept from starting where RRM moves the channels (0261), noted in `/etc/aeolus/dfs-look-off`; the fleet's SSIDs and BSSIDs in airscan's trusted lists, `/etc/config/airscan` (0304), noted in `/etc/aeolus/airscan-trust.json` | the agent |
| Files that config names | `/etc/aeolus/*.nft`, which the firewall loads (a tunnel's MSS clamp, what a network's clients may reach, how fast they go, a portal's rules), and `/etc/aeolus-ft/`, the key holders of networks with 802.11r | the agent |

### What is kept of the AP's settings from before the join

Nearly nothing, today:

- `/etc/aeolus/removed/*.uci`: each of the AP's own Wi-Fi networks that one of Aeolus's took the place of, as it was (0137). Only those.
- `/etc/aeolus/backup/<package>`: each config as it was before the **last** apply, for the agent's own revert. The first apply's is the one from before the join, and the second apply writes over it.

So an AP that has joined cannot be given its old settings back by anything on it.

## Decision

### 1. What "uninstall" leaves the AP as

Both ends, and the person chooses. Which one is possible depends on when the AP joined.

- **The config Aeolus last gave it, with the agent gone.** The default, and possible today on every AP.
  - The AP goes on as an OpenWrt AP of its own: same networks, keys, VLANs, channels. Nothing of its network, its firewall or its Wi-Fi is reloaded, so no client is dropped and nothing can cut it off.
  - What the agent did for that config stops with it, and the run says which of these the AP was using: steering, channel and power tuning, a guest portal (new clients are not let on), per-user keys (frozen as they are), 802.11r neighbours (frozen), tunnels (up, unprobed, their ports unguarded), sign-in on Ethernet ports, and the transmit power and guard interval Aeolus set, which last until a radio next restarts. The list is a table in the script: one more is one more line.
  - The files that config names stay (`/etc/aeolus/*.nft`, `/etc/aeolus-ft/`), kept over a sysupgrade by a keep list of their own. Without them the firewall would load with a network's limits missing: a guest network Aeolus had closed to the LAN would be open.
  - What is the person's own and has no other copy stays too: `/etc/aeolus/removed/`, and the copy from before the join where there is one.
  - It is a place to stand, not to stay: the config rests on packages the join installed, and a sysupgrade brings none of them back. The run says so. From here a person sets the Wi-Fi up again in LuCI, or restores a backup of their own.
- **The settings from before the join.** With `-r`. Possible only where they were kept, so **`aeolus-setup` now keeps them at an AP's first join**:
  - `/etc/aeolus/before-join.tar.gz`: all of `/etc/config` but Aeolus's own file, taken before the join changes anything. Root's alone, since it holds the old Wi-Fi keys. `/etc/aeolus/` is kept over a sysupgrade already. It is never sent to the manager.
  - `/etc/aeolus/before-join.packages`: the names of the packages the AP had.
  - Once: an AP with a token has joined before, its settings are Aeolus's already, and no copy is made. A copy is never written over.
  - Where the copy cannot be made (a full flash), the join goes on and says so.
  - `-r` puts back each config the renderer writes that the copy has, whole. Other files in the copy are left alone: they are not Aeolus's to turn back.
  - **An AP that joined before this is released has no copy.** `-r` says so, and names the two ways left: the default above, or `sysupgrade -r` with a backup of the person's own.

### 2. How it is run

- **On the AP: `aeolus-setup remove [-n] [-r [-w]] [-y]`**, which runs `/usr/libexec/aeolus-remove`.
  - `-n` says everything it would remove, change and leave, and changes nothing.
  - Without `-y` it shows the same and asks. With nobody to ask (a pipe, a script) it refuses unless `-y`.
  - The script needs no other file of the agent's and reads itself whole before it runs, so it can be piped to `sh` on an AP whose agent is older than it.
- **The manager only says so, for now.** Its Delete… already says the AP comes back to New APs unless Aeolus is taken off it first. It should name the line to run. One sentence in that dialog; not changed here.
- **Later, and its own decision: "Remove, and take the agent off".** The manager marks the AP as leaving; the AP hears it at its poll, runs the same script without `-r`, says it is done, and only then is its token revoked. Without `-r` because nobody is at the AP to see a restore fail. The script already steps out of the agent's procd service before it stops it, as `aeolus-packages` does.
- **The AP does not tell the manager it left.** The run says to remove it there too. An AP taken off without that shows as not heard from, which is true.

### 3. Packages, and an AP that is offline

- **The packages the join installed stay installed, in both modes.** The run names them.
  - Without `-r` the config that stays needs them.
  - The full wpad is never swapped back: that restarts every radio, and wpad-basic refuses a radio's whole config that asks for what it lacks. The full one runs any config the basic one ran.
  - With `-r`, the services among them that the AP did not have before the join (usteer, snmpd, ustpd) are stopped and disabled: nothing configures them any more, and usteer's own default steers every SSID.
  - They are OpenWrt's own packages from OpenWrt's own feeds. A person can remove them by hand; a sysupgrade removes them anyway.
- **The feeds, apk's `ca.pem`, the manager's certificate, its SSH key and its name on `rebind_domain` are turned back.** Only the manager's own SSH key goes: keys a person set through Aeolus are theirs, and taking them could lock them out.
- **The port's `dfs-look` is turned on again where the agent's note says the agent turned it off** (found on the bench, below: it stayed off). From the AP's next start, not at once: started now, it could move a channel under the run. One a person turned off has no note and stays off.
- **airscan keeps trusting the fleet's SSIDs and BSSIDs.** They are still the AP's neighbours, and its own networks' names. The agent's note of which entries were its own goes with `/etc/aeolus`; a person who wants them gone edits `/etc/config/airscan`.
- **A transmit power set in Aeolus is written into the AP's `wireless` config, without `-r`** (Griff, 2026-12-24: "Build it"). The agent holds a set power on the running radio and keeps it in its own package, so that changing it restarts no radio (0349); the AP's own config has none. With the agent gone, a radio that restarted sent at its driver's power: 25 and 27 dBm on the bench AP where 17 and 15 were set.
  - Each radio's set power becomes its `txpower`, committed and **not loaded**. The radio already sends at it. From its next start it takes it from the config, and LuCI shows it.
  - The cost: netifd sees a radio's settings changed the next time the AP's settings are reloaded, for any reason, and may set that radio up again then, once. The run says so. Loading it during the run would do that at once, to radios that are serving. On the bench AP's build that reload restarted nothing (the bench test of 12-24, below); other builds are not tried.
  - With `-r` nothing is written: the settings from before the join say what a radio sends at.
  - A power RRM chose for a radio where none was set is not written. It was tuned against neighbours that go on being tuned; the radio goes back to its own at its next restart, as before the join.
- **The image's finder (0151) is turned off, not removed.** It is the image's. Left on, it would find a manager named `aeolus` and join the AP again at its next boot.
- **An AP offline when it is removed at the manager** is not touched, and cannot be. When it is back it is told `401`, enrolls again and waits in New APs (0038), still running its last config. The person then runs the line on it, or adopts it again. With "Remove, and take the agent off", the mark would wait for the AP; an AP that never comes back is removed outright, as today.

### 4. What it must never do

- **Cut the AP off from its wired network.**
  - Without `-r`, nothing of the network is touched.
  - With `-r`, the agent is stopped first (running, it would put its own config back), the old settings are loaded, and they stay only if the gateway the AP had still answers by wire, asked again after the Wi-Fi is back. If not within 90 seconds: the config Aeolus gave goes back, the agent starts again, nothing is removed, and the log says why. The agent's files are all still there until the check has passed.
  - The run ignores its session ending, and writes `/tmp/aeolus-removed.log`: with `-r` the AP's address may change.
- **Leave radios down.**
  - With `-r`, every radio that was serving and is still on must be up again within 150 seconds, the agent's own wait after an apply. Else the same way back.
  - An AP that served no Wi-Fi before the join (OpenWrt as it comes) would have its Wi-Fi turned off by `-r`. That is refused, unless `-w` says it is wanted.
  - The wpad is never touched.
- **Open what Aeolus had closed.** The files a kept config names stay (1).
- **Take what is not Aeolus's.** Every place it removes is a line in one list, matched under names only Aeolus uses. A file of another package, a key set by hand, a feed of the person's own are left.
- **Lose the person's only copy of anything:** the replaced networks and the copy from before the join stay unless `-r` has just put that copy back.

## What is built, and what tests prove

`agent/files/usr/libexec/aeolus-remove`, `aeolus-setup remove`, and the copy `aeolus-setup` keeps at a first join. `agent/remove_test.go` runs them against an AP made of files, with stand-ins for uci, apk, netifd's radios, ping and the init scripts:

- every file the agent and LuCI's page put on an AP is taken off (a file the agent gains later that no place takes fails the test, as the keep list's test does);
- `-n` lists every one of them and changes nothing; wrong options, nobody to ask, `-r` with no copy each change nothing;
- without `-r`: a set power written into `wireless` for the radios the AP has, committed, with no reload; none written with `-r`, with `-n`, or where none is set;
- without `-r`: no reload of anything, the feeds, `ca.pem`, `rebind_domain` and `authorized_keys` turned back and nothing else in them, the files the config names and the person's own left and on a keep list, what stops said;
- with `-r`: the configs back byte for byte, the agent stopped before they load, the way back when the wire or a radio does not answer (the AP is then file for file as it was), the refusal where the Wi-Fi was off before, the join's services turned off;
- `aeolus-setup` keeps the copy once, before the join changes anything, and a join followed by `remove -r` gives the configs back;
- `-r` covers exactly the renderer's list of configs.

They pass under dash, which is CI's `sh`, and under Git's bash. They do not prove that real netifd, hostapd, fw4, apk and dnsmasq do what the stand-ins do, nor that BusyBox's `ash`, `tar` and `date` take the script as dash and GNU's do: the bench test below does, for one kind of AP.

## The bench test, 2026-12-23

On Griff's word ("Run bench test"), on **C360-AP**, the lab's bench C-360: an Arista port build (OpenWrt main, apk, build 271, BusyBox 1.38), three serving radios and a scan radio, joined since October, so with no copy from before its join. In a test window (changes 1540 to 1548), with **no client on it at any point**: each step counted its stations first. Its image has no finder.

What ran, in order, and what was seen:

1. **The dry runs** (`-n`, `-r -n`, `-w` alone, no `-y` with nobody to ask): the list covered all that `find / -name '*aeolus*'` showed on the AP of the join's, `-r` refused for want of a copy, and no file changed.
2. **`remove -y`, the config kept.** Under a second. hostapd, netifd and wpa_supplicant kept their process IDs and all five networks stayed up on their channels: nothing of the Wi-Fi or the network was touched. dnsmasq restarted, for `rebind_domain`. The feeds file came out the same as the image's own, byte for byte, and `apk update` then read OpenWrt's feeds with no `ca.pem`. The manager's key was gone from `authorized_keys` and the four others stayed. Left: `/etc/aeolus-ft/` and its keep list.
3. **A reboot with the agent off.** Up in a minute, five networks on the same channels, usteer, ustpd, udebug and airscan running, spanning tree on the uplink bridge working with `aeolus-early` gone. **The radios came up at the driver's power, 25 and 27 dBm where Aeolus had held 17 and 15**: as the run had said.
4. **Joined again with this agent** (`install.sh`). `aeolus-setup` kept the copy: 33 files, root's alone, by BusyBox's `tar`. The manager listed the AP as asking to come back (0223); let back in, it applied `aeolus` and `dhcp` alone, with no radio restart.
5. **`remove -r` with a copy that gets no gateway** (the copy's management interface moved to a VLAN no switch carries, standing in for a moved switch port), on settings that by then differed from the copy in `wireless`, `firewall` and `dhcp`. The AP was cut off for 100 seconds, then put the config Aeolus gave back, started the agent and removed nothing: same networks, the reach table loaded, the same address, and the set power held again within a minute.
6. **`remove -y` with a reach limit on a network.** `reach.nft` stayed, with the copy from before the join and its package list, all on the keep list. The table was the same before, after, after `fw4 reload` and **after a reboot**, where fw4 loaded it from the file left. `dfs-look` was enabled by the run and ran after that reboot.
7. **`remove -r`, the real copy**, run from the script alone on that AP, its agent already off. Ten seconds. All 33 configs byte for byte the copy; the network that had been taken off 5 GHz was back on it; the firewall's include and the `aeolus_reach` table gone; the gateway answering; all five networks up. Nothing left matching `*aeolus*` that the join had put there.
8. **Joined again with the released agent**, by the manager's own install line, and let back in: its config applied with no radio restart, its power held, `dfs-look` stopped again by RRM.

Found by it:

- **`dfs-look` stayed off after the agent was gone.** Fixed here: decision 3, and `TestRemoveTurnsThePortsDfsLookBackOn`.
- **The power after a restart** (3). Said by the run, but 8 to 12 dB is a large step. Since built: a set power is written into the AP's config (decision 3), and run on the same AP on 12-24, below.
- **An AP that joined before this, removed without `-r` and joined again, gets a copy then**: of the config Aeolus last gave it. `-r` after that puts back that config, not the AP's settings from before it ever joined.
- **Coming back is short.** An AP taken off and not deleted in the manager, joined again, is let back in from its page and is as it was. The guides now say so.
- The manager's install line also puts LuCI's Aeolus page on an AP that has LuCI. C360-AP had none before and has it now.
- `procd: /etc/rc.d/S50usteer: Failed to parse message data` at both agentless boots; usteer ran. Whether it is there with the agent on was not looked at.

## The bench test of the power written, 2026-12-24

On Griff's word ("Bench-test first"), on **C360-AP** again, on the released agent v0.443.0, with powers of 17 dBm (5 GHz) and 15 dBm (2.4 GHz) set. In a test window (changes 1552 to 1555). **Two household clients were on its 2.4 GHz network**, both ESP devices, which Griff was told of and said to go on. The script was this change's, run from a copy of its own.

1. **The dry run** named both radios and their powers, read by the AP's own uci and BusyBox, and changed nothing.
2. **`remove -y`.** Under a second. `wireless` gained two lines, `radio0.txpower='17'` and `radio1.txpower='15'`, and nothing else in it changed. hostapd and netifd kept their process IDs, the radios went on sending at 17 and 15 dBm, and **both clients stayed on the air**: the first removal seen with clients on the AP.
3. **`reload_config`, before any restart.** netifd ran its Wi-Fi scripts for the two radios and hostapd said `Reloaded settings for phy` for each. hostapd was not restarted, all five networks were up at every look over 90 seconds, both clients stayed connected, and the power stayed. On this build the cost named in decision 3 was nothing.
4. **A reboot.** Up in a minute, **the radios at 17 and 15 dBm**, from the config; 25 and 27 on 12-23. Their channels, which the config leaves to the AP, were chosen anew (149 and 11, where RRM had had 36 and 1).
5. **Joined again with the released agent and let back in.** The agent took the two lines out of `wireless` again, as the renderer does where a power is set, and held the power itself. That apply reloaded the radios' settings as in 3, with no restart of hostapd. Every config was then line for line what it was before the test.

Found by it:

- `/lib/upgrade/keep.d/aeolus-left`, which a removal writes where it leaves files, stays after the AP joins again. It names only what the agent keeps anyway. Mended since: a join takes it away, where the agent's own keep list is there (`TestSetupClearsTheListARemovalLeft`).
- At this boot without the agent the kernel said `br-lan: failed to start userspace STP` once, which `aeolus-early` is there to prevent (0433); spanning tree was working seconds later. The two boots of 12-23 did not say it.
- An AP that joins again after such a removal keeps a copy of settings that hold the power lines. `-r` after that puts them back with the rest.

## What still needs an AP

Not covered, because the bench AP is not that kind or the step needs a word of its own:

- **A stock OpenWrt 25.12 AP with the image's wpad-basic**, fresh: the join's wpad swap, then `-r`. The lab's stock 25.12 AP, Shed, is in service.
- **A client that matters on the air through a removal.** Two IoT clients stayed through one on 12-24; no phone or laptop in use has been on the AP for one.
- **`-r` onto a DFS channel**, where a radio is "up" for netifd while hostapd still checks for radar.
- **A sysupgrade after a removal without `-r`**: what comes up with the join's packages gone. A flash write, and on a C-360 one that undoes porting's radio firmware step.
- **The image's finder turned off** (an image that has it), and **opkg** (24.10).
- **The set power on another build**: what a reload of the AP's settings does to a serving radio whose `txpower` has changed, on stock 25.12 and on older port builds. On the bench AP's build it restarted nothing; a `txpower` reload once crashed hostapd on the Office AP's older build (0349).
- **A switch port really moved.** The stand-in was a copy with the wrong management VLAN.

## Open, for Griff

- Whether the default should be the config kept (as built) or, where a copy exists, the settings from before. Built as it is because the default then cannot cut anything off.
- Whether a release may carry this now. It has passed on a port build; a stock 25.12 AP with wpad-basic is not tried. The script is inert until a person runs it, but the copy at a first join runs on every new join.
- Whether the copy should be of the first join for good, or taken anew at a join that follows a remove.
- An AP whose manager is gone and whose agent is older than this has no `aeolus-setup remove`. The script is one file and could be served from the public repository; where is a publishing question.
