# 0368. What is bad, a site says; and how many clients it touches

- Status: Accepted (Griff, 2026-11-14: "build 1, 2, 3, 6", of the gaps a comparison with Arista's CloudVision ranked; 2 is thresholds a site sets, and fleet-wide "clients affected" roll-ups)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0103 (a client's journey), 0127 (how clients' own joins go), 0190 (rejoins), 0233 (a client that struggles), 0293 (weak is -80), 0303 (retries over busy minutes), 0364 (one verdict on a client)

## Context

- **Aeolus judges each client, and holds what it needs to:** every attempt to come online, stage by stage (0118), and every client's minutes (0207). A client's page has one verdict (0364).
- **The lines it judges by were written into the code.** Weak is -80 dBm (0293), slow is 30 Mbit/s, sent again too much is 20% (0103), back again and again is 20 times an hour (0190). The records listed "a threshold a site can set" as not done (0127).
- **What is bad differs by site.** A warehouse of scanners wants -70; a house with one AP at the far end of it lives at -78 and is content.
- **Nothing adds the clients up by what is wrong with them.** Five rules each judge a client on their own. Ten clients heard weakly are ten pages to open.

## Decision

### Four lines a folder may set

- **`health.*`, Locations settings, inherited as any is:**

  | Setting | Unless set | What it is |
  |---|---|---|
  | `health.weak_signal` | -80 dBm | a client the AP hears at or under it is weak |
  | `health.slow_rate` | 30 Mbit/s | a client on 5 or 6 GHz under it is slow |
  | `health.resent` | 20% | more than this of what was sent to a client sent again, while it was busy, is worth a look; half as much again is trouble |
  | `health.rejoins` | 20 an hour | a client that comes online at one AP this often comes back again and again |

- **A client is judged by the lines of the AP it is on.** Its page, by those of the AP it was heard on last.
- **They are the manager's own:** no AP is sent them, and setting one gives no AP a new config.
- **They reach what already judged by those numbers:**
  - a client's page: its weak, slow and resent issues, and how often it came back (0103, 0190, 0303);
  - the `rejoins` alert, by the line of the AP the client comes back to;
  - a named client's `struggling` alert: its trouble line for what is sent again, half as much again as the site's.
- **The other lines stay as their decisions set them:** how many band flips, slow for its signal, how many clients failing to join make an alert, and the rest. A line more is a row in one table, a field and a schema property.
- **The lines no site set are today's,** so nothing changes for a site that sets none.

### The clients a fault touches, counted

- **`GET /v1/clients/health`,** for the APs under a folder, over the last two hours unless asked (at most a day).
- **Each client is counted under each fault it has:**
  - **Not getting on:** its latest attempt at a network failed. One that failed and then got on has got on (0127).
  - **Back again and again:** it came online at one AP `health.rejoins` times or more in the last hour.
  - **Weak signal:** where it was heard last, the middle of its signal is at or under `health.weak_signal`, over five minutes or more.
  - **Sent again too much:** there, over three busy minutes or more, the share is past `health.resent`.
  - **Slow:** there, on 5 or 6 GHz, its middle rate over three busy minutes or more is under `health.slow_rate`.
- **With them:** how many clients there were and how many a fault touches; the same by band, by network and by AP; and the clients themselves, those with the most faults first.
- **An AP's own scan radio, making client tests, is left out,** as everywhere.

### It is shown

- **A folder's Clients has a part, Health:** the five counts in a row, each a button that narrows the list under it to its clients; then each client with where it is, its band, signal, rate and share sent again, and what is wrong.
- **The Overview has a tile,** Clients with a fault: how many of how many, and the fault that touches the most.
- **Settings has Client health:** the four lines.
- **The Aeolus MCP has `get_client_health`.**

## Consequences

- **"How is the Wi-Fi?" has a number,** and each number leads to its clients.
- **A site can make Aeolus as strict as it is.** A line set stricter raises the counts at once, and from then on the alerts that go by it.
- **A client's page and the count do not weigh the same stretch.** The page weighs each session of the time asked for; the count, where the client was heard last over two hours. A client can have an issue on its page from this morning and no fault in the count.
- **The count reads every client's minutes of the time asked for:** some 120 rows a client for two hours. It is worked out at each asking and kept nowhere.
- **Not here:**
  - a line for every rule (band flips, slow for its signal, joins failing, and the tests' bars);
  - a count by kind of device or operating system;
  - a baseline that learns what is usual for a site;
  - an alert when the share of clients with a fault passes a line. Alert handling is 0369.

## Checked

- **Go tests:** the journey by a stricter and a laxer site's lines; the count end to end (six clients, each fault, the order they are listed in, by band and AP, the nearest folder's line winning, a line out of its range refused, and a line set giving no AP a new config).
- **The alerts' tests pass unchanged** by the lines no site set: the trouble line for what is sent again is still exactly 30%.
- **In the UI harness:** the Health part with its counts and its list, a count narrowing the list, the tile on the Overview, and a line set from Settings (weak at -60 dBm took the weak count from 3 to 5, with "No AP gets a new config").
