# 0446. The outside review's third pass, and two weeks of rest

- Status: Accepted
- Date: 2026-12-13
- Proposed by: the third outside review (R3, of 0444), and Griff's decisions on it, 2026-12-13: correct its two reproducible defects and the feed cache's late asker, rerun the regression checks and the project's own, prepare a release candidate with a verified backup and rollback, and return the results before it is deployed; once it is approved, two weeks of stabilization, with no new features and 0445 deferred, and defects, performance and friction recorded as they are met.
- Refines: 0443, 0444
- Defers: 0445

## Context

R3 passed all fifteen of R2's checks again, and found two defects. Both were reproduced here on the R3 build before anything was changed:

1. **Adopt's review answered out of order.** The review reads the site, its profiles and a preview, one after another. A late answer for Site 01 drew over a finished review of Site 03 while the picker still said Site 03, and Apply put the AP in Site 01.
2. **A draft changed during Apply was lost.** While `POST /v1/changes` was outstanding the page could still be edited. When it answered, the page was settled and drawn again, and the edit went without a word.

Separately, the feed cache (0069) could fetch the same file from OpenWrt twice. A request that looked before the first fetch landed, but reached `fetch` after it had ended, asked again.

## Decision

### Adopt's review is current, or it is not shown

- Each Review is numbered. Its answers are used only while it is the latest review, the site picked is still the one reviewed, and the form is still on the page. That is checked after each read (the site, its profiles, the preview) and again just before Apply.
- A preview whose box a later review has taken is not shown (`confirm` refuses one whose "Checking…" line is gone).
- At Apply, a form that says other than what was reviewed applies nothing: "The form changed since this was reviewed: review it again."

### Apply holds the page still

- While a change is being made, the page it was made on is inert and marked busy, and Apply says "Saving…". Nothing on it can be changed, so nothing is lost when it is drawn again.
- **It is saved:** the page is drawn again, with "Saved as change #N", as before.
- **It fails:** the page is let go, Apply is offered again and has the focus, and the error is shown at it. The draft is as it was. It can be edited, reviewed again and applied.
- **The person moved to another page while it was made:** that is not asked about. What came of it is said on the page now shown: "Saved as change #N", or "The change was not saved: *why*", in the problems style. The draft of the page left is gone, and the notice says so by saying the change was not made.
- Closing or reloading the tab while a change is made asks first.

### Other changes on the page

- Applying draws the page again. If another part of the page holds changes not saved (another form, or the page's Save… draft when applying from a form), Apply asks first: **Other changes not saved**. "Go back" applies nothing and keeps everything. "Apply anyway" applies, and the other changes go.
- A Save… draft's own fields are its own. A field of a card's form that feeds the page's Save… is marked as part of it, so applying that save does not ask about itself.
  - A field is marked only while its own input or change event is being dispatched. A change told while another event is dispatched, such as a click in the same turn, does not take a field typed in elsewhere. That was found running the checks, where a script typed in Add a network and clicked a switch at once.

### The feed cache

`fetch` looks again after it has claimed the fetch, by the same rule `ServeHTTP` uses (present, and for an index, younger than its age), and asks upstream only if the file is still wanting. Waiters are released either way. `TestALateAskerTakesTheFetchJustEnded` holds the late request between its look and its fetch: before the change it failed every run, after it passes.

### Two weeks of rest

Once Griff approves this release candidate and it is deployed, two weeks of stabilization begin:

- **No new features.** 0445 stays Proposed and unbuilt.
- **Defects found are fixed** as narrowly as they can be. Each fix comes with a check that fails without it.
- **What is met is written down** in `docs/stabilization.md`, as it is met:
  - defects, with how each was found and what became of it;
  - performance observations, measured where they can be;
  - workflow friction: what was slow, unclear or easy to get wrong.
- At the end, what was recorded decides what comes next, 0445 among it.

### The release candidate

- It is built as `deploy/release.sh` builds a release, from the candidate's commit, and is offered with the SHA256SUMS of its files. It carries main's fixes up to it: the feed cache's late asker and, from main, Activity's same-millisecond order (#573).
- **Before deploying:** a backup of the manager, made with Back up now, then downloaded. On the manager host, `aeolus restore -list -from <it>` checks that it is whole.
- **To roll back:** `aeolus-update v0.418.0` on the manager host. Nothing in the database changed between v0.418.0 and the candidate (the candidate changes the UI, the feed cache and the order of Activity), so v0.418.0 runs on the data the candidate left.
  - If the data itself must go back: stop the service, then `aeolus restore -force -from <the backup>`, then start it.
  - That loses every change made after the backup, so it is for damaged data, not for a release that misbehaves.
  - A backup holds no record of the APs and clients: those are kept as they are.
- **Verified before it is offered,** on a Linux host from the release files themselves, run as a plain user with every path in a scratch folder and the manager on 127.0.0.1 alone. Nothing was installed.
  - v0.418.0 was put up on an empty folder, given changes, and backed up through the API as Back up now does.
  - The candidate ran on that data and made a change.
  - v0.418.0 ran again on what the candidate left, read both, and made a change of its own.
  - The backup was listed (`-list`, whole), then put back with v0.418.0 and again with the candidate. Each time only what the backup held was there.
  - Built twice from the same tag, v0.418.0's files came out byte for byte the same.

## Consequences

- **A page cannot be edited for the moment a change takes.** On a slow link that is longer, and "Saving…" says so.
- **Apply anyway can let another form's changes go,** but only after a question that says so.
- **Moving away during a save that then fails** loses that page's draft. The page shown says the change was not saved.
- **The regression checks** gain six for Adopt (a late site page, a late preview, late profiles, a second finished review, a picker changed after a review, a form changed just before Apply) and four for Apply (the page held, a failure keeping the draft, the page's own form not asked about, another form asked about) and one for moving away (saved, and failed). The R3 build fails the Adopt checks that the earlier guards did not cover, and loses the draft.
