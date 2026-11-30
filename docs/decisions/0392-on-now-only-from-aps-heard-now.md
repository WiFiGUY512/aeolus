# 0392. On now, only from APs heard from now

- Status: Accepted (Griff, 2026-11-16: "can you make this client list more real time, and if needed put an all time client period in there somewhere to list clients (though grey them if they are no longer online)")
- Date: 2026-11-16
- Proposed by: Griff. Written up by Claude
- Refines: 0185 (a client on one AP at a time), 0251 and 0252 (where a client is, by the minute and the moment), 0118 (everyone seen)

## Context

- **Clients, On now, listed a client of an AP that had been offline for five hours,** with the signal and rate of that AP's last report. Griff saw it: the client was not on, and neither was its AP.
- **The list is made of each AP's last report,** less whoever was active on another AP since (0185), with each AP's minutes and its word of a join or a leave (0251, 0252). Nothing in it asked how old a report was: an AP that stops calling says nothing more, and its last list stood.
- **The rest of the list is current already.** The page draws itself again every 30 seconds; a join or a leave reaches the manager the moment it happens.
- **The list of everyone ever seen is there** (0118), a step from On now, with when each was last seen. Nothing in it said who of them is on now.

## Decision

- **An AP's last report speaks for it only while the AP is heard from.** The manager says, in an AP's condition, where it does not (`stale`), why and since when:
  - **offline:** it has not called for as long as makes it offline to its alert, or its line to the manager went (0165) and it has not called since. The second is known within seconds.
  - **reports:** it calls, and its last state report is over a quarter of an hour old (0315).
- **Such an AP has no client on now.** On now leaves its clients out and says which AP it left out and since when; Overview's count of clients now, the AP's own page and its line among the APs follow.
- **Everyone seen marks who is on now, and the rest are in grey.**

## Consequences

- **A client of an AP that cannot reach the manager may still be on that AP:** an AP serves without its manager. The list says who the manager knows to be on, and names the AP it cannot speak for.
- **An AP whose line dropped and came back** lists its clients again at its next call.
- **On an AP's own page, Everyone seen marks who is on that AP now:** a client seen there and now on another is in grey.

## Not done

- **Other lists made of an AP's last report** (the Bluetooth devices it heard, a Thread network's devices) still show what a stale report had, with its age where the page says one.
- **`GET /v1/clients` does not say who is on now:** the page works it out from the APs' conditions, as it does for On now.

## Checked

- **When a report is stale:** an AP that calls and reports, one never heard from, quiet for four minutes, for seven, for hours, with a slow poll, with its line gone and nothing since, with its line gone and a call since, with its reports stopped, and with a report twelve minutes old.
- **Through the API:** an AP that has just reported is not said to be stale.
- **In the UI, against seeded reports:** On now without an offline AP's client, saying which AP it left out; Everyone seen with that client in grey and one on now marked.
