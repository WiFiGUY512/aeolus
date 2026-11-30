# 0361. An AP's firmware, from the manager

- Status: Accepted (Griff, 2026-11-14: "build 1, 2, 3, 6", of the gaps a comparison with Arista's CloudVision ranked; 1 is AP firmware: scheduled, staged, with a compliance view). This is its first part: the images, and one AP flashed when a person asks. The schedule, the staging and the compliance view are 0367
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0069 (running without the internet), 0079 (the agent from the manager), 0104 (actions), 0248 and 0343 (packages back after a sysupgrade), 0344 (a test window)

## Context

- **Aeolus manages its own two halves, and not the firmware under them.** The agent comes from the manager, on trial, and rolls itself back (0079). Packages come back by themselves after a sysupgrade, before the network (0248, 0280, 0343). The sysupgrade itself is a hand job at each AP: copy the image, check its hash, `sysupgrade -T`, `sysupgrade`.
- **Every site of every size has to flash OpenWrt.** It is the largest gap the comparison found.
- **OpenWrt hardware needs an image a board,** where a vendor ships one line for its own models.
- **A sysupgrade image says what it is.** OpenWrt's build appends metadata to each, which the AP's own sysupgrade reads before it writes: the boards the image is for, and the release it is a build of (its version and revision).
- **An AP can say the same of what it runs:** `ubus call system board` gives its board's name, and the version and revision of its image. Until now the agent reported the version alone, which is `SNAPSHOT` for every build of a port.

## Decision

### The manager keeps images

- **In `firmware` beside its databases** (`--firmware`, or `off`): each image under its SHA-256, with a record of what it is.
- **It reads what an image is from the image:** its boards, version, revision and target. No one has to say which AP an image is for. A file with no such metadata, as a factory or initramfs image, is refused.
- **An admin at the Org gives it one** on the Org's Settings tab (`POST /v1/firmware`), and lets one go. A sysupgrade image put in the directory by hand is taken in within a minute, as module feeds are (0171).
- **A release is the images of one build,** named by version and revision: `25.12.5-r33051-f5dae5ece4`. OpenWrt's own release is one for all its boards; one build of a port is one for the boards of that port.
- **An image of a config form above 1.0** (`compat_version`) is kept, and said to be so: an AP whose config is of an older form refuses it, and the manager never forces one.

### An AP says which image it runs

- **Its state report gains `firmware`:** the distribution, version, revision, target, board and kernel, and a port build's tag where its image names one (0260).
- **The manager tells from that** which release an AP runs, and which of the releases it keeps have an image for the AP's board.
- **An AP's timeline says a change of firmware by build,** where it said it by version, and missed every flash from one snapshot to the next.

### A person asks an AP to flash itself

- **On the AP's page, under About: Flash…,** with the releases there is an image of for its board. It takes the `aps` right on the AP (0177).
- **It is an action (0104), `firmware`,** one open at a time for an AP. The AP is handed the image's SHA-256 and size.
- **The AP checks before it writes anything** (`aeolus-firmware`):
  1. `/tmp` has room for the image, with 4 MiB to spare;
  2. the image comes from the manager, over its pinned certificate, a fetch cut short going on from where it stopped;
  3. it is the size and has the SHA-256 it was asked to flash;
  4. the AP's own `sysupgrade -T` takes it: its board, its form, and the config it would keep.

  Where any fails, nothing is written, and the AP says why.
- **Then it brings the kept copies of its packages up to date** (`aeolus-packages keep`), so that they go back before the network (0248, 0343), and says that it flashes.
- **The agent tells the manager first,** and only then leaves the mark the flash waits for (two minutes at the most). Then `sysupgrade`, keeping the config, as by hand.
- **Not while something is under way that a restart would cut short:** an apply, an agent update on trial, a client test, another flash. Not in a test window (0344), where the AP holds still: the manager does not ask, and the AP would not do it.
- **What came of it, the AP's reports tell:**
  - *flashing*, from when it said so until it has restarted and reported, 15 minutes at the most;
  - *flashed*, where it then reports the release;
  - *did not take*, where it reports another, or never restarted;
  - *not back*, where it has not been heard from since.

### The image is handed out by its hash

- **`GET /v1/firmware/files/{sha256}` asks for no token,** as a package from the feed cache asks for none (0069). An image is a build of OpenWrt, not a secret, and is named by a hash that cannot be guessed or listed.
- **The AP trusts what it gets by the hash it was handed** over its own authenticated line, not by where the file came from.

## Consequences

- **A flash is a click and a few minutes,** with the checks a careful person makes by hand made every time.
- **Nothing is scheduled or staged yet.** A folder cannot name the release its APs should run, and the manager flashes no AP by itself. That is 0367, which builds on this action.
- **An AP that hangs as it restarts after a sysupgrade is not brought back by the manager.** It is said to be *not back*, and its offline alert comes as for any AP. The staging of 0367 halts on it.
- **After a flash to a build with a new kernel, the kernel modules beyond the image come back before the network only where that build's module feed was on the manager first** (0280), exactly as after a flash by hand. Where it was not, they come back once the network is up, where the manager has them at all; a network on VXLAN is down meanwhile.
- **An image built again under the same version and revision is the same release** to the manager: an AP that runs the first build is said to run the release. Flash it again from its page to change that.
- **An agent from before this says only a version.** Its AP's firmware is not known to the manager, and it cannot be asked to flash, until its agent is this one.
- **The images take the manager's disk:** some 10 to 20 MB each.

## Checked

- **Go tests** hold the reading of an image (signed and not, a config form above 1.0, files that are no image), the store (kept once under its hash, taken in from the directory, let go), the routes (who may give and flash, what an AP is handed, a fetch from the middle, a flash in a test window), and how a flash stands from the reports after it.
- **The flash script runs against a fetch and a sysupgrade of the test's:** flashed only where the image came whole, is the one asked for, and is taken; a fetch cut short goes on; each refusal says why and leaves no image behind.
- **On the W-318 test unit, 2026-11-14** (port -159, BusyBox ash), the script itself with a real image of its board and the AP's own `sysupgrade -T`, the flash alone stubbed: 19.6 MB checked, the copies of its packages kept, and "flashes" said, in 9 s. A file that is no image was refused in the AP's sysupgrade's own words. BusyBox's `tr` knows no character classes, which the test on a PC had not shown: fixed.
- **In the UI harness:** the images on the Org's Settings tab, one given and one let go, a file that is no image refused; Flash… on an AP's page, and the asking shown under About and in what was asked of it lately.
- **Not proven yet: a real flash by the manager.** It waits for Griff's word, on the W-318 test unit, which serves no clients.
