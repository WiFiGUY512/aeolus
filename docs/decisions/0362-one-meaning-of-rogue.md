# 0362. One meaning of "rogue"

- Status: Accepted (Griff, 2026-11-14: "do the rest of the Y's in order of benefit", of the consolidation inventory's list; this is Y4)
- Date: 2026-11-14
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md)
- Refines: 0105 (an SSID of ours from a BSSID not ours), 0106 (the networks heard, and `rogues.known`), 0160 (the scan radio's wire check, suspects, the clients heard on them)

## Context

- **Two pages listed the networks the APs hear, and each had its own rule for what one is.**
  - **Networks heard** (Radios, `GET /v1/airspace`, 0106) called a network a **rogue** when it sent one of Aeolus's SSIDs from a BSSID that is none of the APs'.
  - **Problems › Rogues** (`GET /v1/threats`, 0160) called that same network a **suspect**, and kept **rogue** for one a scan radio found on the wire.
  - So one network was a rogue on one page and a suspect on the other.
- **The alerts had a third copy of the rule,** written out in their own loop. It agreed with Problems.
- **The two lists were gathered apart, and differed in more than the word:**
  - Networks heard read only what RRM's scans heard. A network only a scan radio hears, a rogue on the wire among them, was not in it.
  - Networks heard kept what an AP last heard however long ago it stopped reporting. Problems drops it after three reports' time.
  - Only Problems said who made the AP, and what the wire check found.

## Decision

- **One rule says what a heard network is,** `alerts.Fleet.Kind`, and the two lists and the alerts all ask it. To the AP that hears it, a network is:
  - **aeolus:** one of the APs' own, by its BSSID or made from an AP's address;
  - **known:** not theirs, on our wire or sending one of Aeolus's SSIDs, and named by the AP's folders' `rogues.known`;
  - **rogue:** not theirs, and on our wire: in the network for certain;
  - **suspect:** one of Aeolus's SSIDs from a BSSID not theirs, not seen on our wire: an evil twin, a neighbour's AP of that name, or one of ours the scan radios cannot reach;
  - **other:** any other network.
- **One list is gathered, once, for both routes.** Each network is listed once by BSSID with every AP that hears it, by RRM's scans or a scan radio's. The most pressing word any AP has for it wins: one that is a rogue or a suspect to any AP is one, though another AP's folders know it (0106), and it is a rogue where any scan radio found it on the wire.
  - `GET /v1/airspace` gives all of it, with `counts` of the five kinds.
  - `GET /v1/threats` gives, as `rogues`, those that are a rogue, a suspect or known: the same objects, in the same order.
- **Networks heard gains what Problems had:** the maker, the wire check, the clients heard on it, the networks only a scan radio hears, and the rule that an AP silent for three reports' time hears nothing.
- **One of the APs' own that only a scan radio hears is left out of both.** A scan radio hears every radio neighbour, and those are the Neighbours view's.
- **The page draws one table for both.** Problems › Rogues is Networks heard's table of the three pressing kinds, with a link to the whole list. Networks heard can be narrowed to one kind.
- **The alerts are as they were:** `rogue-wired` for a rogue, `rogue` ("evil twin of …") for a suspect, `client-on-rogue` for a client heard on either. Their keys, words and severities do not change, so their history, episodes and notify rules stand. The key `rogue` is now the one place the word is used for a suspect; it is a key, and the alert's words say "evil twin".

## Consequences

- **A network that sends one of Aeolus's SSIDs and is not on the wire is a suspect everywhere.** Networks heard called it a rogue until now, so its count of rogues falls and a count of suspects appears. `list_airspace` and `GET /v1/airspace` say `suspect` where they said `rogue`: a tool that counted `rogue` there counts wired rogues only from here on.
- **Networks heard lists more:** what only a scan radio hears, hidden networks among them, with an empty SSID.
- **Networks heard lists less of a silent AP:** nothing, after three reports' time.
- **`rogues.known` works as it did,** and is honoured by both lists and the alerts through the one rule.
- **`client-on-rogue` fires for the same BSSIDs as before:** which clients are kept, and which raise it, did not change.
- **`rogues` in `GET /v1/threats` lists every AP that hears the network.** Before, an AP to which it was neither a rogue nor a suspect was left out of `heard_by`.
- **One gatherer, one table and one rule** where there were two, two and three. In lines it is about even, since the one list says more than either did.
