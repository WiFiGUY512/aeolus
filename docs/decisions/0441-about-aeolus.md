# 0441. About Aeolus, from the mark

- Status: Accepted
- Date: 2026-12-13
- Proposed by: Griff, on 2026-12-13: "when you click on the Aeolus symbol at the top it should respond with a pop up for information including version number and git location".
- Refines: 0437, 0439, 0183

## Context

The mark at the top of the rail (0437, 0439) was a link to Sites, which the Sites section beside it already is. The manager's release was only in the account menu, as a line of small text. Where the code is kept was nowhere in the UI.

## Decision

The mark opens **About Aeolus**, a small box over the page:

| Row | What it says |
|---|---|
| Release | the manager's own release and the commit it was built from, as `whoami` says it, with Copy, to name in a problem report |
| AP agent | the agent release the manager gives the APs (`GET /v1/agent/versions`, `current`) |
| Code | where the code is kept in git, a link |

- **Where the code is kept comes from the manager**: `whoami` says it as `source`. The public build says its own home, as the publish tool rewrites it (0326).
- **It shuts** by Close, Escape, or a click outside it.
- The account menu keeps its release line.

## Consequences

- One click from any page says which release is running and where to read its code.
- The mark no longer goes to Sites; the Sites section under it does.
