# 0419. A test window brings what a bench test needs

- Status: Accepted (Griff, 2026-11-28: "Do all 5 of these in that order", the fourth of five)
- Date: 2026-11-28
- Proposed by: Claude
- Builds on: 0218 (maintenance), 0320 (a services folder and a network in one change), 0344 (test windows), 0345 (changes that end themselves), 0417 (known networks by name)

## Context

- **In the week to 11-28 I built about ten bench test windows by hand for the porting, C-460 and speed sessions** (1118, 1125, 1127, 1132, 1139 and 1140, 1143 among them). Each was one batch:
  - a Services folder of its own with one test network (OWE, one band, VLAN 20), put on the AP in place of its networks;
  - the AP's maintenance with hold;
  - a band's channel set;
  - the scheduled speed tests paused where they are set.
  
  A peer's test AP heard on the wire was a change of its own on rogues.known.
- **The Test window… button (0344) does only the hold.** The rest took the API and a careful reading of what each field does.
- **Nothing shows what is open now.** Only list_ends shows the changes still to end themselves, as a log reader.

## Decision

- **Test window… gains More for the test,** folded away until opened. What it asks for goes in the window's own change, which ends itself, so all of it goes at the end:
  - **A test network:**
    - SSID, Enhanced Open or open, its bands and its VLAN;
    - beside the AP's own networks, or in their place;
    - in a Services folder of its own under the Services root, `tw-<the AP's last six hex digits>`, network `testwin`, which goes at the end.
  - **A band's channel set,** from the band's channels at a width the AP can carry (0416), back to what it was at the end.
  - **The scheduled speed tests paused,** on the folder they are set at, which the box names.
  - **Another's test AP heard on the wire:** a BSSID and what it is. It becomes a rogues.named entry (0417) whose until is the window's end. It is a change of its own, not the window's, so that its ten minutes past the end still hold after the window has gone.
- **A window with any of these is previewed before it is made.** The preview lists what comes with it and the APs that get a new config. Where any do, it says the radios restart as the window starts and as it ends.
- **Changes gains Open now:** the changes that end themselves and have not ended, the soonest first. Each shows:
  - who made it;
  - the folders and APs it touches, and how many settings it puts back;
  - its end and the time left;
  - 1 h more and End now.
  - 1 h more moves a test window's maintenance.until with its end, as the AP ends the window by its own clock.

## Consequences

- **A bench window is one change from the AP's page:** previewed, named in the log, and gone at its end with everything it set.
- **Open now shows at a glance what is held and until when.** That is the question every peer's "down" answers.
- **A window on a folder is not this button's.** It is on an AP's page, as 0344 has it.
