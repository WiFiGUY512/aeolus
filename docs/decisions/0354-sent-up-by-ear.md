# 0354. Sent up by ear

- Status: Accepted (Griff, 2026-11-13: "do all of these", of 6 GHz handoff for clients that won't say what they hear)
- Date: 2026-11-13
- Proposed by: Griff. Written up by Claude
- Refines: 0299 (community sharing), 0321 and 0324 (what the scan radios hear)

## Context

- **Community sharing reaches another AP's higher band (0299)** for a client on a band below one it can use, where this AP has no place for it there. An example is a client on the C260's 5 GHz, which has no 6 GHz, under a C-360 that has. Band steering sends such a client up only where the client says, by an 802.11k beacon report, that it hears that place at -60 dBm or better.
- **a phone answers no 6 GHz beacon request with anything** (2026-11-10). So the cross-AP move never fired for it. It took 6 GHz only when steered by hand.
- **The other APs already hear the client on its own band.** They hear its probes (0289), and the C-360s' scan radios hear its frames (0321, 0324). On 2026-11-13, the Garage and Living Room scan radios each heard it at -75 on the C260's 5 GHz channel, where the C260 heard it at -43.
  - Those readings were taken only for a client with a rule of the nearest, or where a network weighs the scan radios for sticky.
  - **An AP's 6 GHz sends at least as loudly as the client's 5 GHz.** The C-360s' 6 GHz is at 18 to 20 dBm, against 17 dBm on their 5 GHz. So a client hears the AP's 6 GHz about as strongly as the AP hears the client.

## Decision

- **Where community sharing is on, band steering's reach to another AP's higher band goes by ear** when the client will not say:
  - after it was asked what it hears and said nothing of those places within ten seconds (REPORT_WAIT);
  - or at once, once settled, for a client that gives no beacon reports.

  The client is sent to the network's place on the higher band at an AP whose probes or scan radio heard it on its own band at **-58 dBm or better** (UP_BY_EAR), by a reading under 30 seconds old. That is two dB inside UP_HEARD's -60, for the scan radio's own error. The best heard goes first, and only to an AP its rule (0319) allows.
- **A client that said what it hears of those places is taken at its word,** however weakly it heard them. By ear is for the client that is silent.
- **It is band steering's suggest,** as the move by beacon report is: an 802.11v transition request naming those places alone, with no disassociation imminent and no kick. A client may say no. It is asked three times at most while it stays joined, further apart each time, sharing its count with the other askings.
- **Where community sharing is on, an AP's scan radio takes readings of every client it hears,** and tells its neighbours, marked as scan readings. That was so before only where a network weighs them for sticky (0324).
  - Sticky still weighs them only where its network does.
  - Sticky's own 802.11k asking of a weak client counts a scan reading as "heard elsewhere" only there too, so it is not put off by readings told for this.

## Consequences

- **A client that will not say what it hears is offered 6 GHz** where another AP plainly hears it well. Where it is far from every 6 GHz radio, as the Phone-B was by the C260 on 2026-11-13, nothing is asked.
- **A client may be offered a 6 GHz heard at -58 while its 5 GHz here is at -43.** The rule by beacon report did the same at -60. 6 GHz at 160 MHz carries as much at -58 as 5 GHz at 80 MHz near the AP, in cleaner air.
- **The other APs' hello messages carry more scan readings.** Probes go first, then a rule's clients, then the most strongly heard, to 64 at most, as before.
- **Checked by agent/test/steer.uc:**
  - A client that says nothing is sent ten seconds after it was asked, heard at -55.
  - At -62 it is not, and is asked again two minutes on.
  - One that gives no reports is sent at once.
  - Not one heard only on another band, nor one never seen to use 6 GHz.
  - One that said -70 is taken at its word, though heard at -50.
  - A scan reading does not stop sticky's weak asking on a network that does not weigh them.
  - Every earlier case prints as before.
