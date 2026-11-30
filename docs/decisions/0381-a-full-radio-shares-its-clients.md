# 0381. A full radio shares its clients

- Status: Accepted (Griff, 2026-11-14: "Both", of finishing the open proofs and then building the gaps left of the CloudVision comparison, 4, 5, 7, 8, 10 and 12, one decision and release each; and 2026-11-15: "2 go", of the steering question that gap 12 waited on)
- Date: 2026-11-15
- Proposed by: Griff, as gap 12 of the comparison. Written up by Claude
- Refines: 0138 (steering a network at a time, which lists "steering between APs for load" as not done), 0207 (each radio's load, told to the neighbours)

## Context

- **Aeolus steered a client for its own sake only:** up to a higher band, off a band it is weak on, to an AP that hears it better. Never because the AP it is on is full.
- **A client picks its AP by signal.** In a hall or a meeting room most pick the same one, and the AP beside it stands idle.
- **The APs already tell one another how many clients each radio has** (0207): in the hellos RRM sends, from the count of the radio's last minute. So far that count ordered nothing.
- **Arista's "Smart Client Load Balancing" has two settings:** the clients an AP must have before it balances, 30 unset, and how many more than a neighbour, 5 unset. Arista advises against it on networks of voice or video calls.

## Decision

### A way of steering of its own

- **`steering.balance`, a switch of a network,** as each way of steering is (0138). Off unless set.
- **`steering.balance_clients`:** how many clients a radio must have, on all its networks, before it asks any to go. 30 unset, 2 to 500.
- **`steering.balance_by`:** how many more than the other AP's radio. 5 unset, 2 to 100.
  - **Two at the least.** A client that goes takes one from here and adds one there, which closes the gap by two. At a margin of two no move can turn the two radios round and start the clients back.
- **It turns on 802.11k and 802.11v for the network,** as the other ways that ask a client do.

### What an AP does

- **A radio is full** where it has `balance_clients` clients or more, by its own last minute's count.
- **A place is less full** where it is the same network on another AP's radio of the same band, and that radio has fewer clients by `balance_by` or more, by what its hellos say.
- **A client of the network on the full radio is asked to go to that place** where all of this is so:
  - it takes 802.11v requests;
  - it has been on for half a minute;
  - the other AP heard it in the last half minute, by its probes or its scan radio, at -65 dBm or better, or no weaker than it is heard here;
  - it has no rule of its own (0319, 0321), is not left alone (0353), is not one of the APs' own tests, is not resting after it came back from another steering, and is asked nothing else at the time.
- **Asked, and never put off.** The request names the one place, and says the AP will not send the client away. One that says no, or stays, stays; it is not asked so again for half an hour.
- **It keeps its band.** A client is only asked to the same band on the other AP, so one that has 2.4 GHz alone is asked nowhere it cannot go.
- **Four clients a radio in three minutes, at the most,** and each one asked is counted as gone, here and there, until the three minutes are up. The counts an AP reads are of a minute ago: without that it would go on asking until they caught up, and send too many.

### What is kept and shown

- **Each asking is a steering record** like the others (0139), its way `balance`: the client, the band, how it was heard here, the AP it was asked to and how that AP heard it, what it answered, and what came of it: it left, it moved to another band here, it said no, or it stayed.
- **The network's Steering shows it** beside the other ways: how many were asked and how many went.
- **A client's Steering column says** it is being asked to a less full AP.
- **The AP says in its report** that the network has balance on, with its two settings.

## Consequences

- **Nothing changes on a network that does not turn it on.**
- **In a house it does nothing useful.** No radio there has 30 clients, and one set to act at a few would move clients for no gain. It is for a hall or a meeting room.
- **It moves only clients another AP has heard lately.** A client that sits still and sends no probes is heard by the other APs' scan radios, where they have one, and not at all where they have none. So on APs without scan radios it moves fewer clients, and slowly.
- **It is slow by design:** four clients a radio in three minutes. A room of sixty on one AP and twenty on the next is even in about a quarter of an hour, if the clients agree.
- **A client may say no,** and many do. Nothing is forced, so a full radio may stay full.
- **Not for voice or video calls.** A client that moves while it is in a call loses a moment of it, as with any roam.
- **Manager before agents,** as the report gains a way and the config a list an older agent does not render: the render check refuses an agent's config that leaves out a network's balance.
- **The steering daemon's settings are read by one reader** (`with_of`), for sticky's and balance's alike, and the render check lists the daemon's options in one place.

## Not done

- **Refusing a new client at a full radio.** Arista can also not answer a client that tries to join a full AP. A client that is not answered may not find another AP, and Aeolus puts no client off for load.
- **Load by airtime.** A radio with few clients that send a great deal is fuller than its count. The APs tell one another how busy each channel is as well (0207); balance goes by the count, as the vendor's does.
- **Between bands on one AP.** Band steering (0138) and keep on 6 GHz (0300) do that, by signal.
- **Counts in the record.** An asking says where the client was sent, not how many clients each radio had.

## Checked

- **`agent/test/steer.uc`, with the CI's ucode and on OpenWrt 25.12's (musl), to the same output.** Every case from before prints unchanged. New cases:
  - with 32 clients here and 20 there, a client the other AP hears at -60 is asked, and one it hears at -72 that is no stronger here; not one heard better here, one no AP has a reading of, one that takes no request, one with a rule, one left alone, or one on 2.4 GHz whose place is on 5 GHz; the one that goes is recorded as left, the one that says no as refused, and neither is asked again within half an hour;
  - with 36 and 30 and a margin of 5, one client is asked and no second, though six more could be; with the counts caught up at 35 and 31, none;
  - with 60 and 20, four are asked at once and the other three when three minutes are up;
  - nothing is asked under 30 clients, where the other radio has only 4 fewer, where it says no count, or of a network without balance.
- **The renderer and the render check:** a network with balance alone, and one with settings of its own beside sticky, each with 802.11k and 802.11v; a network without it; an agent that renders none where it is on is refused.
- **The manager:** a report with the way, its settings, its counts and an asking by it is taken; a margin under two is not.
- **The agent and the steering daemon compile on OpenWrt 25.12.5.**
- **On two bench APs with no clients, 2026-11-15, a network with balance on, 2 clients and 2 between them:**
  - each rendered the daemon's entry, passed the check and applied it; hostapd had 802.11k and 802.11v on for the network; the daemon steered it;
  - each listed the network on the other AP as a place, on a radio whose count of clients its hellos gave.
- **What the bench found, mended in v0.350.1:** a radio says its clients as its minute's average (0207), 5.1 or 14.0, and the first release took only whole numbers. No radio's count was read, and balance would have asked no one. The counts are now rounded to the nearest whole (`count_of`), and the test says them as the radios do.

## Not proven

- **A real client moved by it.** No radio in the lab has clients enough, and the bench APs have none. It needs two clients on one bench AP, one of them a phone that takes 802.11v requests, in earshot of the other.
