# 0465. An AP removed with clients lately: the manager stays up

- Status: Accepted (Griff, 2026-12-21: "Merge and release"). Released in v0.430.0 the same morning
- Date: 2026-12-21
- Proposed by: Claude, from a manager that fell over on the Home Assistant test machine (0458) when its one AP was removed
- Fixes: 0368 (a site's own lines for its clients' health), where the fault came in; touches 0190 (clients that come back again and again) and 0127 (networks clients cannot get on)

## What happened

On 2026-12-20 a bench AP was joined to a new manager, a client used it for a few minutes, and the AP's record was removed (`remove-ap`). Within the minute the manager ended with a nil pointer, was started again, and ended again as it started. Home Assistant left the app in `error`, and it stayed so for over ten hours, until it was looked at. Nobody was told: the pages were simply gone.

```
internal/hierarchy.(*Tree).chain      resolve.go:29
internal/hierarchy.(*Tree).Resolve    resolve.go:44
internal/api.barsAt                   clienthealth.go:41
internal/api.(*Server).rejoining      joins.go:279
internal/api.(*Server).fleetWide      alerts.go:104
internal/api.(*Server).Notify.func1   alerts.go:824
internal/api.nowAndEvery              loops.go:11
```

## Why

- The manager keeps each client's attempts to come online by the AP they were at (0118). **Removing the AP does not remove them**, which is right: they are the client's history.
- Every minute, and **once as it starts**, the manager looks for clients that come back again and again (0190). Since 0368 it asks, for every AP any client came online at in the last hour, how many times that AP's site calls too many: a setting read from the AP's place in the tree.
- An AP that has been removed has no place in the tree. `Tree.chain` took it to have one.
- That look is the manager's own work, not a request: nothing caught the failure, so it ended the whole manager.

So: **any AP removed within an hour of any client coming online at it ends the manager**, and keeps it from starting until that hour has passed. An installed manager is started again by systemd (`Restart=on-failure`) and fails again each time. It has been so since 0368, 2026-11-14, and is in every release since, the public v0.428.0 among them. Nobody had removed an AP that had clients in the hour.

## Decision

Three things, each enough to have kept the manager up, because each is wrong by itself:

- **A node the tree does not have inherits from nothing.** `Tree.chain` of an ID that is not there is empty, so `Resolve` there finds no value and `Chain` no nodes. Whatever is read at a stale ID gets "nothing set", which callers have always had to handle, where it got a nil pointer.
- **An alert is an AP's that is there to have one.** The joins the alerts are worked out from (`joined`, which 0127's and 0190's alerts both read) leave out an AP that is no longer in the tree, as they leave out the APs' own test clients. A client's history still shows what it did there.
- **A pass of the manager's own work that fails outright is logged, and the next is made in its turn.** `nowAndEvery`, the shape of every such pass (alerts, ending changes, assurance, backups, certificates, firmware rollout, forgetting, suggestions, switch ports, updates, the advisor), catches a failure, logs it at error with where it failed, and goes on. A request already had this from the HTTP server, each by itself. The first pass of each is made as the manager starts: without this, one record a pass cannot read is a manager that cannot start, which is the worst it can do to a person far from it.

## What it does not do

- It does not remove a removed AP's records. Its clients' history, its usage and its alert log stay as they are kept (0118, 0100).
- It does not hide the failure. A pass that fails says so in the log every time it fails, with the stack. Nothing on the pages says it yet: a line under Admin for "the manager's own work failed" would be its own decision.
- It is not a review of every read by AP ID. The tree's own reads are safe now, and the pages a person opens after an AP is removed were read in the test below. Other stores keyed by AP (usage, Bluetooth, rogues) are read by `Locations.APs()` or by `Node`, which say whether a node is there.

## Checked

- `internal/api` `TestAnAPRemovedWithClientsLately`: a client comes online at an AP 25 times in the hour (one alert, as 0190 has it), the AP is removed, and the manager's own look comes back with no alert for it; nine pages' reads answer. Without the fix it fails with the stack above.
- `internal/hierarchy` `TestResolveAtANodeThatIsGone`; `internal/api` `TestAPassThatFailsIsNotTheLast`.
- Each of the three taken out in turn: its own test fails.
- **Not run again on the manager it happened on.** By the time it was read the hour had passed, and that manager started when asked; its AP is back in use elsewhere. The test above fails with the same seven frames its log shows.
