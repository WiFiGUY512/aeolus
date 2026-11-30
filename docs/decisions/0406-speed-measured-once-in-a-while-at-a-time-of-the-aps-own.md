# 0406. Speed measured once in a while, at a time of the AP's own

- Status: Accepted (Griff, 2026-11-21: "do every 4 hours for speed tests and have it on a randomized timer across all APs doing the speed tests so not all do it at the same time")
- Date: 2026-11-21
- Proposed by: Claude, from a day of speed tests the manager's own had to be kept out of
- Refines: 0123 (service assurance), 0134 (speed measured), 0242 and 0308 (a radio that runs slowly)
- Refined by: 0407 (a speed turn goes where a speed can be measured)

## Context

- **Where a folder says so, every client test on a schedule measured speed** (0134): a quarter of an hour apart for each AP with a scan radio, each measurement some twelve seconds of all a radio's air can carry, on a channel the household's clients are on.
- **On 2026-11-21 that stage was switched off four times by hand,** so that it would not meet a speed test being made on purpose against the same server.
- **Nothing kept two APs from measuring at once.** Their schedules start together when the manager does, and two against one server measure each other.

## Decision

- **Each AP's tests on a schedule measure speed once in a while,** not each time: `assurance.tests.speed_every`, in minutes, four hours unless a folder says. The tests between go without: they join, take an address, ask their gateway and a name, as before.
- **Each AP measures at a time of its own:** its next measurement is due three quarters to five quarters of that time after its last, a wait worked out from the AP and that measurement, so it is the same at every look and after a restart, and another for each AP and each time. The APs of a site drift apart.
- **Never two against one server at once:** for three minutes after a speed measurement was asked for, and while its test is open, no other is asked for against the same server, whoever asked for the first. One put off stays due, and is made at its AP's next turn.
- **Each time it measures the radio it measured longest ago,** an AP and a band of those it tests through the air, one never measured before any: that thing is tested then, out of its turn.
- **A thing that failed for the first time is tried again first** (0123); the speed waits a turn.
- **0 is with every test,** as it was. A test asked by hand, and a round asked by hand (0129), measure as before.

## Consequences

- **A radio that runs slowly (0242) is found in days, not hours:** it takes three slow measurements of it, and each of an AP's measurements now goes to another radio.
- **The speed a test page shows is of fewer tests.**
- **An AP that has not measured in the time the manager looks back over,** a day at the least, measures at its next turn: so does every AP after a setting of more than about a day, which is then about once a day.
- **After a manager's first start with this, each AP waits its own time from its last measurement,** which was within the quarter of an hour before.

## Checked

- **Two APs with scan radios, on a schedule with speed:** neither having measured, one alone measures at the first look and the other at its next turn; for under three quarters of four hours no test measures; past five quarters each has measured once more, not at one look, and each the radio it had not measured. With 0, both measure at every look. A number of minutes not offered is refused.
- **The wait:** three to five hours for four, another for each AP, and the same at each look.
- **A tester says how often** (`speed_every`), and the page says it in its sentence and offers the setting.
