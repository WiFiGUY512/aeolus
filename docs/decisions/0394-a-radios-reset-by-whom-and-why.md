# 0394. A radio's reset: by whom, and why

- Status: Accepted (Griff's standing word on Aeolus's own development; the port's side added the reason to its firmware the day it was asked, 2026-11-19)
- Date: 2026-11-19
- Proposed by: Claude, with the port's session for the Arista C-460
- Refines: 0391 (a shared radio's resets, said)

## Context

- **0391 says that an AP's Thread and Zigbee radio reset, and how often.** Not why: the radio's daemon started again silently, and neither its log nor Aeolus had the reason the radio gives.
- **Over three days an Arista C-460's radio reset itself three times,** with nothing in its log before any of them. A fourth start was the port's own restart of the daemon, to install one that logs the reason: Aeolus raised the same alert for it as for the three.
- **The firmware now says who and why,** in the same status call: `last_reset_by`, the radio or its daemon, and for the radio `last_reset_reason` and `last_reset_reason_name`, the number and name the radio gave (power on, reset pin, software, fault, crash, assert, watchdog and so on).

## Decision

- **The agent passes the three on** with the radio's life: who, one of the two; the reason, a number of a byte; its name, a few plain words, each byte looked at. A reason is passed on only for a reset by the radio.
- **A daemon restarted is no alert.** An update of the radio's firmware, or a person, restarted it: the radio did not reset by itself.
- **A reset by the radio says its reason in the alert,** and that the count is of its starts, a daemon's restarts among them.
- **A reason the radio itself calls unknown is said as none given.** The first radio to report one says "unknown" (119) of every reset: its firmware empties the chip's reset-cause register before the part that reports it looks, so until that firmware changes the field says who, and not why.
- **Under Radios the line says the reason,** or that its daemon restarted, which is said plainly and not as a warning.
- **Where the firmware says neither,** the alert and the line are as 0391 made them.

## Consequences

- **A daemon that is restarted over and over raises nothing here.** One that does not run is `iot-radio-down` (0384).
- **The count is the firmware's:** it does not say how many of the starts were the radio's own, only who made the last.

## Checked

- **The agent's reading,** with the CI's ucode and on two APs (OpenWrt 25.12.5 and the port's main build) to the same output: the radio for its watchdog, its daemon with a reason left out, no such resetter, a reason that is no number, a name of two lines, one too long, a name of two words, and one with a byte that is no letter.
- **The manager:** kept with the radio's state; six ways it may be badly said, each refused.
- **The alert:** a daemon restarted (none); by itself for its watchdog, with a number alone, with a reason it calls unknown, and with no reason.
- **In the UI, against seeded reports:** a radio reset by itself for its watchdog, said with its reason under Radios and in its alert; and one whose daemon restarted, said plainly, with no alert.
