# 0468. The integration is `aeolus_wifi_manager`, in a repository the Marketplace takes

- Status: Proposed. The name is Griff's (2026-12-23: "rename ours to aeolus_wifi_manager"); the second repository and its name are Claude's proposal, and Griff's to accept
- Date: 2026-12-23
- Proposed by: Griff. Written up by Claude
- Builds on: 0460 (the read-only integration), 0459 (the repository it ships in)

## Context

Two things were found on 2026-12-23, both by reading Home Assistant's own pages after Griff said HACS had become the Marketplace.

- **HACS is part of Home Assistant since 2026.11** (2026-11-04), as the Marketplace, under **Settings > Marketplace**.
  - It lists integrations, dashboard cards, themes and templates. It does not install apps, which still come from an app repository, and blueprints are not in it.
  - A repository that is not in its catalog is added there with **Add from link**. The old HACS goes on working on Home Assistant 2026.10 or older, and gets no new releases.
  - Its catalog is still the repository `hacs/default`. A listing is a pull request there by the owner, and takes: the HACS action and hassfest passing on the repository, a full GitHub release (a tag is not enough), a brands entry, a description, topics, issues and a README. Its pages say new additions take months to be reviewed; three merged that December had waited 6 to 9 days.
  - Our guides said "through HACS" everywhere, which a person on 2026.11 or later no longer finds.
- **The catalog already has an integration named Aeolus, with the domain `aeolus`:** `jasonjhofmann/aeolus`, which manages CO2 and ventilation. Ours had the same name and domain (0460).
  - Home Assistant keeps a custom integration in `custom_components/<domain>`, so the two could not be installed in one Home Assistant: the second would overwrite the first.
  - A listing of ours under that domain would collide with one that is there.
  - Nobody outside has installed ours yet (published on 2026-12-22, announced nowhere), so a rename costs nothing now and would cost every installed entry later.

- **The Marketplace's rules are one item to a repository, and no apps.** "A repository holds one item of one type", and it "refuses repositories with apps for Home Assistant OS". Ours held the app and the integration both (0459, 0460).
  - Its code is milder than its rule: it, and HACS, refuse an app repository only where there is no `custom_components` folder. So ours could be added from its link. A person reviewing a catalog listing goes by the rule.

## Decision

- **The integration's domain is `aeolus_wifi_manager`,** and its folder `custom_components/aeolus_wifi_manager`.
- **Its name is "Aeolus Wi-Fi Manager",** in `manifest.json` and `hacs.json`: the app's own name. "Aeolus" alone is the other integration's in the Marketplace's list.
- **Nothing else of it changes.** Entity names come from the manager's and the access points' names, so they are as before. The blueprints filter on the new domain.
- **It has a repository of its own, `WiFiGUY512/aeolus-homeassistant-integration`:** the integration, its guide, the blueprints, the examples and a workflow that runs the HACS action and hassfest. `make-integration.sh` makes it for a release. The app's repository keeps the app alone, and `make.sh` no longer puts the integration there.
- **It gets a full GitHub release for each Aeolus release that changes the integration,** with that release's tag, made after the workflow has passed.
  - Amended 2026-12-29: a fix of the integration alone does not wait for an Aeolus release. It takes the next patch number after the integration's own last one: v0.438.1 follows v0.438.0.
- **Its manifest's links are its own repository's** (2026-12-29): the documentation and the issue tracker. They named the manager's repository, and the Marketplace's review asked for this on 2026-12-28.
- **What the full review asked for** (2026-12-29): the diagnostics download leaves out who took an alert in hand, their note, and the words of a maintenance; and the alert event does not fire again at a poll that failed.
- **It is listed** (2026-12-29): the catalog took it at v0.438.2. Its page leads with searching for it, as the reviewer suggested, and **Add from link** is what to do where the search does not find it.
- **Its page says first what Aeolus is, and that the manager installs inside Home Assistant** (2026-12-30). Griff read it in the Marketplace as a new user would, and it said neither: it described the integration, and asked for a manager as if that had to be somewhere else. It now has the app as step 1, with its button, and the integration as step 2.
- **There is no migration from `aeolus`.** A Home Assistant that has the earlier one removes its entry and the integration, restarts, and installs this one; the integration's front page says so. The earlier folder is not written by the new one, and is not removed by it.
- **`hacs.json` loses `render_readme`,** a key the Marketplace's reference no longer names.
- **The guides say Marketplace,** with HACS named for Home Assistant 2026.10 or older: both repositories' front pages, the app's Documentation tab, the public front page, `docs/home-assistant.md` and the test matrix.
- **A listing in the Marketplace's catalog is not made here.** It is an outside submission, and Griff's to send or to tell me to. What it still needs is under "Not shown".

## Shown

- The integration's 37 tests pass under the new domain on both harnesses: Home Assistant 2026.2.3 (Python 3.13) and 2026.10.4 (Python 3.14.2). The manager in them is made up, from the demo's recorded answers. pyflakes is clean.
- **hassfest** (Home Assistant's image of 2026-12-19) finds the repository `make-integration.sh` makes valid: 1 integration, 0 invalid. It ran here, not yet on GitHub.
- One of the tests makes that repository, and checks that it holds one integration, no app, the version, and no placeholder.
- The blueprint tests load both blueprints with the filter on the new domain.

## Not shown

- **The Marketplace itself.** No Home Assistant 2026.11 or later has had this integration added from its link. The steps in the guides are Home Assistant's documented ones, not ones we pressed. No test harness carries 2026.11 or later yet.
- **The HACS action.** It reads the repository on GitHub, so it can run only once that is made.
- An install over the earlier `aeolus` one.
