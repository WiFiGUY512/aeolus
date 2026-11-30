# 0358. The AP timeline route goes

- Status: Accepted (Griff, 2026-11-13: "go ahead with Y1, Y3, Y5 and Y11", of the consolidation inventory's list; this is Y5)
- Date: 2026-11-13
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md)
- Refines: 0119 (an AP's health and what happened to it), 0338 (an AP's Activity)

## Context

- **`GET /v1/aps/{ap}/timeline` was what happened to an AP, in one list** (0119): what changed between its reports, each config applied, each alert, and each thing it was asked to do, over the hours asked for, 300 at the most.
- **An AP's Activity replaced it on the page** (0338): the same lines and more, a page at a time, by group. That record kept the route "for the tools that read it".
- **No tool reads it.** The MCP adapter's `get_ap_history` reads `/v1/aps/{ap}/history`. Nothing in the UI, the adapter, the agent or the commands asks for `/timeline`; only its own tests did.

## Decision

- **The route is removed,** with its handler and the store's reader that only it used.
- **A client that asked for it gets a 404,** as for any address the manager does not have.
- **What it gave is in the Activity:** `GET /v1/aps/{ap}/activity` has each of its lines, with the same kind and words, and more of each: an ID, a group, and the detail behind the line.

## Consequences

- **One list of what happened to an AP, not two** that could come to differ in what they hold or how they word it.
- **The tests that read the timeline read the Activity:** what changed between two reports, and what happened to a scan radio, are found there by the same kinds and words.
- **`docs/api.md` no longer lists it.**
