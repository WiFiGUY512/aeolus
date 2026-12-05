# 0425. A kind of AP's firmware, and one AP's own

- Status: Accepted (Griff, 2026-11-30: "somewhere we need to have the individual APs dropdown firmwares so uses can select", then "globally per model and individually (each firmware for that model) in case they need customization")
- Date: 2026-11-30
- Proposed by: Griff. Written up by Claude
- Refines: 0367 (a folder's firmware, its APs flashed in turn), 0092 (a kind of AP's own settings), 0361 (an AP's firmware), 0174 (boards renamed)

## Context

- **0367 names firmware as one list for every kind of AP.** A folder ticks releases, and each AP runs the first of them with an image for its board.
  - Two kinds whose images are in the same releases cannot be kept apart: the first such release takes both.
  - The tick boxes sit under More settings, and say nothing of which kind gets which release.
- **An AP's own page had Flash… only:** a flash now. Where its folders name another release, the manager flashes it back in its next hours.
- **So nowhere could a person pick, from a list, what one model runs, or what one AP runs.**

## Decision

### A kind of AP's own firmware

- **`boards.<board>.system.firmware.releases`,** a kind's own field (0092), as a kind's ports are.
  - An AP of the board takes it in place of the plain `system.firmware.releases` set on the same folder or above.
  - A plain one set closer to the AP, or locked above, stays.
  - It inherits as any field: named at the Org, it is every such AP's; a folder below may name another for its own.
- **A release named for a kind must have an image for its board.** Otherwise it is refused, and the refusal lists the releases the manager does have for that kind. As with 0367, the check is the API's, so replaying old changes never fails.
- **It is the manager's own:** naming one gives no AP a new config.

### One AP's own

- **The same field, named on the AP itself.** Nothing is closer to the AP, so it is its own, whatever its folders name for its kind.
- **Named empty, the AP keeps what it runs:** the manager does not flash it back to its folders' release.
- **An AP whose release is named on itself is a rollout of its own.** "One AP at a time" (0367) applies to the APs a release is named for together; this AP is alone in its group. It still waits for its hours, and is still not flashed in a test window or in maintenance.

### It is shown where settings are

- **On the Settings tab of the Org, of a folder and of an AP:** *Firmware by kind of AP* (on an AP: *Its firmware*), a line a kind, with:
  - its APs;
  - the releases they run now;
  - a pulldown: *As* the folder above, with the release that comes to for this kind; *Keep what each runs*; and each release the manager keeps an image of for the board.
- **What is picked is a draft of the page's one save (0202):** Save… previews it, and Apply logs it.
- **A kind locked above is shown so,** and its pulldown is not offered.
- **An AP's About says where its release is named:** *its own, named on its Settings*, or the folder's name.
- **`GET /v1/firmware/kinds?at=`** gives the same for a node.
- **An image that names a board by its name before a rename (0174) is for it still,** as an AP's board is read by its name now. A build of the C-360 that names only `arista,c360` is offered for the C-360s.

### The list for every kind stays

- **The plain `system.firmware.releases` stays under More settings,** said to be for every kind, in order.
- **It is how one OpenWrt release, which has an image for every board, is named for a site at once.** A kind's own goes ahead of it.

## Consequences

- **A pulldown holds only the releases the manager keeps an image of.** Images are still added by hand, on the Org's Settings.
  - On the lab manager today that is the W-318's port build alone. Every other kind's pulldown has *As above* and *Keep* only, and says to add an image.
  - Fetching images by board, from OpenWrt's downloads and the port's releases (0367, Not yet), is what would fill them.
- **An AP given its own release can be flashed beside one of its folder's,** where both are in their hours: two at once, not one.
- **A kind named on a folder with no AP of it yet is still listed there,** so it can be taken back.

## Checked

- **Go tests:**
  - A kind's release goes ahead of the plain one on the same folder.
  - The other kind keeps the plain one.
  - A release with no image for the kind is refused, naming what there is.
  - Named on the AP, it is the AP's own; named empty there, the AP wants nothing.
  - The kinds at a folder and at an AP say what each runs, what it would with its own unset, and what is offered.
  - An image names a board by its old name or its new.
- **In the UI harness:**
  - The Org's Settings list the C-360s and the R7800 with their pulldowns.
  - The C-360's port build is picked, previewed and applied, with no AP given a new config.
  - On the test C-360's Settings, *As Sandbox* says the release Sandbox's list comes to for it; *Keep what it runs* and then its own release are applied.
  - Its About says "its own, named on its Settings".
- **Not proven on real APs:** a rollout by kind waits, as 0367's does, for a real flash by the manager on Griff's word.
