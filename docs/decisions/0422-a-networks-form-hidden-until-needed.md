# 0422. A network's form, hidden until needed

- Status: Accepted (Griff, 2026-11-29, about 19:30 CST: "Add the click-through page, make a click through page an option for any SSID", and, of the Add a network form, "this is too much top level, we need this segmented into AAA and captive portal on/off options and hidden untill needed")
- Date: 2026-11-29
- Proposed by: Griff. Written up by Claude
- Refines: 0048 (a network edited where it is shown), 0371 (a network's guest portal), 0372 (a portal's vouchers), 0070 (per-user keys), 0098 and 0112 (a network's RADIUS server)

## Context

- **A network's form showed every part it has, open, one after another:** what its clients reach, how fast they go, the portal, client tests, DHCP, RADIUS, roaming and steering, per-user keys, and how its traffic travels. Most networks use few of them.
- **A click-through page was already a setting of any network** (0371), whatever its security, but it was far down that list, as a field named Portal set to none. Griff looked for it as something to switch on.
- **The way a network travels sat last,** although every network needs it.

## Decision

- **Open, at the top: what every network needs.** Its SSID, security and the rest of its first part, and then Traffic, how it travels.
- **Two parts are switched on, their fields shown only then:**
  - **AAA:** a RADIUS server, for WPA Enterprise or for MAC authentication on any other network, and the VLANs per-user keys put clients in.
    - It is on for WPA Enterprise, and cannot be switched off there.
    - Elsewhere it is on where MAC authentication is ticked or per-user keys have VLANs. Switching it off takes both away, with what only they use, as the form already did when MAC authentication was unticked.
    - The keys' VLANs are shown for a WPA2 network, or wherever some are set.
  - **Captive portal:** the page each AP serves (0371), or a voucher's code (0372).
    - Switched on, it is a click-through page, unless it was a voucher's. Its list then offers only the two kinds.
    - Switched off, it is none, or unset where it was unset.
    - It is offered for any network. The manager still refuses it on a network whose keys or RADIUS server put some clients in VLANs of their own, as 0371 has it, and the part says so.
- **The other parts fold under their titles:** what its clients reach, how fast they go, roaming and steering, client tests, DHCP.
  - Each is shut unless something in it is set, here or above. A title opens it.
  - More settings stays as it was.
- **A folded or switched-off part's fields are read as before.** Nothing a person set is lost by its being out of sight.
- **The parts are the form's own (`fieldsForm`):** a section may say fold or switch. Any other form may use them.

## And Delete takes what folders below set

- **Deleting a network now also unsets what the service folders below its own set for it,** in the same change.
  - Home Wi-Fi Guest's Delete was refused: a folder below turned it off at the Gate, and that alone, left behind, was a network with no SSID, security or transport, so the Gate's config would have been held.
- **A folder below that broke hierarchy keeps its own copy of the network,** with what is below it, as a branch of its own.
- **The preview names the folders whose settings go.**

## And what a network has no use for is greyed out, saying why (2026-11-30)

Griff, of the Add a network form: "802.11r has no place in a open security network, it wont work and should be greyed out"; "keep on 6ghz should also be grey if not a 6ghz capable network"; and of Keep from and Let go under, "these should fold up until 6 ghz AND keep on 6ghz is selected". v0.386.0 greyed the two switches.

Then: "802.11r is an auth roaming aspect, if no auth is set 802.11r is not valid", and "do we grey it, or make it disappear". Claude said disappear, and v0.387.0 hid them. Griff, seeing v0.386.0's form: "I like greyed with not[e], so people will more understand what these options are for". v0.388.0 greys them again.

- **Fast roaming (11r) is greyed out for Open and OWE,** which sign no client in (0423).
  - It is shown off, and says it needs WPA2, WPA3 or WPA Enterprise.
- **Keep on 6 GHz is greyed out while the network is not on 6 GHz.**
  - That is while 6 GHz is unticked, or the security is one 6 GHz does not take (0086).
  - It says it is only for a network on 6 GHz.
- **Keep from and Let go under are shown only while 6 GHz is ticked and Keep on 6 GHz is on.**
- **A greyed switch sends no change of its own.** What is set stays as it was, here or above. When the security or bands give it a use again, it shows that value. A security change alone never sets or unsets 11r.
- **A network card's steering switches take from the form only what they show:** Suggest, Hold back, Sticky, and multicast.
  - Before, the card took any steering field the form set, and kept it after the form stopped sending it: a switch greyed out, or the form cancelled.
  - The page's save then gave it to the card, whose summary could not say it, so Save stayed at Checking…, and the card would have sent it.

## Consequences

- **The form opens short:** a network's basics, how it travels, two switches, and the titles of what else it may have.
- **A portal is one switch on any network's form.** The words of its page, its time and its walled garden are under the switch.
- **A part with a setting from a folder above opens by itself,** so what is in force is not hidden.
- **Nothing changes in what is sent:** the same fields, and the same checks by the manager.

## Checked

- **In the UI harness, the Add a network form:**
  - It opens with the basics, Traffic, the two switches and five folded titles.
  - The portal switched on offers its two kinds, and Review sends `portal: click`.
  - Switched off, it sends nothing.
  - AAA switched on shows MAC authentication alone; ticked, the server's fields. Switched off, it unticks it and hides them.
  - WPA Enterprise holds AAA on. WPA2 shows the keys' VLANs.
- **An existing network's Edit, in the harness:**
  - A guest network with a portal and `reach` opens with Captive portal on and its reach unfolded.
  - A network with keys' VLANs and steering opens with AAA on and Roaming and steering unfolded.
  - The portal switched off shows in the page's save as `Portal: click → none`.
- **Delete, in the harness:**
  - A network that a folder below turns off is deleted in one change.
  - Its preview names that folder.
- **The greyed switches, in the harness (2026-11-30, as v0.388.0 has them):**
  - **On Add a network:**
    - Open greys out 11r and Keep on 6 GHz, each with its note. OWE greys out 11r only. WPA2 greys out Keep on 6 GHz.
    - WPA2/WPA3 gives both back, as they were.
    - With 6 GHz unticked, Keep on 6 GHz is greyed and Keep from / Let go under are hidden.
    - Keep from / Let go under show only with 6 GHz ticked and Keep on.
  - **An existing network's Edit:** it opens with Save off, its greyed switches counted as no change.
  - **A test of what Save sends:** on the OWE guest network, 11r was ticked under WPA3, then the security put back to OWE. Keep on 6 GHz was ticked, then 6 GHz unticked. Save's preview said only `Bands: 2.4 GHz, 5 GHz`. Before the card's fix, it stayed at Checking…, with a TypeError in the card's summary.
- **The same change, made on the lab by hand (change 1179):**
  - It deleted Home Wi-Fi Guest with the Gate's off, and no config was held.
  - Each AP took away the network's two interfaces, and no radio restarted.
