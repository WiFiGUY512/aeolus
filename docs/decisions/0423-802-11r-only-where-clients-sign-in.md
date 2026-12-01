# 0423. 802.11r only where clients sign in

- Status: Accepted (Griff, 2026-11-30, about 18:50 CST: "802.11r is an auth roaming aspect, if no auth is set 802.11r is not valid")
- Date: 2026-11-30
- Proposed by: Griff. Written up by Claude
- Refines: 0224 (802.11r's key holders), 0422 (a network's form, hidden until needed)

## Context

- **802.11r (fast BSS transition) carries the keys a client's sign-in made to the next AP,** so the client need not sign in again.
  - A network signs a client in by its passphrase (WPA2, WPA3, or both), or by 802.1X against a RADIUS server (WPA Enterprise).
- **An open network signs no client in.** It has no keys to carry.
- **OWE encrypts without asking who joins.** OpenWrt's wifi-scripts give it the OWE key management alone; FT-PSK, FT-SAE and FT-EAP are the other modes'.
- **Before, the renderer wrote 802.11r for any network with `roaming.ft`, whatever its security.**
  - On an open network, OpenWrt leaves it out, as it has no WPA.
  - On OWE, OpenWrt sets a mobility domain, and no client roams by it.
  - Either way, the agent named a key holder for the network and changed its NAS-Identifier, for nothing.
- **The form showed the switch for every security.** v0.386.0 greyed it on Open and OWE. Griff then asked whether to grey it or have it go.

## Decision

- **An AP is given 802.11r only on a network that signs its clients in:** WPA2, WPA3, WPA2/WPA3, or WPA Enterprise.
  - An open or OWE network gets none of it: no `ieee80211r` and no key holder (`aeolus_ft`). Its NAS-Identifier is the one it has without 802.11r.
  - The renderer has this as `SIGNS_NONE_IN`, and the manager's check as `SignsNoneIn`, with one meaning.
- **`roaming.ft` stays as it is set.** It is not refused, and nothing takes it away. A network that goes back to WPA has it again.
- **The form greys the switch out for Open and OWE, saying it needs WPA2, WPA3 or WPA Enterprise** (0422). A network's card says 11r only where it is given.

## Consequences

- **What an AP runs changes on no live network.** No Open or OWE network on the lab has `roaming.ft` set. The only Open or OWE interfaces on the APs are OpenWrt's own, which Aeolus leaves alone, and none has 802.11r.
- **The agent changes,** so its release is agent and manager.
- **A security changed to Open or OWE drops 802.11r from that network's interfaces** with the rest of the change. A change of security restarts them already.

## Checked

- **Render case `ft-needs-auth`:** a WPA2 network, an open one and an OWE one, each with `roaming.ft` set.
  - The WPA2 one has `ieee80211r`, `ft_over_ds`, `ft_psk_generate_local`, its own `nasid` and `aeolus_ft`.
  - The open and OWE ones have none of them.
  - The manager's check passes it. All the render tests pass under CI's ucode, in WSL.
- **The form, in the UI harness:** Open greys out 11r, OWE greys it out, and WPA2 or WPA3 gives it back (0422).
