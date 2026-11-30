# 0415. 320 MHz blocks are the ones OpenWrt makes

- Status: Accepted (Claude, 2026-11-28, on Griff's standing word to develop on my own)
- Date: 2026-11-28
- Proposed by: Claude, from the 320 MHz test windows on the bench C-460 (11-27 and 11-28)
- Builds on: 0087 (6 GHz), 0243 (a block's primary), 0327 (a block's edges), 0075 (the channels an automatic channel may be)

## Context

- **Aeolus took 6 GHz's 320 MHz blocks to come in two families,** 1–61, 33–93, 65–125, 97–157, 129–189 and 161–221, each overlapping the next by 160 MHz. That is what the standard allows.
- **OpenWrt makes four of them.** Its hostapd.uc sets a 320 MHz radio's centre from the primary alone:
  - centre 31 for a primary up to 61;
  - 95 up to 125;
  - 159 up to 189;
  - 191 up to 221.
  
  So a radio is on 1–61, 65–125, 129–189 or 161–221. Centres 63 and 127 cannot be made, and a primary of 161–189 lands in 129–189, not 161–221.
- **Where the two disagreed, Aeolus said one thing and the radio did another:**
  - **Channel 193–221 set at 320 MHz** rendered as primary 165, the second channel of 161–221. OpenWrt centres 165 on 159, so the radio went on the air in 129–189 (6585–6905 MHz), not 6745–7065.
  - **Usable's list for an automatic 320 MHz channel** held 37, 101 and 165, the primaries of 33–93, 97–157 and 161–221. hostapd starting on one of them is centred in another block, one that need not be wholly in the set.
- **On the bench C-460's 320 MHz windows,** a pin for the block 97–157 had to be given as 165 instead: its centre, 127, was not reachable. The porting session's runs then showed it matters where a 320 MHz radio sits. A busy stretch of 6 GHz at a client cut its downlink in any block that covered it.

## Decision

- **The 320 MHz blocks are OpenWrt's four:** 1–61, 65–125, 129–189 and 161–221, in that order. The manager's `internal/radio` and the agent's renderer agree on them.
  - A channel in both 129–189 and 161–221, 161–189, is the first one's, as OpenWrt has it.
- **A block's primary stays its second channel, but where a table says otherwise.** The one exception is 161–221, whose primary is 197. That is the first preferred scanning channel OpenWrt centres there, on 191.
  - The table (`primaries6g`, the agent's `PRIMARIES6`) lets another such block be added without new code.
- **So, at 320 MHz:**
  - a channel set in 193–221 renders as 197;
  - one in 161–189 renders as 133;
  - 37 renders as 5;
  - 101 renders as 69.
- **An automatic 320 MHz channel may be** 5, 69, 133 and 197. With non-overlapping on, it may be 5, 69 and 133, the three blocks that do not overlap.
- **A block's edges (0327) follow the same blocks.** The 6 GHz–5 GHz apart check then measures where the radio really is.

## Consequences

- **A 320 MHz pin now means the block OpenWrt puts the radio in.** A pin that was given as 165 to reach 129–189 still renders as 133 and lands in 129–189, as it did before.
- **Blocks 33–93 and 97–157 cannot be asked for.** They could not be made before either; now Aeolus no longer offers them.
- **No AP in the fleet runs 6 GHz at 320 MHz in normal service,** so nothing on the air changes until one is set to it.
- **Not yet seen on a unit:** an automatic 320 MHz radio is placed by hostapd's own channel pick, which may use the standard's two families. If it does, a radio started on an automatic channel can sit in a block the list did not mean. Aeolus's list now holds only OpenWrt's primaries.
- **Radio resource management takes no 320 MHz blocks** (its `blocks6` has none at 320) and is left as it is.
- **New agent test cases:**
  - `six-ghz-320` renders channel 197 at EHT320.
  - `six-ghz-320-auto` lists 5, 69, 133 and 197.
