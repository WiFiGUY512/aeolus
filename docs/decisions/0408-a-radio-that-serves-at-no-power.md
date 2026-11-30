# 0408. A radio that serves at no power

- Status: Accepted (Griff's standing word on Aeolus's own development; from a firmware fault found on a lab AP, 2026-11-22)
- Date: 2026-11-22
- Proposed by: Claude, from what the manager's own records showed of that fault
- Builds on: 0216 (a radio off the air), 0207 (a radio's minutes), 0349 (the power a radio runs at)

## Context

- **A radio can have its networks on the air and send at next to nothing.** On 2026-11-22 a lab AP's 6 GHz radio, on a radio firmware new to it, came up three times after a restart saying it sent at 0 dBm. Its network was there, about 10 dB weaker than it should be, until its driver was loaded again.
- **Nothing told anyone.** The radio was up, its network on the air, its beacons going out. A household would have had a 6 GHz network that reached one room and no word why.
- **The manager had it written down.** A radio's minutes (0207) carry the power it said it sent at. That radio's said 0 for six, two, one and eight minutes running; every other minute of the day said 18.
- **A radio that starts says 0 too, for a moment.** In four days of every lab radio's minutes, three radios that were well said 0 dBm for one minute each, as they started. None said it two minutes running.
- **No radio is set that low.** Power control goes no lower than 8 dBm (0077).

## Decision

- **A radio that said it sent at 0 dBm or less in each of its three newest minutes has an alert,** `radio-no-power`, a warning on its AP, keyed by the band. It says which radio, what it says it sends at, and that starting the AP again puts it right where its firmware came up so.
- **It stands from the first of those minutes,** and ends with the first minute that says a power again.
- **Minutes, not the state report.** A radio has minutes while it has networks on the air, one a minute, so three running are three minutes of serving so. A state report is one look, and may fall in the moment a radio starts.
- **Not where the report says none of its networks are on the air now:** that is `radio-down` (0216), once it has lasted.
- **Looked at over the last quarter hour.** The alerts read each AP's radio minutes of that time at each look; where its uplink ran full (0404) the same minutes say whose traffic that was.
- **The manager alone.** No agent change: the minutes have carried the power since 0207.

## Consequences

- **A radio a person set to 0 dBm has the alert too,** for as long as it is so. It is true of it.
- **A radio weak by less than that is not found:** one that says 5 dBm where it was set to 20 has no alert. What a radio should run at is known for one that is set or held (0349), and comparing the two is a later step; the thresholds are named in one place for it.
- **A radio whose driver says nothing of its power** has no power in its minutes, and no alert.
- **It does not mend anything.** Why a radio's firmware comes up so is its firmware's, or its driver's, to fix; this says that it did.
- **In a test window** (0344) it is marked as the window's and not sent, as every alert there is.

## Status of this

- **Seen in the lab's records, not yet live:** the rule, run over that day's minutes, would have spoken twice, at the third minute of the six and of the eight, and not for the runs of two and one.
- **Not seen yet:** the alert itself on a live AP.
