# 0485. A package a setting asks for: time to go in, and why it did not

- Status: Proposed
- Date: 2026-12-30
- Proposed by: a tester, whose RSTP was said not to apply as its package was "being installed", and stayed so. Written up by Claude
- Refines: 0095, 0318

## Context

- **RSTP needs ustp, which the agent installs when the setting asks for it.** The config was reported as failed at once, before the install could end.
- **Where the install failed, the report still said the agent was installing it.** The reason was in the AP's own log at most, and the package manager's own words nowhere.
- **An install asked for while another run of the packages tool was under way gave up,** and was next asked for an hour later.

## Decision

- **A config that waits for nothing but a package is not reported as failed for five minutes,** unless the install fails before that.
- **After that, or once the install fails, the report gives the reason** the packages tool left, and says it is tried again hourly.
- **An install waits for the run under way to end,** ten minutes at most. Runs still go one at a time: the package manager locks its database, and some runs restart the network or the agent.

## Consequences

- The guard of 0318 stands: a package that would bring a second build of one of the AP's libraries is still left out. It is now said on the manager.

## Checked

- The packages tool, in its tests: an install waits for another run; one the library guard refuses leaves its reason, which goes once the package is in.
- The agent compiles with OpenWrt 25.12's ucode, and its render cases pass. The hold and the report were not tried on an AP.
