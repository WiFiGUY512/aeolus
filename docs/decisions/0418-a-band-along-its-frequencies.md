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
