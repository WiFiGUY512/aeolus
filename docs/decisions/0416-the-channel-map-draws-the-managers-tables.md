# 0416. The channel map draws the manager's tables

- Status: Accepted (Griff, 2026-11-28: "Do all 5 of these in that order", the first of five)
- Date: 2026-11-28
- Proposed by: Claude, after 0415
- Builds on: 0047 (Radios › Settings), 0075 (an automatic channel's set), 0087 (6 GHz), 0232 (channel compatibility), 0243 (a block's primary), 0415 (320 MHz blocks)

## Context

- **The channel rules were kept in three places:**
  - the manager's `internal/radio`;
  - the agent's renderer;
  - the Radios page's channel map, in `bands.js`.
- **0415 changed the first two. The map's copy had already drifted:**
  - **At 320 MHz it had three blocks, not four.** It left out 161–221, so channels 193–221 at 320 MHz could not be picked, though the manager takes them.
  - **On 5 GHz it stopped at 165.** It never drew 169–177, so with channel compatibility off they could not be picked. With compatibility on, it let 165 be picked, though the manager refuses it.
  - **It counted channels, not places.** Its "Channels Available" counted every channel of a whole block, while the APs are given each block's primary (0243). At 80 MHz on 5 GHz it said 24 where the APs had 6 places to go.

## Decision

- **The manager hands the page its tables.** Each band of a page's `hardware` carries a `map` (`radio.MapOf`), made from the tables `Primary`, `Edges`, `Whole` and `Usable` use:
  - the band's channels in the rows the map draws them in;
  - its blocks at each width over 20 MHz, each with its lowest, highest and primary channel;
  - the channels it marks: 6 GHz's preferred scanning ones, 5 GHz's shared with radar and its upper ones.
- **The map keeps no channel rules of its own.** Its blocks, rows and marks are the page's. Its "Channels Available" is `Usable`, the primaries of the set's whole blocks, as the APs are given them.
- **Channel compatibility is drawn.** While it is on, the upper channels, 165–177, are greyed out with the reason, and a manual channel cannot be put there.
- A test checks each block's primary, set as the channel, is that block's primary, on that block's edges.

## Consequences

- **The map now shows what the APs run:**
  - 320 MHz has its fourth block;
  - 5 GHz shows 165–177;
  - "Channels Available" counts the places the APs can go: 6 at 80 MHz on all of 5 GHz, where it said 24.
- **Another band, a new width or a country's own channels is a change in `internal/radio` alone.** For the agent's copy too, the render contract test holds it to the manager's.
- **The Neighbours tab still marks DFS by its own 52–144.** It is left alone, as it is the same rule and draws no blocks.
