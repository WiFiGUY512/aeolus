# 0462. Who is home, only where it is turned on

- Status: Accepted (Griff, 2026-12-21: "Merge #590 and #591"). Released in v0.432.0, which was published on 2026-12-22. No real phone has been tracked: the clients in every test are made up
- Date: 2026-12-20
- Proposed by: Griff ("active client count"; "Make per-client tracking strictly opt-in"; "Use asynchronous shared polling with sensible timeouts and backoff"). Written up by Claude
- Builds on: 0460 (the read-only integration), 0445, 0450 and 0451 (the summaries: one bounded read for a whole Org)

## Context

0460 left clients out of the Home Assistant integration altogether, and said why: the manager's records of clients are who was home, and when. Two things were still owed.

- **How many clients are on** names nobody, and is the first thing a person wants on a Wi-Fi card. The brief asks for it by name.
- **Which clients are on** is what Home Assistant calls presence: a phone on the Wi-Fi is a person at home. It is the most wanted thing a router integration gives, and the most private. The brief's word for it is "strictly opt-in".

The manager already answers both in one read each. `GET /v1/summary?of=aps` gives the count of clients on now, by band and for each access point. `GET /v1/summary?of=clients` gives a row for each client on now. Neither is a history, and a viewer may read both.

## Decision

- **The count is always there.** One more read at each poll, `of=aps` for the Org, read in pages of 200 rows and no more than ten of them.
  - For the manager: **Wi-Fi clients**, with how many on each band and how many with a weak signal as attributes. For each access point: **Wi-Fi clients**.
  - The manager's own numbers. Where the manager cannot count (it says `clients: null`), the sensor is unknown, not 0.
  - A manager that has no summaries, or cannot give one this time, costs the count and nothing else: every other entity is as it was. A refused token or another certificate is never passed over this way.
- **Which clients is off, and stays off until a person turns it on,** in the integration's **Configure**: "Track Wi-Fi clients".
  - Off, the manager is never asked `of=clients`, and Home Assistant holds nothing about anyone's device. A test asserts both.
  - On, it is asked at each poll, and a tracker (`device_tracker`) is made for each client seen.
  - **A tracker starts disabled** unless Home Assistant already knows the device by its MAC address. That is Home Assistant's own rule for trackers of this kind, kept on purpose: turning the option on does not put every guest's phone on a dashboard. A person turns on the trackers they want.
  - A tracker says home or away, and of a client that is home: the access point's name, the network, the band and the signal. The address and name the client gave are its tracker's own. Nothing of what it sent, how much, what kind of device the manager takes it for, or where it was before.
  - **Away is after 180 seconds unseen** (60 to 900, the person's to set). A client between two access points is not gone.
  - **While the manager cannot say, nobody is away.** The time it could not say does not count against anyone, so a manager restart does not turn the house's lights off.
  - A client that is away when Home Assistant restarts keeps its tracker, and is away.
  - **Turned off, every tracker is removed** and the manager is no longer asked.
  - Diagnostics say how many, and whether tracking is on. Never who.
- **A private (randomized) address is a different client.** The manager knows a client by the address it uses on the network, and so does the tracker. A phone that keeps one private address for a network is one tracker. One set to change it daily is no use for presence, and the guide says so. Nothing is done to join them up: that would be working against what the phone's owner chose.
- **The manager away is asked less often.** After a poll that got no answer, the next is twice as far off, up to 5 minutes, and 30 seconds again at the first answer. A request still gives up at 15 seconds.
- **The alert event stays available while the manager is away.** It says what happened, not what is. So an automation is not set off by the manager going and coming back, and an alert raised meanwhile fires when it is back.
- **Two blueprints** take the place of copying YAML: "An access point is down" (with its wait, and "back" only where "down" was told) and "A new alert" (by severity). They are in `deploy/homeassistant/blueprints/`, and `make.sh` puts them in the published repository with each one's own address in it, so Home Assistant can import one from a button. The written-out examples stay, as something to read.
- **Signing in again takes only the certificate that was on the form.** Found while testing on a newer Home Assistant: the step fetched the certificate again when the form was sent, and pinned that. It now pins the one the person was shown; a manager showing yet another by then is refused, and the form shows it.

## Not done

- **Still read-only.** Nothing here changes the Wi-Fi. Guest Wi-Fi control is a separate design (0460).
- **No history, no usage, no per-client sensors** (signal as a sensor, bytes). A row in a table would add one; none is asked for, and each is more of a person in Home Assistant.
- **No join of a client's private addresses.**
- **Bluetooth and port or PoE figures per access point** are not in it. 0156's proxy is its own thing, and Home Assistant's ESPHome integration already shows it.

## What was run

On 2026-12-20, on Debian 13 under WSL 2:

- Home Assistant's test harness, twice: Home Assistant 2026.2.3 on Python 3.13 (pytest-homeassistant-custom-component 0.13.316), and Home Assistant 2026.10.4 on Python 3.14 (0.13.375). 36 passed on each. The manager is made up, and answers with the demo's recorded answers: 24 clients on 5 access points.
  - The count without presence, and that `of=clients` was not asked; a manager with no summaries; a manager that cannot count; the backoff (60, 120, 240, 300, 300 seconds, then 30); trackers made disabled but for a device already known; home, a moment unseen, the manager unable to say, away, home again; kept over a restart; removed when turned off; diagnostics naming nobody.
  - Each blueprint run as Home Assistant runs one: a restart says nothing; down for 5 minutes tells once; back tells where down was told; the manager away for 20 minutes tells nothing; a new alert of a chosen severity tells once, also when it was raised while the manager was away.
  - Two were broken on purpose and their tests failed: presence on by default, and the blueprint's wait taken out.
- The newer Home Assistant found three things, all fixed: a device-registry call it is retiring (`via_device`), two tests that leaned on a name lookup, and the certificate point above.
- Home Assistant's validator (hassfest, the official image): no invalid integration, with the new platform and its strings.
- Against a real manager, v0.429.0 in a container, with a viewer's token: both summaries read (11 checks), and Home Assistant's own core adding the integration, turning presence on and removing it (3 tests), on both versions. **That manager had no access points and no clients: this shows a viewer may read the summaries, and nothing about counting or tracking real clients.**

Not run: a real client tracked; the integration in a running Home Assistant's pages; a blueprint imported from its button (it needs the published repository); Home Assistant 2026.12 itself, which the test harness does not yet carry.
