# 0429. Roaming apart from steering; 802.11k and 802.11v as they are; 802.11r mandatory

- Status: Accepted (Griff, 2026-12-01: "yes fold it in and build the split", and "on 802.11r I think we should have a sub saying mandatory or not mandatory")
- Date: 2026-12-01
- Proposed by: Griff (the split, mandatory 802.11r); Claude (how 802.11k and 802.11v show, and an "off" set by hand kept)
- Refines: 0428 (settings say what they are for), 0050 and 0138 (steering asks through 802.11k and 802.11v), 0224 (802.11r), 0423 (settings held where they have no use)

## Context

- **One section, Roaming and steering, held two kinds of thing.**
  - **Roaming:** what helps a device move on its own; the device decides.
  - **Steering:** what Aeolus asks of a device, or holds it to; Aeolus decides.
  - Griff: "I feel like roaming enhancements should have its own section and steering enhancements should be its own".
- **802.11v is one setting on the AP, used two ways.**
  - A device asks the AP where to roam (roaming).
  - The AP tells a device to move (steering).
  - The ways of steering that ask devices to move (suggest, sticky, balance) turned 802.11k and 802.11v on for the network, whatever their switches said. So the switches could show off while both were on. And one labelled "Steering (11v)" sat among roaming's settings.
- **An "off" set by hand was overridden.** Someone may set 802.11v off on purpose, for a device that misbehaves with it, and turning on sticky turned it back on unseen.
- **802.11r is offered beside the usual way in.** OpenWrt offers the fast-roaming key management (FT-PSK, FT-SAE, FT-EAP) beside the usual, and has no option to offer it alone. Griff asked for it to be mandatory or not.

## Decision

### Two sections

- **Roaming:** Fast roaming (11r), with Mandatory under it; Neighbor reports (11k); AP suggestions (11v). Its note: devices choose their own AP and move when they will, and these help them move well.
- **Steering:** by what it moves a device to, under headings of their own.
  - **Which band:** Suggest a higher band, Hold back 2.4 GHz, Keep on 6 GHz (with its two lines), and Community sharing, which helps those know what a device can do.
  - **Which AP:** Move sticky clients and Balance clients between APs, each with its own settings under it.
  - Its note: each way is for a problem seen. More of them is not better.
- **The form's sections may hold headings among their fields,** written `§Heading` in a section's list (edit.js `fieldsForm`). A heading with no field shown under it is left out.
- **Keep on 6 GHz's two lines are said as what they do:** "Keep while stronger than" and "Let go when weaker than", in dBm. The 80 MHz detail is now in their tips.
- **802.11v is called AP suggestions (11v),** which says what it does.

### 802.11k and 802.11v as they are

- **Unset, as most are, they follow the steering, as before.** While Suggest a higher band, Move sticky clients or Balance is on, they are on. The form now shows them so: held on, with a line naming the ways that use them ("on: Move sticky clients uses it"). Held, they send nothing of their own; one switched on by hand still sends its on.
- **Set on, they are on.**
- **Set off by hand, they stay off.** The agent then holds off the ways that ask through them (`steered()` in render.uc), and the manager's render check wants the same.
  - **On the form:** those ways are held off, saying "Needs neighbor reports (11k) and AP suggestions (11v), set off here". Switching 11k or 11v back on lets them go, as they were.
  - **Unaffected:** Hold back 2.4 GHz, Keep on 6 GHz and Community sharing ask nothing through them.
- **Checked live before it was built:** no network on the lab manager has either set off, so no AP changes.

### 802.11r mandatory

- **`roaming.ft_required`, shown as Mandatory under Fast roaming,** and only while Fast roaming is on: only a device that signs in by 802.11r may join. Off unless set. A device without 802.11r is then refused.
- **The agent says it to hostapd,** after the key management line OpenWrt writes, as one of hostapd's own lines.
  - **The fast-roaming key management alone:**

    | Security | Mandatory key management |
    |---|---|
    | WPA2 | FT-PSK |
    | WPA3 | FT-SAE |
    | WPA2/WPA3 | FT-SAE FT-PSK (FT-SAE alone on 6 GHz) |
    | WPA Enterprise, all three | FT-EAP |

  - **hostapd takes the later line.** The live C-360's hostapd config was checked: Aeolus's own lines come after OpenWrt's key management.
  - **Nothing offers the usual beside it.** Two option elements can, so both are set off:
    - OpenWrt 25.12's RSN overriding copies the key management into an element of its own (`rsn_override 0`);
    - the port's Wi-Fi 7 offers SAE-EXT-KEY in another (`sae_ext_key 0`).
  - **Each option is one build's alone.** The other build's validator logs it as unknown and does nothing with it. This was checked on 25.12.5 (Shed) and on the port's snapshot (C360-AP).
- **Its tip says to leave it off** unless every device on the network is known to fast roam, as on a network of handsets alone.

## Consequences

- **The form says what the AP does.** 802.11k and 802.11v never show off while on.
- **A deliberate off is kept.** Turning on a way of steering cannot override it; the person sees why that way is held.
- **Mandatory 802.11r turns away every device without it,** many IoT devices among them. So does a Windows 11 laptop: Windows signs in to WPA2 and WPA3 Personal networks without 802.11r (Checked). It is for a network known to suit it.
- **A Wi-Fi 7 AP MLD keeps SAE-EXT-KEY.** On such an MLD, the port's scripts put SAE-EXT-KEY in the RSNE Override 2 element whatever `sae_ext_key` says. Aeolus renders no MLD today. Mandatory 802.11r on one is not covered until it does.
- **This is an agent change.** The APs take it as they update from the manager. Nothing it renders changes for a network that sets neither `ft_required` nor 802.11k or 802.11v off: every agent case renders as before.

## Checked

- **Agent cases, rendered by CI's ucode on talos:**
  - All 91 render as before.
  - A new one, `ft-required`, renders the table's key management on the C-360's 2.4, 5 and 6 GHz radios, with `rsn_override` and `sae_ext_key` off.
  - In the same case, a network with 802.11v set off and suggest, sticky and hold back on gets neither 802.11k nor 802.11v, and only hold back is steered.
- **Go tests (internal/rendercheck):**
  - The check wants no 802.11k, 802.11v or steering where 802.11v is set off, and wants them where it is unset.
  - Required, it wants the key management line and both options. Not required, it refuses them.
- **UI harness:**
  - The two sections, with Which band and Which AP; 802.11k and 802.11v held on, naming the ways that use them.
  - Mandatory shown, indented, once Fast roaming is on.
  - With 802.11v set off, suggest, sticky and balance held off, saying why. Switched back on, they come back, and the save says "AP suggestions (11v): off → on".
- **On the APs, after release (v0.395.0, 2026-12-01 14:04–14:11 CST):**
  - **Agents:** every AP took the new agent, and its reports went through.
  - **The bench network:** a self-ending test network on the bench W-318's 6 GHz radio (change 1251), WPA3 with 802.11r mandatory.
    - Its hostapd config has OpenWrt's `wpa_key_mgmt=SAE FT-SAE`, then Aeolus's `wpa_key_mgmt=FT-SAE` after it. The BSS came up.
    - hostapd's running config, read from its control socket (GET_CONFIG), says `key_mgmt=FT-SAE` alone, where the same network not required offers `SAE FT-SAE`.
  - **Not joined then.** The bench C-460, as a station on its spare 6 GHz radio (window 1252), hears no 6 GHz from the W-318: they are rooms apart. On 2.4 and 5 GHz each AP's radios are on other channels. The Phone-B was not reachable.
  - **Both changes ended** at 14:11 CST. Each AP is back on its keytest networks alone.
- **A client, 2026-12-01 16:46–16:50 CST (change 1255, ended as 1256):** four self-ending networks on the bench W-318, each with 802.11r on, and an Intel BE200 on Windows 11 (build 26300, driver 24.80.0.2) beside it.

  | Network | Security, band | Mandatory | hostapd offers | The BE200 |
  |---|---|---|---|---|
  | aeolus_ftpsk_opt | WPA2, 5 GHz | no | WPA-PSK FT-PSK | joined, by WPA-PSK (AKM 00-0f-ac-2) |
  | aeolus_ftpsk_req | WPA2, 5 GHz | yes | FT-PSK | did not join |
  | aeolus_ft_opt | WPA3, 6 GHz | no | FT-SAE SAE | joined, by SAE (AKM 00-0f-ac-8) |
  | aeolus_ft_req | WPA3, 6 GHz | yes | FT-SAE | did not join |

  - **Windows used no 802.11r.** Offered both ways in, it took the usual one each time.
  - **Mandatory kept it out, as it should.** Windows listed the WPA2 network as WPA2-Personal and the WPA3 one as Open. For each it said "The specific network is not available". It sent the AP nothing: no authentication was logged on either.
  - **Still owed:** a join by a device that does use 802.11r, such as an Android phone. The C-460's only radio that reaches the W-318 is its scan radio, and the other ways need a channel pin.
  - **Mandatory is for networks whose devices are known.** A Windows laptop is among the devices it turns away, so the tip says so.
