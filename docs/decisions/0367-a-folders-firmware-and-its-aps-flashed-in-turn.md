# 0367. A folder's firmware, and its APs flashed in turn

- Status: Accepted (Griff, 2026-11-14: "build 1, 2, 3, 6", of the gaps a comparison with Arista's CloudVision ranked; 1 is AP firmware: scheduled, staged, with a compliance view). This is its second part, on 0361's images and its flash
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0361 (the images, and a flash when asked), 0079 (a folder says which agent its APs run), 0188 (blocks of time), 0218 and 0344 (maintenance, and a test window)

## Context

- **0361 gave the manager images and one AP flashed when a person asks.** A site of thirty APs is still thirty clicks, each watched.
- **What a person does by hand is a rule:** flash one, wait for it to come back and serve, then the next; at night; and stop when one goes wrong.
- **A folder holds more than one kind of AP.** One build of a port is for that port's boards; OpenWrt's own release is for the rest. One release named for a folder would leave half of it out.
- **Some APs hang as they restart after a sysupgrade,** and want their power taken away and given back. The manager cannot do that. It must not flash the next AP into the same hole.

## Decision

### A folder names the releases its APs run

- **`system.firmware.releases`,** a Locations setting, inherited as any is: the releases, each one the manager keeps images of (0361).
- **Each AP runs the first of them, in the order they are named, that has an image for its board.** An AP whose board none has an image for keeps what it runs, and is said to.
- **None named, as unless set, every AP keeps what it runs.** A folder below one that names some sets its own empty list to keep out.
- **A release the manager keeps no image of is refused when it is named,** as an agent release is (0079). The check is the API's, not the log's, so replaying old changes never fails over a release since let go.
- **The setting is the manager's own:** no AP is sent it, and naming a release gives no AP a new config.
- **Going back is naming the release before.** The manager flashes whichever AP runs another than the one named, older or newer.

### The manager flashes them in turn

- **It looks every minute.** For each node where releases are named, of the APs that take them from there:
  - **One at a time.** While one is asked, flashing, settling, or came back wrong, no other is asked.
  - **In their hours:** `system.firmware.windows`, blocks of time in the AP's local time (0188), `02:00-05:00` every day unless set. A flash asked from an AP's own page waits for none.
  - **The one with the fewest clients first,** of those that wait, have called in the last three minutes, and are in their hours.
  - **Not an AP in a test window (0344) or in maintenance (0218).**
- **The flash is 0361's:** the same action, asked by `aeolus`, with the same checks on the AP before anything is written.
- **The next is asked only once the last is well:** back on the release, up ten minutes, every radio that serves networks up with all of them.

### What holds a rollout, and what lets it go on

- **An AP whose own checks refuse the image holds nothing.** Nothing was written. It is said (`firmware-refused`, a warning, with the AP's own words), and not asked again until the manager has another image of the release for its board.
- **An AP that came back on another release, never restarted, or has not been heard from since it said it flashes, holds the rest** (`firmware-failed`, a warning that says how many wait behind it; its offline alert comes as for any AP).
- **The rollout goes on by itself once that AP runs the release and is well:** after its power was cycled, or it was flashed from its own page.
- **Or once it is put in maintenance:** a person has taken it in hand, and it is passed over.
- **An AP that never took the asking up is asked again half an hour on.**
- **Nothing is kept of a rollout but the flashes asked (0104) and what the APs report.** How each AP stands is worked out from those at each look, so a restart of the manager loses nothing, and there is no state to mend by hand.

### It is shown

- **The folder's Settings, Firmware:** the releases, as tick boxes of those the manager keeps, and the hours.
- **The APs list:** a chip beside an AP that does not simply run its release: *firmware waits* (for its hours, or its turn after which AP), *asked*, *flashing*, *settling*, *refused*, *did not take*, *not back*, *no image*, *not known*.
- **An AP's page, under About:** the release it should run, where that is named, and how it stands.
- **`GET /v1/firmware/rollout`** gives the same for a folder's APs.

## Consequences

- **A site's firmware is one setting.** Staging is the tree: name the release at a test folder first, then at the site.
- **Each AP takes ten to fifteen minutes of a window:** a dozen APs fit in three hours, and what is left goes on the next night.
- **One bad flash costs one AP, not a site.** The price is that a rollout waits for a person where an AP hangs.
- **An AP whose agent is from before 0361 is not flashed:** the manager does not know what it runs, and says so.
- **The module feed still has to be on the manager before a build with a new kernel is named** (0280): the manager does not check that it is. Where it is not, the first AP flashed comes back with a VXLAN network down, is not well, and holds the rest: one AP, as above.
- **Two folders' rollouts run side by side.** One AP at a time is of those a node's releases are named for, not of the whole Org.

## Not yet

- **Fetching OpenWrt's own images by release** for the boards a site has, from downloads.openwrt.org through the manager, as packages are (0069). Until then an image is added by a person.
- **Saying that a newer OpenWrt release is out.**
- **A check, before a release is named, that its build's module feed is on the manager.**

## Checked

- **Go tests** hold how an AP stands from what the manager knows (in and out of its hours by its own zone and days; a test window; maintenance; asked, flashing, settling, well; refused by this image and by another; not taken; not back; a restart long after its flash), and a rollout end to end against the API: the AP with the fewest clients asked first, the other waiting its turn until the first is back and well, a refusal said in an alert and not asked again until there is another image, and naming a release giving no AP a new config.
- **The alerts' own test** holds each of the three kinds and its words.
- **In the UI harness:** the releases and hours on a folder's Settings, the chips in the APs list, and the standing on an AP's page.
- **Not proven yet: a rollout on real APs.** It waits for a real flash by the manager to be proven first (0361), on Griff's word.
