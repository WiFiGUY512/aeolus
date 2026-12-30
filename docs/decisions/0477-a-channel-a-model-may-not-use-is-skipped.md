# 0477. A channel a model may not use is skipped, not refused

- Status: Accepted (from a tester's report, 2026-12-29)
- Date: 2026-12-30
- Proposed by: the first user, through Griff. Written up by Claude
- Refines: 0302 (a model held to its grant), 0075 (the channels an automatic channel may be)

## Context

- **A tester turned the 5 GHz radio on for a site of two APs, and Aeolus would have held one AP's config.** The message was "radio.5g.channels: this AP's model is not certified for channel 144: set the channels an automatic channel may be, without it". They found the way out by clicking around.
- **0302 asked a person to take the channel out of the set,** though no one had picked it: any channel is the default. The person had to know what the setting is called on the page, and that a channel map is where it is set.
- **The set belongs to the folder, so taking 144 out took it from the other AP too,** whose model is certified for it.

## Decision

- **An automatic channel leaves out what the AP's model is not certified for, on that AP alone.** The manager takes those channels out of the set as it composes the AP's config; where no set is given, it writes the band's channels without them. Nothing is refused.
- **With DFS avoided, a set isn't written** where every such channel is a DFS one: the radio is off them already, and the config stays as it was.
- **Two things are still refused,** as there's no safe reading of them, each with what to do about it:
  - a channel set by hand, or one whose block at the width takes in a channel left out;
  - a set with nothing usable left once those are out.
- **The page says it:** under the channel map, "Channel 144 is skipped on Arista2: not certified for it", or at 80 MHz, where its block goes with it, "Channels 132–144 are skipped on Arista2: not certified for 144", and on the channel's mouseover. The manager names the channels and APs in the page's hardware (`bands[].skipped`).
- **A rule a config breaks names a radio's setting as the page does:** "5 GHz, Width" for `radio.5g.width`. The API's text keeps the path.

## Consequences

- **Turning a band on never fails for a channel no one picked.**
- **A folder with a W-118 or C-250 beside other models keeps 144 for the others.**
- **Only APs of those models get another config,** and only where it was held before.
- **No agent change:** an AP is sent a shorter set, which every agent knows.
