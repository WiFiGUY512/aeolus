# 0407. A speed turn goes where a speed can be measured

- Status: Accepted (Griff's standing word on Aeolus's own development; a flaw of 0406 seen at its first measurement, 2026-11-21)
- Date: 2026-11-21
- Proposed by: Claude, from the first measurement made under 0406
- Refines: 0406 (speed measured once in a while, at a time of the AP's own), 0244 (a speed server the network cannot find fails no test), 0403 (the speed server's name, from the AP's own DNS)

## Context

- **An AP's tests on a schedule measure speed once in about four hours** (0406), each time the radio it measured longest ago, through the first thing of that radio's it can test.
- **Not every network reaches the speed server.** A network tunnelled away from the site, or one kept from the site's servers on purpose, has its test say so and pass (0244, 0403). In the lab, of three days' tests asked with speed, the two tunnelled networks measured none of 326, and a third network 55 of 172.
- **The first measurement made under 0406 was of one of them:** at 22:20 the Living Room's turn went to a tunnelled network on the Office's 2.4 GHz radio, came back "it does not answer within 2 s", and counted as its measurement. Its next was three to five hours off, and could as well have gone the same way.
- **While every test measured, a test that could not cost nothing.** Once in four hours, it costs the measurement.

## Decision

- **A measurement is a test that came back with a speed,** down or up, against either server. One asked with speed that came back with none was none.
- **An AP whose test came back with none is due still,** and measures at its next turn, a quarter of an hour on.
- **The thing that had none is passed over,** for as long as that test is looked back on, a day at the least: the AP measures the radio it measured longest ago through a thing not known to have none. After that it is tried again, once, and passed over again if it still has none.
- **A radio counts as measured when a speed came back from it,** not when one was asked of it.
- **Where nothing an AP can test is known to measure,** it tries the thing tried longest ago again, once in its wait and not at every turn: a server that was down is found again, and a site with no way to its server costs two seconds each few hours.
- **A test that was never made,** its radio busy or its AP gone, says nothing of the thing.

## Consequences

- **A radio none of whose networks reach the server is not measured,** and a slow one there is not found by its speed (0242). Its tests say each time why.
- **A network that reaches the server from some APs and not others** is measured through where it can be.
- **After a server's outage,** each AP has every thing down as having none within a few turns, then tries one in each wait: the first that measures is its measurement, and the others come back as their old tests fall out of what is looked back on.
- **Never two against one server at once** (0406) counts what was asked, as before, whatever came back.

## Checked

- **Which thing a turn goes to, and when:** what had none is passed over and the AP due still; a radio never measured goes first, through what is not known to have none; a later test with none does not undo a radio's measurement; with nothing known to measure, not within the wait of the last try, and then the one tried longest ago; a test never made says nothing; one being made may measure yet; the latest test of a thing is what counts, either way.
- **Two APs over six hours,** one that measures nothing through the other's radio and one that measures nothing at all: the first measures within its first turns, not hours after a turn spent on what had none, and once more after its wait, asked through what had none once at the most; the second is asked for a speed three times, each of its two things once and one again in its wait.
- **0406's own test,** with each test asked with speed now coming back with one: as before.
