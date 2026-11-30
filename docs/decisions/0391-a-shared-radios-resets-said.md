# 0391. A shared radio's resets, said

- Status: Accepted (Griff's standing word on Aeolus's own development; Claude asked the port's side for the count the same evening it was missed)
- Date: 2026-11-15
- Proposed by: Claude
- Refines: 0379 (an AP's Thread and Zigbee radio, shown), 0384 (its alert for a daemon down)

## Context

- **On 2026-11-15 an Arista C-460's Thread and Zigbee radio reset itself, and nothing Aeolus had showed it.** The daemon that speaks to the chip started again in place, under the same process: its state said up, since the same time as before. The border router recovered by itself. The Zigbee daemon stayed up and heard nothing for an hour, with the home hub still shown connected. Every report across that hour said all was well.
- **The radio's firmware now says the radio's own life** in its status, asked for that evening: since when it has run without a reset, how often it has reset since its service started, and when last.

## Decision

- **The agent reports it with the radio's state** (`iot_radio.radio`): `since`, `resets`, `last_reset`.
- **An alert, `iot-radio-reset`, a warning,** for six hours after the last reset, with how often it has reset: each is a moment in which Thread and Zigbee hear nothing, and a device may be let go.
- **The radio's line under Radios says it:** how often and when last, or since when it has run without one.

## Consequences

- **A reset is said once it has happened,** by the AP's next report: not what caused it.
- **The count starts again with the radio's service,** so an update of the firmware clears it, and the alert with it.
- **An AP whose firmware does not say it reports nothing of it,** and has no such alert.

## Checked

- **The agent's reading,** with the CI's ucode and on two APs (OpenWrt 25.12.5 and the port's main build) to the same output: none yet, two, and badly said.
- **The manager:** kept with the radio's state; a count below none refused. **The alert:** one an hour ago, three lately, one yesterday (none), one with no time (none), a time to come (none), not said (none).
