# 0420. How each build holds up

- Status: Accepted (Griff, 2026-11-28: "Do all 5 of these in that order", the fifth of five)
- Date: 2026-11-28
- Proposed by: Claude
- Builds on: 0290 (reports refused), 0310 (radio firmware crashes), 0396 (how an AP has held up on its firmware), 0414 (what was done on purpose, and idle)

## Context

- **The Org's Settings shows how each AP has held up on the build it runs (0396):**
  - its restarts;
  - its radios' firmware crashes;
  - the minutes its radios have no record of;
  - how long it has been steady.
  
  It shows this an AP at a time.
- **A release is decided a build at a time.** For the port's 11-30 launch kit, the porting session reads get_soak for six units and writes each build's line by hand. On 11-29 it will ask me for exactly those lines.
- **Reports the manager refused (0290) are not in the soak.** They were the one fault that a release check of versions and daemons missed (v0.232.0, 11-02).

## Decision

- **"How the APs hold up" leads with a table of builds.** Each build has one row with its APs summed:
  - how many APs, named in the row's title;
  - the shortest time any of them has been on it;
  - restarts outside maintenance, with those in it apart (0414);
  - radio firmware crashes;
  - minutes missing, with those at agent updates, in maintenance or idle left out, as the AP rows leave them out;
  - reports refused since each AP came up on the build: reports-refused alerts from the alerts' history (30 days kept);
  - the shortest time any of its APs has been steady.
- **Clean, said apart:** a build with no restart outside maintenance, no radio crash, no minute missing, no report refused, and every AP steady.
  - **Clean** once every AP has been steady for a day.
  - **Clean so far** before that.
- **Copy as text** gives each build's line and then each AP's, with the time it was read, in UTC. That is what a release's notes or the launch kit takes.
- **The AP table follows as it was.**

## Consequences

- **A build's readiness is one row,** and the launch kit's lines are one click.
- **A report refused counts against the build it happened on.** It may be the manager's fault, as in v0.232.0; the AP row's alerts history says which.
- **The soak is still read from what the manager keeps:** builds older than that read as far back as the record goes, as each AP row says.
