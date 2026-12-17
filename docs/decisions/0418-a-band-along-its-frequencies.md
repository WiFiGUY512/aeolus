# 0418. A band along its frequencies

- Status: Accepted (Griff, 2026-11-28: "Do all 5 of these in that order", the third of five)
- Date: 2026-11-28
- Proposed by: Claude
- Builds on: 0073 (RRM's ratings), 0106 and 0362 (networks heard), 0294 (charts in Plotly), 0327 (an AP's own 5 and 6 GHz apart), 0416 (the manager's channel tables), 0415 (320 MHz blocks)

## Context

- **Radios has a tab for each part of a band's numbers:** Neighbours, Ratings, Load and Networks heard. Each is a list or a table by channel.
- **None of them shows the band itself:** where each radio sits, what else is heard there, and where the air is busy, side by side.
- **The 11-28 B205 runs needed exactly that, and it took four test windows to find.** The C-460's 320 MHz downlink lost out to something busy in 6745–6905 MHz at the client. The Garage sat at 6905–7065, next to it.
- **The Living Room C-360's 6 GHz beside its own 5 GHz cut its 5 GHz to MCS 0 (0327).** The fix spaces them by MHz, which no page draws.

## Decision

- **Radios › Spectrum: one band at a time, the page's, in three charts.** All three share one frequency axis in MHz, over the band's stretch, with the same left margin, so their frequencies line up one over another.
  - **Where each radio is.** A bar per AP from its block's lowest MHz to its highest, at its width, as it last reported it. The block comes from the manager's tables (0416), so a 320 MHz radio is where OpenWrt puts it (0415). On 2.4 GHz at 40 MHz, the radio's channel and the one joined to it (0117).
  - **How busy each channel is.** For each 20 MHz channel any AP rated (0073): the busiest AP's reading and the middle AP's. Each is a mark with no line between, as the channels between went unrated. A rating only remembered (0332) is left out.
  - **Networks heard.** Each network the APs heard in the last day, at its channel, by the signal of the AP that hears it best, a series for each kind (0362). Its hover names its kind, BSSID, channel, signal and AP. As chart.js has it, a stranger's SSID is never put in a chart's words; Networks heard lists them.
- **Colours:** the radios' bars are the band's own colour. The other series take the categorical order from its fourth colour on, as the first three are the bands' (0166).
- **No data, no chart:** a chart with nothing to draw is left out. A band with no radio on the air says so.

## Consequences

- **A busy stretch, a neighbour and an AP's block can be read at a glance:** B205's kind of fault, or an AP set beside a busy one.
- **It draws only what the reports already carry:** each radio's channel and width, RRM's ratings and the networks heard. Nothing new is asked of an AP, and nothing is stored.
- **An AP with RRM off rates no channels,** and adds nothing to the busy chart.

## Amended 2026-12-10: the air in one picture

Griff found the dots of the busy chart and the networks heard gave little at a glance and had no weight. He chose one picture of the air from two sketches. It replaces those two charts; "Where each radio is" stays above it.

- **On the air:** one chart on the same MHz axis, its signal in dBm up the side.
  - **Our blocks are shaded,** in the band's colour, behind the rest. Each is named above it: by the AP where one AP holds it and the name fits, otherwise by how many APs share it. Pointing at it names them all.
  - **Each radio heard is a hump** as high as the AP that hears it best hears it, coloured by its kind: rogue as bad, suspect as a warning, known as fine, the rest grey.
    - One radio's several networks are one hump, labelled "Ruckus ×3 · −29". Our own APs' networks are grouped by the AP. Others' are grouped by their BSSIDs with the first byte left out (OpenWrt and others vary it by the locally administered bit) and the low four bits of the last byte left out (Ruckus, Cisco and others count networks by them). On 2.4 GHz, 14 BSSIDs were 7 radios.
    - A label is left off where it would land on another's.
    - A hump is 20 MHz at the network's channel: what the airspace carries has no width.
  - **One of our own APs heard is a dotted outline,** with no fill and no label, named on pointing at it. Its block is shaded already, and Neighbours shows how our APs hear each other.
  - **How busy each rated channel is:** a strip under it, shaded by the middle AP's reading. Its percentage is written where it fits. Pointing at it gives the busiest AP's reading too.
  - **The signal axis runs to the strongest heard:** a neighbour at −14 dBm is no longer cut off at −20.
- **Stranger SSIDs stay off the chart's words,** as before; a radio is named by its maker. A suspect that reads as one of our SSIDs says which.
