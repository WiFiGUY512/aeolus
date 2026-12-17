# 0436. A map of clients and the radios that hear them

- Status: Accepted (Griff, 2026-12-10: "I want to start working on a client to AP radio map too"; "one map of all clients, band picker at top"; "all clients should be a pick with some kind of notation for capability 2.4/5/6 and a beam for strength and connection type")
- Date: 2026-12-10
- Proposed by: Claude, from Griff's asks above
- Builds on: 0073 and 0346 (the neighbour map and where its APs are kept), 0136 (steering's view of each client), 0347 (what an AP hears of clients), 0413 (Heard), 0284 (a folder's tabs; the band picker)

## Context

- **Aeolus knew a lot about each client's radio and showed little of it in one place.**
  - An AP's steering reads, from each client's association, the bands it says it can use (Supported Operating Classes, element 59). It kept them for its own choices and never reported them.
  - The same agent hears clients on none of its radios ask for networks (probes), and its scan radio hears more. These were kept 30 seconds, for steering, and reported only for clients on none of our networks (0413).
  - A client that answers 802.11k beacon requests says how it hears its own AP and the others. Steering used these and dropped them after 30 seconds.
  - The manager kept which bands each client joined on (the connections table) but drew it nowhere as a picture.
- **Griff asked for one map of every client, a band at a time, each client drawn as what it is, marked with its bands, with a beam that says how strong and what kind its link is.**

## Decision

- **The agent reports, in its steering's part of the state report:**
  - `radios`: for each client on it, the bands it said it can use (2.4, 5 and 6 GHz only, in that order), and how it hears this AP and up to 8 other BSSIDs by 802.11k. Reports are kept 15 minutes, and dropped as the client leaves. 128 clients at most.
  - `heard`: clients on none of its radios that it heard asking, or that its scan radio heard, in the last 5 minutes (was 30 seconds), the strongest first. 128 at most.
  - Neighbours' hellos still carry only what is under 30 seconds old.
- **The manager serves `GET /v1/clientmap?under=&band=`.** It reads each AP's latest report, from APs that reported in the last 5 minutes, and returns:
  - the APs with a radio on the band;
  - each client on the band, with what it said it can use;
  - the bands it was seen on: this one, those it joined on in the last week, and those it was heard asking on;
  - how its AP hears it and it the AP;
  - which other APs heard it, by probe or scan radio, and which it said it hears (by BSSID).
- **Clients › Map draws it, under the band picker.**
  - The APs sit where the folder's neighbour map has them, as moved there in this browser. The two maps read alike, and arranging one arranges both.
  - Each client is an icon of its kind (phone, tablet, computer, TV, speaker, camera, console, printer, watch, IoT; a question mark where unknown). Its circle is coloured by how its AP hears it.
  - Under each client, **2 5 6** gives its bands: bold where it said it can use the band; plain where it was only seen there; struck where it said it can't; faint where nothing is known.
  - A solid beam joins each client to its AP, wider and greener the stronger the signal: −60 or better, to −72, to −79, −80 or weaker (Griff's scale).
  - The beams to other APs are dashed for heard asking, dotted for the scan radio, and dash-dot for "it says it hears that AP".
  - Each client is pulled to its AP to a distance that follows the signal, and leans a little toward the other AP that hears it best. Clients are kept off each other and off the APs' names.
  - Pointing at a client draws all its beams with their numbers, written as "AP hears it / it hears AP" with – where unknown, and dims the rest. Its tooltip says everything known. A click opens its page.
  - **Others** draws every client's other beams at once. **Names** shows names under the clients, and is on by default up to 40 clients.

## Consequences

- **A client that could use a better band, and doesn't, shows at a glance.**
  - Example: a phone that said 6 GHz, sitting on 2.4 GHz at −80 with another AP hearing it at −60.
  - A 2.4 GHz-only plug is marked as such, from what it said rather than guessed (Griff: be careful with 2.4-only clients).
- **The state report grows by up to 128 + 128 small entries an AP.** The manager caps both lists, and the agent holds them in memory it already had.
- **Older agents report neither list.** Their clients are drawn with their AP and the bands they joined on, without said or heard. Release the manager first, as always when the report gains fields.

## Status of this

- **Agent:** the steering test prints the map's lists at first, at a minute, past 5 minutes (heard gone), past 15 (11k gone) and after the client leaves. Run on the CI runner with CI's ucode.
- **Manager:** TestClientMap checks two APs' reports placed on the map: the phone's bands, its probe and scan hearings, its 11k hearing mapped by BSSID, the 2.4 GHz plug, and a band not known. TestBandsJoined checks the bands query and its index.
- **Seen in the UI harness** on a mesh of seven APs with 28 clients:
  - clients fan out round their APs with their bands marked;
  - pointing lights a client's beams with their numbers;
  - the drawing redraws as its panel changes width.
- **Not yet:**
  - an AP's own page has no Map;
  - the spectrum map Griff raised the same day waits on what he wants changed.

## Amended 2026-12-10: a picture of each thing, and only the bands known

Griff, the same day: "pick meant picture, though it would be nice if it represented more of the device type, like espressif looks like a chip, phone looks like a phone, TV looks like a TV, also only show the spectrum we know about, all espressifs are just going to 2.4 dont have 5 or 6 on them. but my phone can do all 3 and we know that, so put them there and light the one in use."

- **Each client is a picture of what it is, larger than the first icons.**
  - There are 22 pictures: phone, tablet, laptop, desktop, TV (with antennas), speaker, camera, console, printer, watch, chip, plug (an outlet), bulb, thermostat, fridge, washer, robot (a vacuum or litter box), car, board (a Raspberry Pi), router, and a laptop with a phone for a private MAC that says nothing more. A question mark is left for none.
  - The picture is chosen in the page, from three tables in `clientmap.js`, the first that fits winning:
    1. what the client is called: the name someone gave it, else its own host name;
    2. its maker, where a maker makes mostly one thing (Espressif, Tuya and Shelly are chips; Nest Labs and ecobee are thermostats);
    3. the kind and system the manager made of it (0067).
  - A line in a table draws more things as what they are. The manager's kinds stay as they were, since steering and the client lists read them.
- **Under each client are only the bands it is known to use, each a small pill, the one it is on filled.**
  - A band is known when the client said it can use it as it joined, when it was on it or heard asking on it lately, or when it is the map's band.
  - Nothing is guessed, and a band not known is not shown. An ESP chip shows 2.4 alone. A phone that said all three shows 2.4 5 6, with the band it is on lit.
  - The tooltip says where the bands came from: "It can use 2.4, 5 and 6 GHz, as it said joining", or "Seen on 2.4 GHz; it has not said what else it can use".
  - The struck and faint marks (said it can't, not known) are gone.
- **Seen in the UI harness** on the mesh of seven APs with 28 clients: every picture was drawn and checked at size. The ESP chips, plugs and cameras show 2.4 alone; the Galaxy Phone-B, Pixel and MacBook show 2.4 5 6 with 2.4 lit.

## Amended 2026-12-10: moved by hand

Griff, on a 2.4 GHz map where six APs and their names lay on one another: "we need to be able to move some of these around".

- **An AP can be dragged on the client map, or moved with the arrow keys.**
  - Its clients go with it.
  - It is kept where the neighbour map keeps a moved AP (0346), so it is there on that map too, and the two maps still read alike.
  - When it is let go, the map is drawn again around it, so nothing is left lying on its name.
  - An AP the neighbour map does not place is kept by the client map itself.
- **A client can be dragged, or moved with the arrow keys.**
  - It stays where it was put, as a place beside its AP.
  - It follows that AP when the AP is moved.
  - It goes back to the layout when it is on another AP.
  - The other clients keep off it.
- **A press that moves less than four pixels is still a click**, and opens the client's page.
- **"Lay out again"** forgets what was moved on that band, in that browser, the neighbour map's APs included. It shows only once something has been moved.
- All of this is kept in the browser (localStorage), as the neighbour map keeps it.
