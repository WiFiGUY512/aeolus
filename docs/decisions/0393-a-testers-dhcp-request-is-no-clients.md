# 0393. A tester's DHCP request is no client's

- Status: Accepted (Griff's standing word on Aeolus's own development; found in the alert history of three days no one watched, 2026-11-16 to 19)
- Date: 2026-11-19
- Proposed by: Claude
- Refines: 0065 (DHCP that does not answer), 0121 and 0123 (an AP's scan radio as a test client, on a schedule)

## Context

- **`dhcp-silent` says a network's clients ask for an address and no server answers:** two requests or more unanswered in ten minutes, and none answered.
- **An AP's scan radio joins networks as a client, to test them** (0121), every quarter of an hour on a schedule (0123). Where a network gives no address, its test fails at DHCP, and an alert of its own says so once its last two have: it lasts until a test passes.
- **The test's own requests were counted as a client's.** On a network no one else was on, each test's three requests raised `dhcp-silent`, which ended ten minutes later as they aged out, and began again with the next test. In three days: 155 times on one AP for one network, 104 on another. The alert history and the list of what needs attention were mostly that.

## Decision

- **Where every client whose request went unanswered is one of the APs' own test clients, there is no `dhcp-silent`.** The agent's report names them already (`unanswered_clients`); the manager knows the scan radios' MACs.
- **A client among them, or a report that names no one, is an alert as before.**
- **The failing test's alert is what says it,** with where it stopped and from which AP it was tried.

## Consequences

- **A network only a tester is on, with no DHCP, has one alert that lasts** and none that comes and goes.
- **Nothing changes on the APs:** the manager reads what their reports already say.
- **An AP's test over the wire** (0128) was not counted before either: the AP's own requests are not its clients'.

## Checked

- **The alert:** a tester alone (none), a tester in capitals (none), a tester and a client, a client alone, no one named, an empty list, and a tester where nothing says which MACs are testers (an alert each).
- **Against the lab's own reports:** on the AP with 155 entries, every report that named anyone named the neighbouring AP's scan radio alone.
