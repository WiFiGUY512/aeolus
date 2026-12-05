# 0431. A test window keeps dfs-look stopped

- Status: Accepted (Griff's standing word on Aeolus's own development; from the C-200 split test, 2026-12-02)
- Date: 2026-12-02
- Proposed by: Claude, from a bench test on the C-200
- Builds on: 0261 (one channel mover per radio), 0344 (a test window), 0430 (a test window keeps the radios from scanning)

## Context

- **A test window holds an AP's channels still (0344), and since 0430 its scans too.** That is RRM's part. The port's dfs-look is the other thing that can move a 5 GHz radio (0261). Aeolus stops it only where RRM moves channels, and starts it again where RRM no longer does.
- **So a window with RRM off let dfs-look back in.** On 2026-12-02 the split test on the bench C-200 asked for `rrm.enabled` false in its window, to be sure of no scans.
  - At the window's start the RRM daemon started dfs-look again.
  - dfs-look looked across every channel for 52 seconds, scanning from the serving radio, and could have moved it to a DFS block. It stayed on 149, and the look ended before the first run.
- **It looks again whenever the radio comes up outside DFS.** A radio restart in the window would have started another look in the middle of a run.

## Decision

- **In a test window the port's dfs-look is stopped, whether RRM is on or off.** RRM's daemon reads the window with RRM off too, and stops dfs-look as it does where RRM moves channels. It keeps the same marker, `/etc/aeolus/dfs-look-off`.
- **When the window is over, dfs-look runs again where RRM moves no channels.** Where RRM moves them, it stays stopped as before.
- One rule says when dfs-look is stopped: `rrm.dfs_look_off(on, moves, held)`.

## Consequences

- **Through a window nothing moves the AP's channels or scans from its serving radios**, with RRM on or off. A radio that starts in the window starts outside DFS, as the port starts an automatic 5 GHz radio. It is moved to DFS, if at all, after the window.
- **An AP with RRM always off now has dfs-look stopped through a window**, though Aeolus never stopped it before. It is started again at the window's end, by the marker.
- **Turning RRM off in a window is no longer needed to stop scans** (0430 does that). It is still honoured.

## Status of this

- **In the module's tests:** when dfs-look is kept stopped.
- **Not yet seen on an AP:** a window with RRM off keeping dfs-look stopped, and dfs-look starting again at its end.
