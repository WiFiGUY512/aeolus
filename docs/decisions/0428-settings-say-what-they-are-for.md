# 0428. Settings say what they are for, and sit under what they belong to

- Status: Accepted (Griff, 2026-12-01: "I would like mouseovers on the text of each feature that explains the feature in a short clear way, Just stating the protocol isnt enough, ... we need to sub feature these 2 blanks under Keep on 6GHz like an outline report ... same with the rest of these. We need to offer an explanation for what they are for, or people will just start turning them all on, which is never good for a network, less is generally more")
- Date: 2026-12-01
- Proposed by: Griff. Built by Claude
- Refines: 0048 (inputs from the schema), 0422 (the network form's sections), 0423 (settings held where they have no use)

## Context

- **A setting's name, pointed at, showed the schema's whole description.** That text is written for the API, not for a person choosing a setting.
  - It was too much where it was long: Move sticky clients's is twelve lines of rules.
  - It was too little where it was short: Fast roaming, Neighbor reports and Steering said only "802.11r.", "802.11k." and "802.11v.".
  - Neither said what the setting is for, or when to leave it alone.
- **Settings that belong to another sat level with it.**
  - Keep from and Let go under showed only while Keep on 6 GHz was on, and nothing tied them to it. Griff could tell they were its only by turning it off.
  - Move sticky clients's four numbers and Balance's two showed always, empty, saying nothing of what empty means.
- **A list of switches invites turning them all on.** On a network that does harm: the ways of steering can work against each other, and against the devices' own roaming.

## Decision

### A tip on each setting's name

- **Pointed at, a setting's name says in a few plain words:**
  - what the setting does for the network;
  - where it matters, when to leave it off.
- **Every setting of a network has a tip,** in the form's own words, not the protocol's. For example:
  - **Fast roaming:** a device moves on without signing in again, so calls carry on, but some older devices cannot join with it.
  - **Move sticky clients:** "Leave off unless you see devices stuck on a distant AP."
- **The tips are a table in the UI** (`TIPS` in format.js), keyed by path as the hints are.
  - The schema's description stays the API's.
  - A setting with no tip shows its description, as before, so a tip can be added to any form's fields, a radio's or a system's, without new code.

### Settings under what they belong to

- **A setting that means something only with another is drawn under it, as in an outline:** indented behind a rule, its input in line with the others. The table is `UNDER` in networks.js. A setting of a setting is a level deeper.
  - **Keep on 6 GHz:** Keep from and Let go under.
  - **Move sticky clients:** its four numbers, and Weigh the scan radios too, moved there from More settings.
  - **Balance clients between APs:** its two numbers.
  - **The transports:**
    - each one's VLAN, tunnel, VNI and probe address, under its type;
    - Switching, under the fallback;
    - HA mode, Failback and Hold-down, under Switching.
  - **The RADIUS servers:** each one's port and secret.
    - Back to the first every, under the second server.
    - Passphrases from RADIUS, under MAC authentication.
    - Require a VLAN, under the VLANs RADIUS may assign.
    - The disconnects' secret and port, under where they come from.
    - The test user's password and method, under the test user.
  - **What its clients reach:** And besides, under Clients reach.
- **One under a switch shows only while the switch is on,** as Keep on 6 GHz's already did. A value it has stays as it was, and sends no change.

### Empty says what it means

- **A number left empty says what it is unless set,** greyed in the box: "-80 unless set", "no limit". The schema gives it, as `x-aeolus-placeholder`, beside the description that says the same.
- **This holds for:**
  - sticky's four numbers;
  - Balance's two;
  - Keep on 6 GHz's two;
  - the DTIM period;
  - the four rate limits.

### Less is more, said where it matters

- **Roaming and steering opens with a short note:**
  - Devices choose their own AP and band, and these settings help them choose well.
  - Neighbor reports suit nearly every network.
  - Each way of steering is for a problem seen on this network: turn on the one for it, and watch the network's steering record to see that it helps.
  - More of them is not better.
- **What its clients reach and How fast its clients go each say what most networks leave them as.**
- **Test network's name loses its decision number;** its tip says what it is.

### The radios (Griff, 2026-12-01: "yes do the radios next")

- **Every setting of a band's radio has a tip,** on Radios › Bands:
  - the radio on and its width;
  - the channel, the channels, power, protocols and guard intervals;
  - minimum signal, beacon interval, target wake time and BSS color;
  - beamforming: one tip for the row, and one on each of its three switches;
  - the band's own tick boxes: DFS channels and channel compatibility on 5 GHz; preferred scanning channels and one channel a block on 6 GHz; only channels that do not overlap on 2.4 GHz.
- **A band may have a tip of its own,** as 2.4 GHz's width does ("Keep 20 MHz"). Otherwise every band shares one (`radio.*`).
- **Neighbours and Power control have tips too,** on their switches and on each field of their policies: moves, window, margin and apart; neighbours, target, clients, client floor and hold.
- **Above the bands, one line says less is more:**
  - Automatic channel and power, and the rest as they are, suit nearly every site.
  - Change one setting for a problem you have seen, one at a time: a change restarts that band's radio.
  - Point at a setting to see what it is for.

## Consequences

- **A person can learn what a setting is for without leaving the form.** The tips steer people away from turning everything on.
- **A tip is the UI's,** so it can be worded for people. A setting the schema changes needs its tip read again. The two sit apart: the tip in format.js, the description in the schema.
- **Tips reach the network form and the radios first.** A system's or a port's fields still show their descriptions until they are given tips. Those forms take them with no new code, as the table grows.
- **A pointed-at tip needs a mouse:** on a phone, as before, it is not shown.

## Checked

- **The radios, in the UI harness:**
  - Every row and tick box of the 2.4, 5 and 6 GHz panels carries its tip, the guard interval by band.
  - The Neighbours and Power control switches, and each field of their policies, carry theirs.
  - The less-is-more line shows above the bands.

- **CI's UI checks run locally:** the modules load, and ESLint finds nothing undefined or unused. The schema, UI and rendercheck Go tests pass.
- **In the UI harness, a network's form:**
  - Every setting's name carries its tip.
  - Sticky's sub-settings are hidden while it is off, and shown indented behind a rule once it is switched on, each saying what empty means ("-80 unless set").
  - Balance's two show under it.
  - The fallback's VLAN and Switching show a level under the fallback, and HA mode, Failback and Hold-down a level under Switching.
  - Roaming and steering opens with its note.
  - At desktop width the inputs of settings under others are in line with the rest. At phone width a sub-setting's input goes under its name, inside the rule.
