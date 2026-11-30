# 0383. Sign-in on an AP's own ports

- Status: Accepted (Griff, 2026-11-14: "Both", of finishing the open proofs and then building the gaps left of the CloudVision comparison, 4, 5, 7, 8, 10 and 12. This is the second half of gap 8; the first was 0378, the hosts on an AP's ports)
- Date: 2026-11-15
- Proposed by: Griff, as gap 8 of the comparison. Written up by Claude
- Refines: 0053 (Ethernet ports), 0378 (the hosts on an AP's own ports), 0382 (a LAN port brought in)

## Context

- **An AP's spare Ethernet ports were open.** Whatever was plugged into a wall-plate AP's LAN port was on the network that port was set to, with no question asked. Arista's wired port profiles ask the device to sign in, by 802.1X or by its MAC address.
- **OpenWrt has the two halves, and nothing that joins them.** Read in its sources and on the lab's APs on 2026-11-15:
  - **netifd holds a port.** A bridge member whose device has `auth` set is in the bridge with its VLANs withheld, until netifd is told the port is authorized (`network.device set_state`, `auth_status`). It takes the authorization back when the port's link goes. In OpenWrt since 23.05.
  - **hostapd asks.** Its wired driver runs 802.1X on an Ethernet port, and the hostapd that serves the Wi-Fi takes such a port as one more interface (`hostapd config_add`). It enforces nothing: it only says who signed in. In OpenWrt 25.12 and later; the full builds of it, which have RADIUS.
  - **No package of OpenWrt's joins them.** The one that does is another project's.
- **MAC sign-in does not work on a wired port with OpenWrt's hostapd.** It asks the server about a MAC only for a Wi-Fi frame, so a device that says nothing of itself is never let on.

## Decision

### What a person sets

- **`ports.<name>.sign_in`: `802.1x`,** on a port, by name or by kind of AP, as a port's other settings are (0053, 0092). Unset, the port is open.
- **`wired.radius`: the server the ports ask,** for a site: `auth_server`, `auth_port` (1812 unset), `auth_secret` and `nas_id`. One server for the ports of the APs below a folder.
- **Only a port in the AP's network:** its mode `native`, `access` or `trunk`. A port in tunnel mode has left the bridge that holds it.

### What an AP does

- **The renderer puts netifd's `auth` on the port's device,** on the port's own section where the AP has one, else on Aeolus's, and writes the daemon's section: the ports held, and the server.
- **A daemon of the agent's, `aeolus-wired`, joins the two halves.** Every three seconds, for each port held:
  - it has hostapd run 802.1X on the port, by a config of the port's own, where hostapd has not the port yet or the server has changed;
  - where hostapd says a device signed in, it tells netifd the port is authorized, and tells it again at each look while that holds, as netifd makes nothing of being told twice and one that started again has forgotten;
  - where the port's link goes, it has hostapd forget who signed in, so that the next device signs in for itself. netifd has shut the port by then.
- **A device that signed in stays in** through a change of the server, and through the daemon starting again, as at each release of the agent: a port hostapd already has by the same config is left alone, and a port netifd has open is one a device signed in on.
- **No second sign-in while the device stays** (`eap_reauth_period` 0). hostapd lets go of a wired device it has not heard for a while, whatever it sends: that is put to a day, and the port stays open through it.
- **Taken off, it is taken off.** A port whose sign-in is unset loses `auth` at once: no port is left shut by a setting that is gone.

### What is said and shown

- **The agent reports each held port's sign-in** with the port: its way, whether hostapd runs on it, whether a device has signed in, which by its MAC where hostapd still says, and how long ago; or why no one can.
- **It says whether it can hold a port at all** (`port_auth`), and the manager holds a config that asks it of an AP that cannot, with the reason.
- **The Wired tab** marks a held port with a lock, shut or open, and its details say who signed in. A port's form offers Sign-in where its mode allows it. Settings has the server, under Sign-in on ports.

## Consequences

- **It opens the port, not the device.** netifd lets a port through or not. Whatever is behind it, a switch or a second device, is let through with the one that signed in. One device a port.
- **A device that cannot do 802.1X stays out.** A printer or a camera on such a port gets nothing, until MAC sign-in is built.
- **Stopped, the daemon leaves a port as it is:** shut to a device that has not signed in, open to one that has until its cable is pulled. Nothing of the AP's Wi-Fi or its uplink rests on it.
- **A held port lists no hosts** (0378) until a device has signed in: the bridge learns nothing on a port with no VLAN.
- **An AP from before OpenWrt 25.12 cannot,** nor one with a hostapd built without RADIUS. The manager holds the setting there; the renderer refuses it where the manager did not know.
- **A server given by name is looked up by the daemon,** as hostapd takes an address only. Where the AP cannot look it up, hostapd refuses the port, and the port says so.
- **The uplink is never held.** It is not a port Aeolus sets (0053).
- **Manager before agents:** the report gains two fields, and the config a section an older agent does not render. The render check refuses an agent's config that leaves a port's `auth` out, as that port would be open.

## Not done

- **MAC sign-in.** It needs either a patch to the port's hostapd, or the agent asking the RADIUS server for the device's MAC itself, on a port where the device can be heard before it is let on.
- **A VLAN by the server's word.** netifd can put an authorized port on VLANs it is told (`auth_vlans`); OpenWrt's hostapd does not pass the server's VLAN on for a wired port.
- **A VLAN for those who have not signed in** (`auth_vlan`), as a guest network.
- **A second sign-in on a clock,** and one on the server's word (RADIUS CoA).
- **A second RADIUS server** for the ports, as networks have (0376).
- **An alert** for a port no one can sign in on.

## Checked

- **The agent's module** (`aeolus.portauth`), with the CI's ucode and on OpenWrt 25.12's (musl), to the same output: the daemon's section read; hostapd's config for a port; and its looks: a port given to hostapd, a device that signs in, the port held open while hostapd says nothing and netifd is told again, a cable pulled, the next device, a server changed with the device left in, hostapd not taking the port, no server, sign-in taken off, and the daemon started again.
- **The renderer and the render check:** three ports held, one of them a spare port brought in; a port with no server, and a way no agent knows, each refused with its reason and left open; an agent's config without `auth`, with the wrong port held, with another server, each refused.
- **The manager:** the holds, for a port not in the AP's network, with no server, and on an AP that said it cannot; a report with a port's sign-in, kept, and one badly said, left out.
- **On the lab's W-318 by hand, 2026-11-15, before it was built:** the running hostapd took a wired port with 802.1X (`config_add`), said it enabled, listed no one, and let it go again (`config_remove`), with the AP's four Wi-Fi networks untouched. Both that build and OpenWrt 25.12.5 have the two calls.
- **The agent and the daemon compile on OpenWrt 25.12.5 and on the port's builds.**
- **On the lab's W-318 through Aeolus, 2026-11-15, after its release (v0.352.0):** sign-in set on lan3, which had no cable in it, against a made-up server. Its device took `auth`; the daemon gave the port to hostapd, which ran 802.1X on it; the AP reported the port held, running, no one signed in, and that it can hold a port, as did four other APs of three kinds, OpenWrt 25.12.5 and 25.12.6 among them. The setting ended, the `auth`, the daemon's section and hostapd's interface went within a minute, and the port was as before. The AP's Wi-Fi, address and daemons were untouched throughout.

## Not proven

- **netifd holding a port against a device, and a device signing in.** A port with no cable has no VLANs written whether it is held or not, so the bench showed neither. It needs a cable in the port: a device that does 802.1X, or a second port of the same AP as the one that signs in, and a RADIUS server the bench may ask.
