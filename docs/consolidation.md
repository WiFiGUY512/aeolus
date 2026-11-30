# Consolidation inventory

Started 2026-11-13, when Griff asked for a pass over the old code and features: "fix things that don't really make sense anymore, or have a better way to do them. Even simple code reduction."

This is the map that pass works from. It lists what was found, what each finding would save, and how risky it is. It also says who decides:
- **internal**: behaviour stays the same, so it is done in small PRs with one theme each;
- **Griff's call**: a user would notice the change, so it waits for his yes, item by item, and gets a decision record;
- **owned elsewhere**: code that the session building features is working in now. It is only noted here.

Line counts are approximate and count non-test lines unless they say otherwise. Paths are from the repository root. The file is kept up to date as items land: each one is marked with its PR.

**Kept clean (#404):** CI's lint now runs `staticcheck` (its default checks but ST1005, as `staticcheck.conf` says) and ESLint's `no-unused-vars` beside `no-undef`. Both found nothing left after I1, so code nothing calls or uses fails CI from here on.

**The agent is compiled in CI (#410):** `TestAgentProgramsCompile` compiles each of the agent's 12 programs and every module with OpenWrt 25.12's ucode. Before it, nothing compiled them: a typo in `aeolus-agent` would have been found by an AP.

## Scorecard

Measured the same way at the commit the pass began from (68ee5402) and at main. The feature session added features over the same days (switch ports, steering in the client list), and its code is in the totals and in the repeated-lines figures; the pass's own share is the merged PRs' net.

| Measure | At the start | 2026-11-15, after #467 |
|---|---|---|
| Net lines of the pass's merged PRs (53) | n/a | −1,450 of code, +1,034 of comments, +955 of tests |
| Lint findings (staticcheck, unused JS variables) | 14 | 0, and CI fails on a new one |
| Go functions nothing calls | 17 | 12 (all used by tests) |
| Agent programs compiled in CI | 0 of 12 | 12 of 12 |
| Repeated code: lines in a run of 6 or more that occurs twice | Go 1,412 · agent 396 · UI 249 | Go 1,427 · agent 286 · UI 190. Go stood at 1,170 after #449; the features added since brought the rest |
| CSS classes nothing uses | 11 | 0 |
| Functions with a comment above them | Go 83% · agent 81% · UI 81% | Go 98% · agent 99% · UI 99% |
| Functions given a comment | n/a | 513: 250 in Go (#421, #422, #438, #449), 114 in the UI (#423, #440), 149 in the agent (#467) |
| Comments found above the wrong thing, put back | n/a | 6 (#418, #439, #440, #442) |
| Files over 800 lines | 23 | 21. It stood at 18 after #449, 3 of them the manager's Go; the features added since grew the rest |
| The longest Go file | 3,220 lines (`rendercheck.go`) | 1,197 (`cmd/publish/main.go`, which is not in the public tree); then 945 |
| Go functions over 80 lines | 64 | 71. It stood at 62 after #449; the features added since brought the rest |

**Read with this in mind:** between #449 and #467 the feature session added over a dozen features (0361, 0367 to 0381: firmware, alert handling, a guest portal, traffic limits, backups, the certificate, wired hosts, the IoT radio, balance). Their code is in the totals above and has not been through this pass, which is why the repeats, the long files and the long functions are up again though the pass took them down. The pass's own share is its PRs' net, in the first row.

**The agent (I9, I10 and its comments):** done, on Griff's word of 2026-11-14 ("start on the agent cleanup", then "merge it"). #454 went out alone as v0.343.0 and was watched on all nine APs; #467 followed.

**The items a user would notice (Y1 to Y11):** nine are done, Y1 to Y6 and Y9 to Y11 (decisions 0358 to 0360 and 0362 to 0366), three of them in part and said so in their rows: Y1, Y2 and Y6. Y7 and Y8 are left as they are, by Griff's word (2026-11-14: "Yes, leave both"): each turned out to cost more than it would save, as its row says. The list of Y items is closed.

**Not moved, and why:**
- **The long functions.** `fromReport` (480 lines), `stateReport.check`, `Server.assurance` and the like are each one run of sections, a comment a section, with locals they share. Cutting one into pieces would move it about and make it no plainer.
- **The agent's own helpers.** Seven daemons take `log`, `note`, `read`, `store` and `now` from `aeolus.base` (I9, #454), and one helper starts each program (I10, #467). `aeolus-agent` keeps its own copies on purpose: it must start whatever becomes of that file. So do the terminal, the capture tool and the hotplug helpers, each a few lines. The small byte helpers (`le16`, `le32`, `hexstr` and the like) were still written in several modules at this pass's end; the second pass folded them into `aeolus.frames` (S7, below).
- **What is left without a comment:** in the agent, 8 by this measure, each with its comment close by: shared with the function before, or standing above the function's own declarations. In the UI, 7: the 6 left on purpose and one that came since. In the manager's Go, 40: the 22 left on purpose after #449 (runs that make a type fit an interface, functions that share the comment of the one before, the publishing tool's), and what came with the features added since.

## What the pass looked at

| Area | Size | Tools and method |
|---|---|---|
| Go manager | 57k lines, plus 39k of tests | `deadcode`, `staticcheck -checks U1000`, greps for repeated shapes, reading |
| SQLite store (`internal/conditions`) | 5.6k lines, 38 tables, schema 42 | every table's shape, readers, and retention |
| HTTP API (`internal/api`) | 27k lines, 129 routes | the route table, each route's callers in the UI, MCP and agent, and repeated plumbing |
| UI (`internal/ui/static`) | 20k lines of JS | imports and exports, CSS use, chart and table code, fetches |
| Agent (`agent/files`) | 29k lines of ucode and shell | helpers copied between daemons, exports nothing uses, overlapping daemons |
| Decisions | 349 records | superseded and withdrawn records against the code, and every record still marked Proposed |

## The short answer

**The code is tighter than its size suggests.** Dead-code tools found about 20 unused Go functions. Every UI module is reachable, and every chart goes through `chart.js`. All 129 routes but two have a caller.

**Line-level clean-up saves about 1,700 lines** (about 2%), with no change anyone would see. Most of it comes from helpers that already exist but are used unevenly, and from small helpers copied between files.

**The real sprawl is in features and settings.** Some settings do nothing. Several settings do one job. Two capture decoders show the same frames. "Rogue" means a different thing on two pages and in the alerts. Five detectors each decide on their own whether a client is having trouble. A user would notice each of these, so they are Griff's call (below).

## Bugs found on the way

These restore what was meant, so they are fixed straight away.

| # | Bug | Where | Fix |
|---|---|---|---|
| B1 | **Fixed in #395.** **A sysupgrade drops the AP terminal (0198).** `aeolus-shell` is in the bundle but not in the keep list. The agent's `agent.json` survives, so it believes it has the whole bundle, and the terminal stays broken until the next agent release. | `agent/files/lib/upgrade/keep.d/aeolus` | Add the line. Add a test that every file under `agent/files` is kept, so the next new file cannot be missed. |
| B2 | **Fixed in #395.** **Two agent lints never check `aeolus-shell`.** Their file lists are written by hand. | `internal/rendercheck/agent_test.go:412`, `:893` | Use the glob that `:627` already uses. |
| B3 | **Fixed in #396.** **Scan-radio states show as raw words** on the AP page and the APs tab ("waiting", "healing", "missing"). Their word maps key on `'waiting for scan radio'`, which the manager refuses in a report. `health.js` has the right map. | `internal/ui/static/views/ap.js:353`, `views/sections.js:63` | One word map for the three places. |

## Internal: done without asking

Ranked by lines saved times confidence, divided by risk. Each row is one PR.

| # | Theme | Saves | Risk | Notes |
|---|---|---|---|---|
| I1 | **Done in #397.** **Go dead code.** Remove `scopeOf`, `As`, `usageOf`, `termSession.reading` and `.ended`, and `digitsOnly`. Replace `contains`/`slicesContain` with `slices.Contains`. | ~70 | low | `As` is named in 0205 and in a comment in `mcpadapter/adapter.go:51`; it is the same as `asHeld(h, actor, nil)`. `Server.AssureAt` went too, then came back in #401: the local UI harness (`cmd/uidev`, outside the repository) seeds its test history with it. |
| I2 | **Done in #403** (left: `offset`, `after` and `minutes`, whose bounds differ; the 7 inline `apNode` checks; 6 inline name lookups that word an unknown AP their own way). **API request helpers used everywhere.** `intParam` and `hoursOf` replace 16 hand-written `hours` parsers and 4 `limit` ones; `namer` replaces 12 identical name closures; 6 handlers range over `mayView` instead of copying its loop. They are together in `request.go`. | ~240 | low | Handlers keep reading their own `time.Now()`. Seven 400 messages now share one wording ("hours: from 1 to 720"); nothing tests or shows the old text. |
| I3 | **Done in #406 and #407:** `collect` reads the 29 plain row loops, with `orNil` for the 8 readers whose callers take nil for none; `stampOf`, `stampOrNil` and `msOf` read the store's times in the Scan (49 readers), and a node's ID is scanned straight into its field (24). An apply and a state report are each read by one function (#419). Left as they are: the readers that also select an ID, whose columns differ, and the loops that build maps or skip rows. **Store row reading.** A generic row reader (57 `rows.Next()` loops, 6 per-type readers), stamp and ms time scanners (42 + 22 sites), and one reader each for applies (now 4), states (3), APC events (2) and events (2). | ~500 | low | Each caller keeps returning what it returns now, nil or `[]`: that decides `null` or `[]` in the JSON. Recordings keep their lenient time parsing. |
| I4 | **Done in #408, #409 and #420** (`api.js` asks and reads an answer in one place each). Left on purpose: the three "redraw in place" wrappers of the chart panels, which one helper would shorten by about 15 lines, and the inline-edit handler. **UI helpers and dead code.** One `svg()` (5 copies), the unused `tile()` and the never-taken `clientsPanel` branch, about 15 unused CSS rules, exports used only in their own file, `api.js` fetch handling (6 copies), chart-panel helpers (redraw-in-place ×3, the `++asked` guard ×3, heading ×8, span store ×8), exact copies of formatters, and the inline-edit handler (2 copies) moved to `pagesave.js`. | ~300 | low | Only exact copies of formatters are merged. Near copies word things differently, and merging them is a visible change (Y10). |
| I5 | **Done in #401.** **The same data fetched two or three times.** The folder Overview fetches `/v1/usage?hours=24` three times every 30 s; the AP Overview twice; the client page fetches `/v1/minutes` twice every 60 s. | ~0 | low | Faster pages, fewer queries on the manager. `api.js`'s `shared()` lets callers share one answer for a second after it comes; seen in the UI harness as one request where there were three, and one where there were two. |
| I6 | **Done in #411:** eleven copies call `read_json`; four that do more inside their `try` stay. **Agent JSON reads.** `aeolus-agent` writes the same read-and-parse idiom 19 times beside its own `agent_json()` helper. | ~65 | low | One file. The helper moves above its first caller (strict mode). |
| I7 | **Done in #402.** **One frames module for the agent.** `probe.uc` and `wiretest.uc` carry identical byte and frame helpers (`bytes`, `u16`, `get16`, `u32`, `get32`, `pad`, `mac`, `mac_text`, `ip4`, `ip4_text`, `checksum`); `hexstr` is in `clienttest.uc` and `rrm.uc`. | ~110 | low | Covered by the goldens and `TestAgentProbeFrames`. Look-alikes that differ stay apart: journey's `ip6_text` and `get32`, and capture's `u32` and little-endian helpers. `journey.uc` and `capture.uc` take their identical copies from it too. `hexstr` stays twice (3 lines). |
| I8 | **Store: the one-time backfill.** `AddStepsOnce`/`Marked` and `countKeptTests` ran once long ago, and on any store made since they do nothing. | ~90 | low | The `marks` table stays until a schema bump. |
| I9 | **Done, as `aeolus.base`** (Griff, 2026-11-14: "start on the agent cleanup"): `log`, `note`, `read`, `store` and `now`, taken by seven daemons (ble, journey, live, prober, rrm, steer, clienttest); the agent itself, the shell, the capture and the hotplug scripts keep their own. Compiled and run on a bench AP before it was pushed. **Agent: one helper module for `log`, `read`, `store` and `now`.** Copied into 6 to 8 daemons. | ~125 | medium | It may import only `fs` and `log`, so that a daemon still starts in the window after a sysupgrade when modules are missing (0234, 0237). One module on every daemon's start path is a single point of failure, so it ships alone and is watched on the test APs first. |
| I10 | **Done:** `instance` in `etc/init.d/aeolus` starts each of the eight; the agent's own stays unnamed. The init test now holds each one's command, respawn and stderr, and passes on the script as it was. **Agent `init.d`: one procd instance helper.** 7 instances repeat 6 to 7 lines each. | ~25 | medium | The agent's own instance stays unnamed. |
| I11 | **Done in #412** (the report's per-element checks stay, as a second line on what an AP sends). **API small batch.** Rename handlers for clients and Bluetooth (near copies), the capture opening and pcapng headers, the timeline and activity wording, the bucket grid, and the per-element checks in `stateReport.check` that `readReport` makes unreachable (0290's trims run first). | ~110 | low | |
| I12 | **Step 1 done in #413:** each table that ages out is one rule in `aging.go`, held to its column's type and to its writer by tests. **Step 2 done in #430:** the two hourly loops are one, `Server.Forget`, started with the manager's other loops; it says what went in one log line. `dhcpwatch` still forgets what it heard itself. **One retention table.** About 166 lines of prune functions and 70 of callers, across two hourly loops and `dhcpwatch`, become about 22 one-line rules and one loop. | ~150 | medium | **The trap:** a rule with the wrong time unit deletes every row (an INTEGER column against a TEXT cut) or none. Every rule gets a test with one old row and one new row. The uplink, steer and alert rules wait for their owner. |
| I13 | **Done in #431:** `report.go` (2,363 lines) is split by what a state report speaks of: `reportrrm.go`, `reportclients.go`, `reportwire.go`, `reportsteer.go`, `reportradio.go`, with the fleet's read handlers in `ap.go`. `report.go` keeps the report itself, its check and its ingest, at 789 lines. | 0 | low | Readability only: every declaration moved whole, checked line for line by a script. |

| I14 | **Done in #432.** **One shape for the manager's background loops.** `nowAndEvery` (`internal/api/loops.go`, added in #430) is "now, then every interval, until the context ends"; `Forget`, `Assure`, `Notify`, `EndChanges`, `WatchSwitches`, `Suggest`, `Updates` and `Advise` each wrote it out. | ~55 | low | `Suggest`, `Updates` and `Advise` started their ticker before the first look; their second look now comes an interval after the first ends. |
| I15 | **Done in #433, #436, #437, #439.** **The other long Go files split as `report.go` was:** `rendercheck.go` (3,231 lines, into eight files), `assurance.go` (into three), `compose.go` (into five), `alerts.go` (into five). | 0 | low | Pure moves: a script cuts a file into its declarations, writes each to one file, and checks the lines before and after are the same lines. |
| I16 | **Done in #434, #435.** **Small repeats written once:** health's nullable columns scanned straight into the point; the store's two-column maps (`pairs`); a band's name in a sentence (`radio.BandSaid`); the AP token check (`apCalls`, for `apAuth` and `apKnown`); a node taken out of a tree (`Tree.take`); the client a path names (`clientMAC`). | ~120 | low | Each held by a test there already, or a new one; the token check by mutation. |
| I17 | **Done in #438, #440, #449, #467.** **Comments** on 201 Go functions, 77 UI functions and 149 of the agent's that had none, each written from the function's own code; #449 took the small Go helpers left, #467 the agent's. | 0 | low | Only `//` lines are added, checked by filtering the diff. |

Together I1 to I12 come to about 1,700 lines.

## Griff's call: a user would notice

Each item says what changes, what it saves, and the decisions involved. Nothing here is started without his yes.

| # | What | Why | Saves | Decisions |
|---|---|---|---|---|
| Y1 | **Done in #429, as 0360, for the seven that are plainly dead** (management and the rate limits): marked in the schema, not offered in the forms, shown with a note where already set; nothing removed, so no kept value breaks. The LACP mode and a port's `uplink` were not as this row said, and are left: LACP is already hidden and refused, and `uplink` is bound up with the kinds of AP. **Settings that do nothing.** `system.management.*` (VLAN, addressing, address, gateway, DNS), the network upload and download limits, port `bond`/`lacp` (its only effect is an error), and `ports.*.uplink` (the agent takes the uplink from UCI). Remove them, or hide them until they are built. | They can be set in the UI, and the management one warns that applying reloads each AP's network, but nothing on the manager or the APs reads them. | ~60 plus UI | 0013, 0039, 0053, 0092 |
| Y2 | **Done in part, as 0365** (Griff, 2026-11-14): `wire` and `window`, which `over` and `windows` took the place of, are marked so in the schema and not offered; both are still read. The rest stays, read closely: `every`, `paused` and `until` each do another job, and a change that ends itself is not simpler than `until` here; the two `alert_after`s are a default and its override; one form for the three `until`s would mean reading both for ever. **Client-test schedule: one way to say each thing.** There are three ways to stop tests (`every` 0, `paused`, `until`), `window` beside `windows`, `wire` beside `over`, two `alert_after`s, and three field-level "until"s in two formats, where 0345's change that ends itself now does the job. Keep `every`, `windows` and change-level until; old values are read as the new ones. | Settings that do the same job confuse, and each one is code on both ends. | ~250 plus 6 settings | 0123, 0128, 0131, 0287, 0344, 0345 |
| Y3 | **Done in #427, as 0359.** **One packet decoder.** A failed join's "Capture" fold decodes its frames in Go (`captureframes.go`) and shows them as a table. Its "Packets" link opens the JS packet viewer on the same frames. Drop the Go decoder; the fold opens the viewer. | Two decoders of the same frames, which can disagree. | ~600 | 0147, 0148, 0341 |
| Y4 | **Done, as 0362** (Griff, 2026-11-14: "do the rest of the Y's in order of benefit"): one rule, `alerts.Fleet.Kind`, for the two lists and the alerts; one list gathered for both routes; one table in the page. What Networks heard called a rogue is a suspect, as Problems and the alerts had it. The alerts' keys and words are as they were. **One meaning of "rogue".** Airspace calls a BSSID a rogue when it sends an SSID no AP names; Threats calls it a rogue when it is on our wire; the alerts use both. Airspace also leaves out BSSIDs only the scan radio hears. One classifier: Airspace becomes one list with a kind filter, and Threats its rogue and suspect view. | The same word means different things on two pages. | ~200 | 0105, 0106, 0160, 0184. The alerts part needs their owner. |
| Y5 | **Done in #426, as 0358.** **Remove `GET /v1/aps/{ap}/timeline`.** 0338 kept it "for the tools", but the MCP tool reads `/history`, and nothing else calls it. | An unused route. | ~85 | 0119, 0338 |
| Y6 | **Done, as 0364** (Griff, 2026-11-14), but for one alert a client: the signs a client struggles by move to `internal/journey` beside rejoins, drops and resends; a client's page says a verdict of now (ok, worth a look, in trouble) and gains the reasons its struggling alert gives, by the same function; the alerts `rejoins` and `struggling` keep their keys, bars and words, and stay two, since history, episodes and notify rules hang on the keys. Rejoins and drops were one definition each already. **One verdict on a client in trouble.** `rejoins`, `drops`, ping-pong, `struggling` and join failures each have their own window and threshold, and the journey has its own `retries` and `slow`. One verdict with its reasons listed, and one alert per client. | The same client can be "fine" on one page and "dropping" on another. | large; needs a design | 0185, 0233, 0242, 0250–0252, 0259, 0330. The alerts part needs their owner. |
| Y7 | **Left as it is** (Griff, 2026-11-14: "Yes, leave both"). An AP's config version is worked out as the change log replays, and what it is worked out from reads the library's concentrators (`changelog.fingerprints`). Taking the old changes out would mean rewriting every manager's change log once, takers' too, which cannot be undone, to save about 400 lines nobody runs. So they stay, and replay as they do. **Retire the old library concentrators** (0021/0023, about 350 lines) and the board-rename shim. They are kept only to replay old change-log entries. It needs a one-time compaction of the change log. | Code for a model replaced long ago. | ~400 | 0021, 0023, 0055, 0085, 0092 |
| Y8 | **Left as it is** (Griff, 2026-11-14: "Yes, leave both"). The minute line can lose over an hour of minutes in a gap; the reports' counters catch up. So either the report path stays to fill gaps, which saves nothing, or a gap over an hour loses that traffic from the totals, which reverses 0207's "nothing rests on it". So both series stay: usage from the reports, minutes from the line. **One traffic series.** Usage is recorded per state report, and minutes per minute; the Overview reads one, Load and the client page the other. Derive usage from minutes. | Two records of the same traffic. The numbers would shift a little. Reports are today's fallback when `aeolus-live` stops, so this waits until that is settled. | ~300 | 0108, 0110, 0140, 0166, 0207 |
| Y9 | **Done, as 0366** (Griff, 2026-11-14), in the page alone: at 80 and 160 MHz the 6 GHz card shows one tick box for the two, which reads as on where either is, and at 20 and 40 MHz both. A test holds that the lists are one at those widths. No AP's config and no agent file changes. **On 6 GHz, `psc` and `non_overlapping`** give the same channel list at 80 and 160 MHz, and the template sets both. Let one imply the other there. | Two settings for one list. | small | 0087, 0117 |
| Y10 | **Done, as 0363** (Griff, 2026-11-14): an AP's history is its Activity tab; its About and a client's Overview say each thing once; the usage chart is the traffic's; one name for the scan radio; one span picker and one way a span is remembered; one pair of functions for a link's speed. The rogues are 0362's. Left: the joins that failed (two spans, two questions) and "Moved the most" beside the traffic's list (a glance and its detail). **Things the UI says twice.** Rogues on two pages. Join failures up to three times on a folder Overview. Traffic twice on it ("Moved the most" and Top clients). The AP's history in three places. The agent version, MAC and board twice on the AP page. The scan radio described three ways. The client's "Now on" twice. Span pickers that keep one span per page or per node at random, and four hand-made pickers without the Hours pulldown. Formatters that word one thing three ways (link speed as "2.5G", "2.5 Gbit/s", "2500 Mbit/s"). | Griff found the UI redundant (0284); these are what is left. | UI | 0284, 0286, 0294 |
| Y11 | **Done in #425** (Griff, 2026-11-13: "go ahead with Y1, Y3, Y5 and Y11"): 103 marked Accepted as built, each cited by its number in the code or, for 0155 and 0295, found there; 0085, 0091, 0120 and 0135 Accepted with what came after; 0326 Accepted and published; 0078 Not built. **Decision statuses.** 109 records still say Proposed; about 100 of them are built. 0091, 0120 and 0135 were replaced by later records. 0078 was never built. Mark the built ones Accepted, and the others Superseded or Not built. | The records are the history of why things exist; stale statuses mislead. | docs | — |

## Owned elsewhere: notes only

The session building features is working in these now. They are passed on to it, not changed here.

- **Steering** (0289, 0299, 0300, 0319/0321, 0324, 0340, 0341). This is Griff's call, and it moves live household clients, including 2.4 GHz-only IoT devices that must never be stranded.
  - **Griff's word (2026-11-13): merge the two "heard better" moves.** Stage 1, one judgement function with nothing a client sees changed, is #414, merged. Stage 2, one judgement a client and one move, is decision 0356 (#415), Accepted by Griff the same day ("Yes, merge #415"): it is merged once stage 1 has been released and watched by itself.
  - Sticky "heard better" and Nearest are the same move: another AP hears the client 5 dB better at two looks, so it gets a BTM request and a hold-off. Sticky is per network, with a floor and a settable margin. Nearest is per client, with no floor and a fixed margin.
  - There are two hold-offs: `sticky_hold_down` (10 s) and `homes.hold` (30 s).
  - Defaults and ranges are kept in three places. The weak-signal range is −90 to −60 in the schema but −95 to −50 in `steer.uc:136` (0292).
  - The manager's Sticky list uses its own thresholds (−78 dBm, 10 dB, 15 dB late move), not the daemon's (−80, −65, 5 dB). This is on purpose: the list judges 30 minutes or more of history, the daemon a live look.
  - The 2.4 GHz guards any change must keep: homes and nearest never send a 2.4-only client up; hold-back acts only on clients known to use a higher band; the weak rule needs a sign of somewhere better, which is why the probe list survived 0348.
- **Two daemons send 802.11k beacon requests**: `aeolus-live` for power control and `aeolus-steer`. Each keeps its own "asked" record, so a client can be asked by both.
- **`trace.json` has two writers** (the agent and `aeolus-live`) with the same temp name, `path + '.new'`. That is a small race. The feature session is fixing it, along with the weak-signal range (#400).
- **`probed.uc` and `community.uc`** have the same shape, and `aeolus-rrm` has pairwise copies of their tell and write functions (about 60 lines).
- **Alerts, uplink and steering files** hold their share of the I2 and I12 patterns: `alertlog.go`, `alerts.go`, `steering.go`, `sticky.go` and `uplink.go`. They join those PRs when the owner says so.

## Checked and fine

- **Charts:** one Plotly wrapper (`chart.js`) and one loader. The SVG sparklines stay on purpose (0295).
- **Tables:** 88 of 91 are `table.list` and get `tables.js`. Only the Clients page sorts or filters, so there is nothing to merge.
- **Routes:** one table (`api.go`), with no aliases or redirects. `GET /v1/ssh` has no caller in the repository; it is for people (0197), so it stays.
- **Time-series and per-client handlers** share only their preamble (I2 covers it). Their bodies differ, so table-driven routes would save nothing.
- **`report.go`** is wire types with their checks plus a linear ingest; it is not a chain of special cases. Its per-element trims are already table-driven (0290).
- **Store:** `client_events` (0255) and `ap_events` (0338) are already general kind-plus-JSON records, the place for new event kinds. `BeaconsOver` is already the general series query. The migrations map stays, since outside takers' stores may be older than schema 42.
- **Agent:** `wifinames.uc` is already the one path to wireless status. Scanning is in one place (the prober does not scan; RRM scans only while no scan radio serves). The two capture sources (hostapd rings and tcpdump) are different by design. The opkg branches stay, since OpenWrt 24.10 is still supported.
- **Withdrawn and superseded records** 0236, 0334, 0347 and the partial supersedes of 0010, 0034, 0039 and 0081 have left no code behind. `api/heard.go` and `conditions/heard.go` are 0068's DHCP relay listener; only the name looks like 0347's.
- **`internal/rendercheck`** repeats the agent's renderer on purpose: it is the manager's half of the render contract (0040).

## Second pass, 2026-11-21: the features added since #449

Griff, 2026-11-21, of the two things the scorecard left: "do these". They are the agent's byte helpers, and the same kind of clean-up on the features added since #449: decisions 0361 and 0367 to 0399, through #504.

**What was looked at,** at main 0a62d227, with the first pass's tools: `deadcode`, `staticcheck` (in CI), the repeated-lines and uncommented-function scripts for Go, the UI and the agent, the unused-CSS and unused-export scripts, and the files that grew most.

**The short answer: the new code is in good shape, and this pass is small.** It was written to the standard the first pass set, and CI's lint has held the rest:
- **No dead code came in.** `deadcode` lists three more functions than before, each a small one that tests or a tool call: `journey.Resends` and `journey.Struggles` (the forms with a site's default lines) and `backup.Read`.
- **No CSS class and no UI module is unused.** No run of six lines or more is repeated in a UI file added since.
- **The new daemon, `aeolus-wired`, takes `aeolus.base`** as the seven before it do.
- **Comments are there:** Go 98%, agent 99%, UI 99% of functions have one above them.
- **What grew:** 34 features added about 9,000 lines of Go, 4,200 of agent and 1,400 of UI. Three Go files went over 800 lines, and the agent's two longest files grew by 1,700 between them.

**What the feature session asked be left alone for now,** as still settling: `aeolus-live`, `aeolus-shell`, `measure.uc` and the two newest functions of `base.uc` (0397, 0399); the spells in `internal/api/alerts.go` and `internal/conditions/spells.go`, and `Last` and `Takes` in `internal/alerts` (0398, 0400); and the firmware soak (`soak.go` in `internal/api` and `internal/conditions`) until 2026-11-30.

| # | What | Lines saved | Risk | Notes |
|---|---|---|---|---|
| S1 | **Done (#507):** `ensureCert` gathers the names and calls `managercert.Make`; a test holds the certificate to what the old template gave, field by field. **One maker of the manager's certificate.** `cmd/aeolus/cert.go` writes out the certificate that `managercert.Make` (0375) makes: the same key, serial, two years and uses. It calls `Make`. | ~35 | low | `Make` writes each file whole, where `cert.go` wrote it in place: a gain. |
| S2 | **Done (#511):** `wholefile.Write(path, data, mode)`, a package of its own (`internal/api` has a function named `whole`). Each of the five calls it with the mode it had, and none syncs, as none did. A write or a rename that fails now leaves no `.new` beside the file. The SSH key's writing had no test and has one. No fewer lines: the five lose 26 and the helper is 26. **One "write a file whole".** Written out five times as "write beside it, rename over it": `bundle.writeAtomic`, `managercert.writeWhole`, a firmware image's record, a capture's `meta.json`, the manager's SSH key. | ~20 | low | Four of the five leave the half-written file behind when the rename fails; the one kept takes it away. |
| S3 | **Done (#509):** `pageOf` in `request.go` and `pageQuery` in the adapter, each with a test of its own; 9 lines of code fewer. **One reader of a list's page.** `clientList` and `wiredList` (0378) each read `limit`, `offset` and `q` in the same 20 lines; the MCP's `list_clients` and `list_wired` each write them in the same 13. | ~30 | low | A helper in `request.go`, and one in the adapter. |
| S4 | **Done (#506),** with `internal/alerts/report.go`, which the feature session said yes to: `report.go` of the API is 736 lines (to `reportsystem.go` and `reportnet.go`), and of the alerts 687 (its `report` type and readers to `reportread.go`). **`internal/api/report.go` under 800 lines again.** It was 789 after I13 and is 880: what an AP says of its keys, its clock, its RADIUS servers and its mixed libraries, each with its check, go to the part files, as the rest did. | 0 | low | A pure move, checked by script. |
| S5 | **Done (#508):** 19 comments in 9 files. **Comments** on the Go functions added since that have none, about twenty: the backup's sealing, the middle of a list in client health, two checks of the IoT radio's report, and the like. | 0 | low | Only `//` lines. Not those in the files left alone. |
| S6 | **Done (#508).** **Two UI exports nothing imports** (`CAUSES` in `clienthealth.js`, `releaseSaid` in `firmware.js`): each is used in its own file alone. | 0 | low | The word `export` goes. |
| S7 | **Built (#512), and the feature session's to merge and release when it chooses:** `aeolus.frames` gained `get16le`, `get32le`, `u16le`, `u32le`, `hexstr` and `unhex`, and seven modules import what they had: 12 definitions go, 13 lines of code fewer. No program and no test that was there is edited: `rrm.uc` and `clienttest.uc` still give out `hexstr` and `unhex` under their own names. `unhex` now refuses a string with a newline or a zero byte in it, which the pattern it had let through. `agent/test/frames.uc` keeps each helper as its module had it and holds it against the one in its place; an AP's own ucode ran it, and each touched module's test, on a 32-bit ARM AP on 25.12 and on an aarch64 one on the main build, beside the installed agent: all print what they must. **Agent: the byte helpers once.** `hexstr` is written twice (`clienttest.uc`, `rrm.uc`), a hex string to its bytes twice (`rrm.uc`, `radius.uc`), a 32-bit number read high byte first four ways (`frames.uc`, `capture.uc`, `esphome.uc`, `journey.uc`), low byte first twice (`capture.uc`, `rrm.uc`), and 16 bits low byte first in `btad.uc`. `aeolus.frames` has them once. | ~35 | medium | An agent change, so a rollout: its own PR, held for the feature session's word. `btad` and `esphome` serve the Bluetooth proxies Home Assistant leans on, so each module's test must print the same on both ucodes the fleet runs, not only in CI. |

**What it came to,** measured as the scorecard above, at 0a62d227 and at main after #511. The feature session's #510 landed in the same hours and is in the figures.

| Measure | At its start | After #511 |
|---|---|---|
| Net lines of its merged PRs (6: #505 to #509, #511) | n/a | −49 of code, +50 of comments, +397 of tests. S7 (#512) adds −13, +13 and +173 when it is merged |
| Go functions with no comment above them | 44 | 25 |
| Repeated code: Go lines in a run of 6 or more that occurs twice | 1,415 | 1,345. Agent 274 and UI 190, as they were: the agent's byte helpers were shorter than six lines |
| Files over 800 lines | 21 | 19 |
| Go functions over 80 lines | 72 | 72, left as below |

**Looked at and left:**
- **`fromReport` in `internal/alerts/report.go` is 605 lines,** 480 at the first pass, and still one run of sections, a comment a section. The file was 999 lines; its `report` type and readers moved out with S4, and the function is left whole.
- **The agent's two longest files** (`aeolus-agent`, 4,556 lines; `render.uc`, 3,166) grew with the firmware, the portal, the reach and the traffic limits. Each part is a run of its own functions with comments; cutting a daemon into modules is a design, not a clean-up, and a rollout.
- **`internal/mcpadapter/adapter.go` is 860 lines** (703 at the first pass): one registration a tool, each mostly its description. It is long as a list is long.
- **The hash of a file** is written in `backup` and `firmware`, each with what it needs beside it (a count of bytes; the file opened anew): two, and not alike enough for one.
- **The long functions** (72 over 80 lines, 62 after #449): the ten more are the new features' linear handlers, left as the first pass left their like.
