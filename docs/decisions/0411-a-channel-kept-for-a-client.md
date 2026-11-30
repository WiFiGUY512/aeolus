# 0411. A channel kept for a client that keeps to one

- Status: Accepted (Griff chose it, 2026-11-25)
- Date: 2026-11-25
- Proposed by: Claude, after the garage door opener was stranded for two days; Griff picked "Alert + channel keep"
- Builds on: 0073 (radio resource management), 0319 (where a client belongs), 0353 (left alone), 0344 (a test window), 0410 (a client that asks and never joins)

## Context

- **Some devices keep to the channel they were set up on.** The garage door opener asks for its network on channel 1 alone, even after a power cycle, and never follows a channel switch (0410). It joins only an AP that serves its network on channel 1 and is near enough.
- **RRM moves 2.4 GHz radios as it likes.** It moved the Shed off channel 1, which stranded the opener. A flash restarts radios on whatever channel they pick, as the C260's did on 11-23.
- **A channel set for the radio holds it, but costs a restart.** Setting or lifting radio.2g.channel restarts that radio, even when it pins the channel the radio is on: on 11-25 the C260's 2.4 GHz went down for 3 seconds and dropped every client on it. The pin also says nothing of why it is there.

## Decision

- **A client's rule may keep a channel:** `homes.<mac>.keep`, with `2g`, the 2.4 GHz channel it keeps to, and `aps`, the APs that keep it there (those near it, most often one).
  - It is apart from steering. It holds with `alone` too, so a device left alone still has its channel kept.
  - 2.4 GHz alone for now. The band is named, so more can come.
- **The manager marks each AP a keep names (`here` in the keep).** The agent renders, into RRM's section:
  - `list keep '<band> <channel>'`, the channel this AP keeps. Where two rules keep different channels on one AP, the first by MAC wins.
  - `list keep_for '<mac> <band> <channel>'`, every client that keeps to a channel.
  - The manager's render check expects both.
- **RRM does the moving and holding** (`aeolus.rrm`: `keeps`, `keeps_for`, `kept`):
  - **A radio whose AP keeps a channel on its band moves there.** The move is claimed as any move is, one at a time among neighbours, and made by an announced switch, so the radio does not restart. A claim for another move gives way to it. It is made even where RRM's moves are set off.
  - **Once on the kept channel, the radio stays,** as a radio with a channel set does.
  - **On any AP, a radio with such a client on it does not move off that client's channel while the client is on it.** This is what would have saved the opener at the Shed.
  - A channel set for the radio comes first, and so does a test window. RRM logs each change of what a keep asks.
- **The client page's Steering… form gains "Keeps to":** a channel, and the AP that keeps it, its closest AP picked for it.
  - The page shows the keep beside the steering.
  - The preview says the AP's 2.4 GHz moves by an announced switch, which most clients follow and a device that keeps to its channel may not.
- **The stuck alert (0410) points to it.**

## Consequences

- **The opener's channel holds without a pin:** keep 2.4 GHz channel 1 on the C260. The pin set by hand on 11-25 (change 1077) can then be lifted. Lifting it restarts the C260's 2.4 GHz once more, which is Griff's call.
- **It needs RRM on at the AP that keeps it.** Where RRM is off, set the radio's channel instead.
- **A keep moves the AP's whole 2.4 GHz.** The AP's other clients follow the switch, as they do RRM's. A device that keeps to the channel it was on may not follow; the stuck alert finds it.
- **The channel is not checked against the AP's country or its neighbours:** a person picks it, as a channel set is picked.
- **Older agents do not render the lists.** A keep set before an AP's agent updates holds that AP's config until it does: agents update themselves from the manager on its release.

## Amended 2026-11-27: the manager takes a keep's move

- **The C260's first state report on candidate 239 was refused** (HTTP 400). Its 2.4 GHz came up as the flash restarted it, and RRM moved it to channel 1 for the opener. That move's `why` is `keep`, a word the manager's check of RRM's moves did not know. Every report was refused while the move was in RRM's list.
- **The manager now takes `keep`** among a move's whys. Radios and the activity log say it as "to the channel it keeps for a client". The API reference names `own` and `wide` too, which it had left out.
