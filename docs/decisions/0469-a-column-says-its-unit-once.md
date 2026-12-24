# 0469. A column says its unit once, in its heading, and a client's MAC is under its name

- Status: Accepted (Griff, 2026-12-23: "build it for all the client tables everywhere")
- Date: 2026-12-23
- Proposed by: Griff. Written up by Claude
- Builds on: 0143 (tables fitted by their viewer), 0284 (density)

## Context

An AP's radio page wrote a client's MAC beside its name, and under it where the column was narrow, so rows differed. Its signal and rate said dBm and Mb/s on every line, which broke each cell over two lines. The Clients tab and the other client tables repeated the units too, and the radio page alone wrote Mb/s for Mbit/s.

## Decision

- **A client's MAC is on a line of its own under its name,** always. A client with no name shows its MAC alone.
- **A column whose every cell has one unit says it once, in its heading:** Signal (dBm), Rate (Mbit/s), Width (MHz). The unit is Mbit/s everywhere.
- **`heading()` in `dom.js` draws it,** from `[name, unit]`. The name without its unit stays the column's key, so the widths and hidden columns a viewer chose are kept.
- **A unit stays with its number** where the column mixes units (data moved), where the cell is words or an AP with a signal, and in single readings, titles and charts.
- On a phone the radio page's client table scrolls sideways, as the others do: its last columns were cut off.
- It is so in every table of clients, and of the Bluetooth and Thread devices beside them. The tables of APs are as they were.
