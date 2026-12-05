# 0427. A port's builds told apart by their tags

- Status: Accepted (Griff, 2026-12-01: "yes build 0427, tell the builds apart by tag", on being told that port builds on one OpenWrt revision are one release to the manager)
- Date: 2026-12-01
- Proposed by: Claude, at 0426's end. Built by Claude
- Refines: 0361 (the images the manager keeps), 0367 (a folder's firmware and its rollout), 0425 (a kind of AP's firmware), 0426 (firmware fetched by model), 0260 (a port build's tag)

## Context

- **A release was named by its version and revision:** 25.12.5-r33051-f5dae5ece4, as an image's metadata and an AP's board description each say them.
- **The openwrt-arista port builds many times on one revision of OpenWrt.** Builds -155 to -239 are all SNAPSHOT r38195. The tag is the only thing that tells them apart, as v2026.10.17.1-159-ge6a703e.
  - The tag is in an image's file name, as the port's builder names its output (0260). It is not in the image's metadata.
  - An AP gives the tag in its board description, and its agent reports it as `build` (0260, 0361).
- **So, until now, the manager could not tell two builds on one revision apart:**
  - It kept the two builds as one release.
  - It offered only one of them to fetch (0426).
  - It counted an AP on any build of the revision as running the release, so it would not flash one build over another.
  - The lab needs to flash one build over another: the C-460's -208 against -247, and the C-360s' -159 against -255.

## Decision

### A release's name

- **A port's build is named by its release, then "+" and its tag:** SNAPSHOT-r38195-7edc67adad+v2026.10.17.1-159-ge6a703e (`firmware.NameOf`).
- **OpenWrt's own releases are named as before,** with no build.
- **The build comes from the same places as before:**
  - an image's, from its file name (0260);
  - an AP's, from the `build` its agent reports.
  - Only a tag of the builder's own form counts as a build. A revision may hold a "+" of its own, as r0+1192-a5e96c837ea, so only a tag after the last "+" is a build.
- **No agent change is needed:** agents have reported the build since 0260.

### Kept, listed and offered apart

- **Each build is a release of its own** in the Org's Firmware list, with the APs on it.
- **Each build is offered apart** in each kind's pulldown (0425), and among what the sources offer to fetch (0426).
- **A fetched build is named and picked by its full name.**

### Named for APs

- **A release named with its build names that build alone.** An AP on another build of the same revision waits, and is flashed with the build named, in its hours (0367).
- **A release named without a build names any build of that release** (`firmware.Names`). This is what every name meant before, so names already set keep their meaning:
  - An AP on any build of it runs it, and is not flashed.
  - Where it has to be flashed, it gets the newest image of the release for its board.
  - Such a name is shown as "any build of it".
- **An AP that reports no build counts as running any build of its release** (`firmware.Runs`). What it runs cannot be told from the build named, so the manager does not flash it again and again.
- **A flash is asked, and its outcome read, by the build of its image.** One asked from an AP's page names the image's build. The AP stands as flashed when it comes back on that build.
- **The page says a port's build by its tag:** "build v2026.10.17.1-159-ge6a703e". That holds in the Firmware list, the pulldowns, an AP's Flash list, its rollout line and its actions.

## Consequences

- **Two builds on one revision can now be named, kept and flashed apart.**
  - A folder that names a build flashes the APs on other builds of that revision.
  - A folder that names the release without a build still holds any build of it.
- **Two images made under one tag are still one release.** The C-460's fix2, labelled -208 with only ath12k.ko changed, is one example. As before, the image taken last is the one flashed.
- **An image added by hand under a name without its tag is kept with no build,** and is named by its release alone, as any build of it. To keep its build, add it under the builder's own file name.
- **What an AP's timeline says is unchanged:** it already tells builds apart (0396). The soak list goes by build, as before.

## Checked

- **Go tests (internal/firmware):**
  - Names with and without a build.
  - A revision's own "+" is not a build.
  - Two builds on one revision are two releases.
  - A name with a build fits that build alone; a name without a build fits the newest image of the release.
  - Names and Runs give the right answer for each case.
  - A port release offered on GitHub is named by its build, the same name the image gets once fetched and kept.
- **Go tests (internal/api):**
  - Two builds of one revision are listed apart, with the AP counted under its own build. Its page lists both, and says it runs one.
  - Its kind is offered both.
  - A build not kept is refused, and the refusal names the builds there are.
  - Named without a build, the AP on -159 is current. Named as -208, it waits.
  - Flashing -159, which it runs, is refused. A flash of -208 is asked for that image, named by its build.
  - The rollout's standings for a build named, another build running, a release named without a build, and an AP that reports none.
- **In the UI harness:**
  - The Org's Firmware list shows -208 and -159 apart, with the two C-360s on -159.
  - A C-360's pulldown offers both builds, and both builds the fake port source offers on one revision (-170 and -169).
  - A release named without its build shows as "any build of it", and the C-360s are current under it.
  - Picking -208 and saving it previewed "SNAPSHOT r38195-7edc67adad → build v2026.10.17.1-208-g52922ac". After the save, both C-360s on -159 wait to be flashed with -208.
  - Fetching -169 from the list kept it under its build and picked it by its full name.
  - A C-360's Flash list shows each build, and marks only -159 as the one it runs.
