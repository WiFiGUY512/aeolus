# 0399. A client is asked what it hears from its table, and not in a test window

- Status: Accepted (Griff's standing word on Aeolus's own development)
- Date: 2026-11-21
- Proposed by: Claude, from a speed test on an Arista C-460 in which Aeolus's own askings were timed
- Refines: 0206 (power control listens to clients), 0207 (what each minute came to), 0344 (a test window)

## Context

- **Every client that takes 802.11k beacon requests is asked what it hears of the AP,** each every five minutes, at a minute's end (0206): power control goes by it, and the minutes say it beside what the AP hears of the client.
- **It was asked to measure:** to listen for the beacons of the BSS it is on, on its own channel, for 120 TU, passively where it can and with a probe where it cannot. From its table of what it heard last only where it could do neither.
- **On 2026-11-21 a laptop sent as fast as it could to a C-460 on 6 GHz, in a test window, for forty minutes** (an Intel BE200 on Windows, 320 MHz wide, two streams). It answered each of the nine askings in that time within the second, and each cost it one to two seconds in which it sent less: 3.9 down to 2.1 Gbit/s for a second at the worst, 10 to 15% for two seconds at most of the others. The AP's rate to it did not fall, as it did at the laptop's own scans. The cause it looked for was elsewhere (its own scans, and its card's airtime), and the askings were found beside it: on a network Aeolus did not manage, inside a window in which the AP was to hold still.
- **A client that is asked to measure stops what it is doing to listen,** however its driver goes about it: 120 TU at the least. One that is idle does not notice. One on a call, or sending, does, every five minutes.
- **The table has the same answer.** A client hears the beacons of the AP it is on all the time, and keeps what it heard. Nine clients on the household's APs took requests that day, and were asked by hand both ways, seconds apart. The four that answered both said the same from their table as measured, to 1 dB (-72 and -73, -58 and -58, -63 and -63, -54 and -54 dBm). A fifth answered from its table (-61 dBm, where the AP heard it at -63) and answered no measurement, then or in the quarter of an hour before. One kept no table and measured. One said it keeps a table and can do nothing else, and answered with an empty report. Two said nothing either way.
- **A test window (0344) stopped channel moves, power steps, steering, scheduled client tests and agent updates,** and not these askings.

## Decision

- **A client that keeps a table is asked from it** (beacon table mode, no time to listen): no measurement is asked of it. What it says is read and used as a measurement's was.
- **One that keeps none is asked to measure, as before:** passively where it can, with a probe where it cannot.
- **One whose table said nothing is asked to measure from then on,** where it can, for as long as it stays: asked from its table, it had said nothing of the BSS it is on by the time it was next due. A client that left for a quarter of an hour is asked from its table again. So no client says less than it did.
- **In a test window no client is asked.** What each said before goes by as it ages (a quarter of an hour), and the minutes say none after that; power control makes no step in a window anyway. The daemon says in the log when it begins to hold still and when it asks again.
- **Whether the AP is in a test window is written once,** in what every daemon takes (`aeolus.base`), read through the daemon's own cursor: `aeolus-live` and `aeolus-steer` ask it. `aeolus-rrm` reads it with the rest of its settings, and the agent takes none of that module, as before.
- **Steering's askings are as they were** (0289): they ask what a client hears on other channels, of other APs, which its table may not have or may have from long ago; and they are asked of a client about to be moved, not of every client every five minutes.

## Consequences

- **What an asking costs was timed on one client's card.** The change does not rest on that card: a table says the same and asks no measurement of any client, and a client that says nothing from its table measures as before.
- **A network of the AP's own that Aeolus does not manage is asked as the others are:** its clients are the radio's, and the radio's power is set for them too. A test on such a network is what a test window is for.
- **A client that can only measure and is busy is asked all the same,** every five minutes. Of the nine clients that took requests that day, one kept no table.
- **A client that says it keeps a table and nothing else** (one of the nine) answered with an empty report, and has no other way to be asked: as before, nothing is known of what it hears.
- **What a table says is as old as the last beacon the client put in it,** which for the BSS it is on should be the last one sent, a tenth of a second before. A client whose table were older would say what it heard then: none of the five was seen to, and what the AP hears of each client is said beside it in the minutes.

## Checked

- **The judgement,** with the real ucode: a client that keeps a table is asked from it with no time to listen; one that keeps none, to measure, passively or with a probe; one whose table said nothing, to measure where it can, and from its table again where it can do nothing else; one that takes no request, not at all. A report from a table, with no start and no time listened, is read as one measured.
- **The test window,** with the real ucode: on until its end by the AP's clock; not past it, with no end said, with one that is no time, or with no such section.
- **On the household's APs,** by hand, before the change: the answers above, from a table and measured, of the same clients seconds apart.
- **The new daemon, tried beside the installed one** on a household AP of the port's main build, for three minutes (`-m 3`): at the first minute's end it asked the two clients there that answer, from their tables, and hostapd said their reports with no start and no time listened. Its next minutes said what each hears, -58 and -73 dBm: the same RCPI the installed daemon's measurements of the same two clients came to in the same second. On an AP of OpenWrt 25.12, with no client that takes requests, it ran its three minutes. The modules' tests print the same on both, and `aeolus-steer` compiles on both.
- **Released (v0.369.0), on the household's APs:** at their next asking the clients answered from their tables with the figures they had measured before, one more client than had ever answered a measurement among them; the one client that keeps no table measured as before; no AP lost a minute over the update.
- **A test window on a bench AP with no clients,** six minutes: `aeolus-live` said at the first minute's end that it holds still and asks no client what it hears, and at the window's end that the clients are asked again; `aeolus-steer`, which now asks the same shared test, said the same as before. All three daemons went by the AP's own clock, before the manager's next config came.
- **A test window with the client it was timed on,** the same day: the laptop was on the C-460's test network for 17 minutes of a window, and the AP sent it no request. The window at midday, on the agent before, had 11 in 57 minutes.
