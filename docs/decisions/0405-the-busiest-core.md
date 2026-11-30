# 0405. The busiest core, beside the processor's figure

- Status: Accepted (Griff, 2026-11-21: "fix the average as well")
- Date: 2026-11-21
- Proposed by: Claude, from a C-460 whose one core was pinned while its health read a few percent
- Refines: 0119 (an AP's own health)

## Context

- **An AP says how busy its processor was since its last report, as one figure of all its cores** (0119), and is warned of at 90%.
- **On 2026-11-21 a four-core C-460 forwarded all it could, and one core ran at 94 to 100%** handling packets while the other three idled: every Ethernet interrupt landed on it (a fault of the port's, B203). The AP could do no more, and its figure could read 25% at the most. With that core's work spread, it moved twice as much over the wire.
- **A process that spins on one core reads the same:** a quarter, on four cores, for as long as it spins.

## Decision

- **An AP says its busiest core beside the figure of them all:** `core_max`, which core, how busy it was since the last report in percent of itself, and how much of itself went on softirqs, which is where packets are handled.
- **One core at 90% or more while the whole is under 90% is a warning,** `core-pinned`: it says the core, the whole's figure, and what the core was at: handling packets, where half of it or more went on softirqs, or else a process that spins, with where to look. Where the whole is busy too, `cpu-busy` says it, once.
- **The AP's page says the busiest core on its Processor tile,** and the tile and the AP's line are marked where one is pinned.

## Consequences

- **It is the busiest core over the whole time since the last report,** five minutes: one pinned for a minute of them reads a fifth more than its usual, and is not warned of. A shorter look is not kept yet.
- **Which core is busiest may change from one report to the next;** the alert is the AP's, not a core's.
- **An AP with one core** says the same of it as of the whole, and is warned of once, by `cpu-busy`.
- **An older agent says none,** and nothing is said of it.

## Checked

- **The agent's judgement,** with the real ucode: each core's counts as /proc/stat has them; the busiest between two readings, 97% busy and 96% of it softirqs; none at a first reading or with no time between; a core that came since passed over; of two as busy, the lower.
- **The alert:** a core at 98% with 94% of it handling packets, the whole at 26%, says so; one that spins says where to look; the whole busy too is said once, as before; a core under the bar, or none named, says nothing.
- **Over the API:** a report's busiest core is kept and given back; one not well said is refused.
- **Not seen yet:** on a live AP after the release.
