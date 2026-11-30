# 0371. A network's guest portal

- Status: Accepted (Griff, 2026-11-14, of the gaps a comparison with Arista's CloudVision ranked: "build 1, 2, 3, 6". This is 6, its first part: a page guests agree at, and a walled garden. Vouchers are their own decision)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0370 (what a network's clients may reach: the names the firewall knows a network's Wi-Fi by), 0061 (veth pairs in the uplink's bridge), 0070 (an AP's request held until its keys change)

## Context

- **A site with guests wants them to agree to something first,** and then to be on for a while. The comparison's products do it with a portal in their cloud, or on a controller.
- **Aeolus has neither in a client's path.** An AP serves its clients by itself, the manager reached or not (0069). A portal that lived on the manager would stop letting guests on when the manager was away.
- **An Aeolus AP is a bridge.** It has no address on a guest's network, and is not the guests' gateway: the tools that make a router a portal do not fit it.
- **A phone finds a portal by asking for a known page over plain HTTP** as it joins. Answered with a redirect, it shows the portal in a sheet of its own. That is the whole of what a portal must do to be found.

## Decision

### What a network says

- **`network.<id>.portal`:** `none`, unless set, or `click`: a client reaches nothing but the portal until it agrees there.
- **`portal_title` and `portal_text`:** the page's heading, and what the site says to its guests, in plain text.
- **`portal_session`:** the minutes a client stays let on, a day unless set, thirty days at most. Then it is shown the portal again.
- **`portal_garden`:** what a client reaches before it agrees, its walled garden: addresses, written as `reach_also` is (0370). Not names: an AP that is a bridge does not see what a name resolves to.
- **It is not for a network that puts clients in VLANs of their own** (a key's, 0082; a RADIUS server's, 0111). The portal is on the network's own segment alone. The manager says so as the setting is made.

### What a guest meets

- **Before it agrees,** it finds its gateway, and asks for an address, a name and the time, wherever those are served; it reaches the walled garden; and **whatever it asks of any web server by plain HTTP is answered by the portal.** A TCP connection to anything else is refused at once, so nothing hangs. The rest is dropped.
- **The portal sends it to its own address, `192.0.2.1`,** one of those kept for documents, which no one has. There is the page: the heading, the site's text, and one button.
- **Agreeing lets it on, at once, for the session.** The page then says it is connected, and for how long.
- **A client is its MAC.** A phone that changes its MAC for the network is a new guest.
- **The page is plain HTTP.** There is no certificate for an address no one has. What a guest sends it is one button's press.

### How an AP does it, being a bridge

- **A veth pair a network:** one end in the network's bridge, untagged in its VLAN where it is on one; the other the AP's own, with an address no one else has (of 169.254.77.0/24).
- **The bridge's nftables sends a client that is not let on there:** of what comes in from the network's Wi-Fi, a frame for TCP port 80 has its destination MAC made the AP's own end's, so the bridge hands it to the AP. The AP's stack turns it to the port the portal listens on.
- **The answer finds its way back without asking who the client is.** It leaves by a route of its own, through a gateway there is none of, whose MAC is one kept for documents; at the bridge that MAC becomes the client's, which the rules kept, by address, as the client's frame came in. An AP that asked (ARP) from an address not on the guest's subnet would not be answered by every client.
- **Who is let on is a set of MACs a network, in nftables,** each until its time. A client in it is the portal's rules' no longer. Where the network's clients reach the internet alone (0370), that holds them still.
- **The network's Wi-Fi interfaces take the names 0370 gave** (`aw`, the network's hash, the radio), so the rules know them wherever the radios are.
- **The agent's portal serves the page,** a procd instance of the agent, idle on an AP with no portal. It reads little of a request and trusts none of it: a head of 8 KB at most, 5 seconds, 64 at once.
- **Nothing else of the AP is reached that way.** The bridge lets only TCP port 80 out to the AP's own end; the AP's stack takes only the portal's port from it; and the firewall's own input chain has one line that lets that in.
- **Without what it takes, the network is refused,** not offered open: kmod-nft-bridge, kmod-veth, ucode-mod-socket.

### The APs of a network, of one mind

- **An AP that lets a client on tells the manager at once,** and the manager tells the network's other APs: each holds a request open to it, answered when the list changes, as an AP's request for its keys is (0070). A client let on at one AP is let on at the others within seconds.
- **The manager is not in a guest's path.** With the manager away each AP lets guests on as before; a guest who walks to another AP is shown the portal there again, until the manager is back and the APs have told it.
- **A network is the same network wherever it is taken from one Services folder.** Two folders' networks of one name are two.

### What a person sees

- **On a network's card, who is let on:** each client, the AP it agreed at, since when, for how long still; and those of the last day whose time ran out or a person ended.
- **End** takes a client off the network on every AP within seconds, to be shown the portal again. It needs the clients right at the network's folder. What an AP still holds of an ended client does not bring it back; agreeing again does.
- **An AP says how its portals are,** in its state report: how many networks have one, whether the rules are loaded, whether its portal answers, how many are let on. Rules not loaded is the alert `portal-open`, the network on without its portal; a portal that does not answer is `portal-down`, no one new let on.

## Consequences

- **Setting a portal restarts the network's Wi-Fi on each AP, once,** as its interfaces take their names; a network with `reach: internet` has them already.
- **Until a client agrees, two clients on one radio can still talk to each other,** inside the Wi-Fi driver (0370's finding). Client isolation, or `reach: internet`, stops that.
- **A secure page (HTTPS) is refused, not sent to the portal:** the portal cannot answer for another's certificate. A browser says it cannot connect; the phone's own check, which is plain HTTP, is what shows the portal.
- **IPv6 does not pass before a client agrees,** but for finding its neighbours. The portal is IPv4.
- **Each change of who is let on sends a network's whole list to its APs.** Small sites do not feel it; one with thousands of guests a day will want the changes alone.
- **The manager's clock and the APs' are taken to agree,** as the time alert already watches: a session's end is a time.
- **A restart of the firewall keeps who is let on:** the portal's file is written so that loading it again changes nothing. A change to a network's portal makes its tables anew, and the agent's portal fills the sets again within seconds.

## Not yet

- **Vouchers:** a code a guest types, each for so long and so many devices. Its own decision.
- **A sign-in beyond agreeing:** a name, an e-mail address, a social account.
- **Names in the walled garden,** which takes the AP reading the answers to its clients' name lookups.
- **The portal option of DHCP and its API (RFC 8910, 8908),** by which a phone is told of a portal and need not find it: the site's DHCP server is not Aeolus's to set.
- **The APs telling one another directly,** for a guest who walks while the manager is away.
- **A limit on what a guest may send** (0360's `rate_limit`).

## Checked

- **The data path, on the W-318 test unit** (kernel 6.18.60, nftables 1.1.7), 2026-11-14, in namespaces of the trial's own: two guests on two interfaces named as a network's are, a wire with a gateway and the internet beyond it, and a veth pair as a portal's. Not let on: a web page out there and the portal's own address were both answered by the portal; a secure page was refused at once; a ping out, the gateway and the other guest gave no answer; a name was answered; the walled garden's printer was reached. Let on: the same guest reached the internet by all three, and the portal's own address still gave the portal; the other guest, not let on, was still sent to the portal. Nothing of the portal's reached the wire.
- **The agent's render cases:** a guest network with a portal on a VLAN, beside one on a tunnel and one with none (the names, the veth pair in the right bridge, the AP's own end, the agent's portal's settings, the two files, the firewall's includes); and an AP without what it takes, refused.
- **The manager's check** holds the rendered config to the same, and passes what the agent renders.
- **The portal's own judgement,** printed by the real ucode: the requests it reads and refuses, each thing it says back, and who is let on as the manager's word is taken.
- **The manager:** the store, the exchange an AP holds open, a person's list and End, the two alerts.
- **The agent compiles on a 25.12 AP's ucode,** and its portal ran idle on the W-318.
- **In the UI harness:** the network form's Portal section, the card's row, the list of guests, End.
- **A real client over the air,** 2026-11-14, v0.338.0: a throwaway network with a portal on the W-318 test unit, which built the whole of it from its config in 13 seconds (the veth pair, the AP's own end's address, its neighbour, rule and route, both tables, the firewall's line, the listener), and the other test AP's 2.4 GHz radio joined to it as a station (-40 dBm). Before agreeing: a web page out there and a phone's own check for a portal were each sent to `http://192.0.2.1/`; that address gave the page, with its heading, its text and the button; a secure page was refused at once; a ping out and the gateway gave no answer. Agreeing gave `303`, and then: the phone's check got its `204` from the real server, the web page its own answer, a secure page and a ping were reached, and the portal's address said "You are connected."
- **What that trial found, fixed in v0.338.1:** the portal ended at its first request, on a pattern with a count musl's regex does not take and glibc's, the test's, does; and the manager refused what the portal told it, for a field its reader did not know, of which the portal said nothing. The portal now outlives whatever a request does to it, and says when the manager will not hear it.
- **The same trial, finished on v0.338.1:** the manager took what the first AP told it, at once. The second test AP, given the network, held the first's client as let on 45 seconds later, most of them its config being applied. A restart of the firewall, and one of the portal itself, each left the client let on. Its ten minutes over, it was sent to the portal again.
- **And what it found after, fixed in v0.339.0:** the portal's own end has a default route, in a table of its own, and the agent, the prober and RRM each took it for the AP's management interface. On both test APs the agent then rendered the config again and could not (a tunnel had no firewall zone to start from there), so the AP kept what it ran and took no version after; the alert said so. A default route in a table of its own is passed over now, as OpenWrt's own tools pass it over.
- **Not proven yet:** End, on real APs (the manager's side of it is tested, and the AP's taking of the manager's word is the same as for a client let on elsewhere); and a phone's own portal sheet, which waits for a phone.
