# 0426. Firmware fetched by model

- Status: Accepted (Griff, 2026-12-01: "yes build the firmware fetching per model", on being told that 0425's pulldowns hold only the images the manager keeps, the W-318's build alone on the lab manager)
- Date: 2026-12-01
- Proposed by: Griff. Written up by Claude
- Refines: 0425 (a kind of AP's firmware), 0367 (Not yet: fetching OpenWrt's own images), 0361 (the images the manager keeps), 0069 (running without the internet)

## Context

- **0425 gave each kind of AP a pulldown of releases,** listing only the images the manager keeps. An image was added by hand, one file at a time, on the Org's Settings.
- **Both kinds of image the lab runs are published with a hash:**
  - **OpenWrt's own releases:** `downloads.openwrt.org` has `.versions.json`, the releases there are. Each release has a `profiles.json` for each target, which gives each profile's boards (`supported_devices`) and each image's type, name, SHA-256 and, since 25.12, size.
  - **The openwrt-arista port's releases on GitHub** (WiFiGUY512/openwrt-arista-installer): each release carries an `index.json` giving each model's boards, its target, and its sysupgrade image's name, SHA-256 and size. GitHub also gives each asset's SHA-256 (`digest`).

## Decision

### The sources

- **A manager fetches from `--firmware-sources`** (`AEOLUS_FIRMWARE_SOURCES`): a list of `openwrt`, `openwrt=<base URL>` (a mirror) and `github:<owner>/<repo>`; or `off`.
  - **Unless set:** `openwrt,github:WiFiGUY512/openwrt-arista-installer`.
- **A source answers for a board, and for the target its APs run,** as they report it (0361).
  - **OpenWrt:** the newest three releases of the stable series, with no release candidates; and the newest of the series before. The release offered is `profiles.json`'s `version_number`, then `version_code`.
  - **A port on GitHub:** the newest six releases with an image for the board, drafts left out and pre-releases said to be for testing.
    - The release offered is `index.json`'s OpenWrt version, then its revision.
    - The image is kept under its build's tag, so it says its build (0260).
    - An image whose hash GitHub and the index do not agree on is not offered.
- **A board is matched by the name OpenWrt gives it now (0174),** on both sides.
- **What a source said is kept a while:** a list of releases for an hour, a release's own file for a day, a failure for five minutes. The page can be opened again without asking the sources again.
- **More kinds of source are one more type:** a source is an interface (`firmware.Source`).

### Fetching

- **Only an admin at the Org,** as adding an image by hand is, and only an image a source offers now: the manager fetches no address it is given.
  - `GET /v1/firmware/catalog?board=&target=` lists what the sources offer for a kind, each said to be kept or not, and why a source could not be asked.
  - `POST /v1/firmware/fetch {board, target, sha256}` fetches one.
- **The image is kept only where its SHA-256 is the one its source gives,** and where it is a sysupgrade image of the size allowed, as one added by hand is. Otherwise nothing is kept, and the refusal says why.
- **It is kept as one added by hand is,** by whoever asked: in the Org's Firmware list, and then a release a kind may be named to run.
- **Nothing is fetched by itself,** and nothing is flashed by fetching. The manager reaches out only when an admin opens a kind's list or picks an image to fetch.

### Shown

- **In each kind's pulldown (0425), for an admin at the Org:** a group, *Fetch, then run*, of what the sources offer and the manager does not keep. Each is named by build or release, marked *testing* where it is one, with its size where the source gives one.
- **Picked, it is fetched there and then:**
  - the line says so;
  - once kept, it joins the releases above and is the one picked;
  - it is a draft of the page's save, like any pick.
- **While it fetches, the page is not drawn again under it.**

### Without the internet

- **A manager with no way out still works as before (0069):** images added by hand, the pulldowns as 0425 has them.
- **A source that cannot be asked is said so under its kind,** and the rest of the list is shown.
- **`--firmware-sources off` asks none.**

## Consequences

- **A site's firmware can be picked from a list without carrying a file to the manager.** The manager's disk takes each image fetched, some 10 to 25 MB.
- **Two builds of a port on one OpenWrt revision are one release to the manager (0361).**
  - The port has several: builds -155 to -239 are all r38195.
  - Only one build of a revision is offered for a kind, the newest. Where one is kept, none of the others is offered.
  - An AP on one of them stands as running the release, whichever build it runs.
  - Telling port builds apart by their tag, in what the manager keeps and in what an AP reports, is its own change: built as 0427, where each build is a release of its own and is offered apart.
- **A port build with a new kernel still needs its module feed on the manager before it is named** (0280, 0367): fetching the image does not fetch the feed.
- **OpenWrt's 24.10 files give no size,** so none is shown for them.

## Checked

- **Go tests (internal/firmware):**
  - A fake of OpenWrt's downloads and of a port's releases.
  - What is offered for the R7800: the three newest 25.12 releases with an image for it, as 25.12.4 has none, then 24.10.8. Release candidates and the factory image are left out.
  - Nothing is offered without a target, and nothing is said to be wrong.
  - The C-360: under its old board name, a pre-release said to be for testing, a draft left out.
  - The W-318's image, whose hash GitHub and the index disagree on, is not offered.
  - What was read is not asked again within the hour, and is asked again after it.
  - A fetch is kept under its tag with its build. Fetched again, it is the one kept. One with another hash is refused and not kept. One not there is said so.
  - The sources' list is read as written, and bad entries are refused.
- **Go tests (internal/api):**
  - No source: 404.
  - The kinds say the target and that an admin may fetch.
  - The catalog says what is kept. An operator may neither read it nor fetch.
  - An image no source offers is refused.
  - A fetched release may then be named for the kind.
- **Against the real sources, 2026-12-01 (listing only, nothing fetched):**
  - The R7800 and the OpenWrt One: 25.12.6, .5, .4 and 24.10.8.
  - The C-360, W-318 and C-200: the port's builds -255 (testing), -239, -159, -157, -155 and -112.
  - The C-460: build -247.
  - No source failed.
- **In the UI harness, with a fake of both sources:**
  - The Org's Settings offer 25.12.7 for the R7800 and build -170 (testing) for the C-360.
  - 25.12.7 was fetched, picked, previewed and applied, with no AP given a new config, and listed under Firmware as added by griff.
  - On a C-360's own Settings, build -170 was fetched from the port's source, kept under its tag, and picked.
