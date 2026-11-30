# 0364. One verdict on a client

- Status: Accepted (Griff, 2026-11-14: "do the rest of the Y's in order of benefit", of the consolidation inventory's list; this is Y6)
- Date: 2026-11-14
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md); the design agreed with the session that owns the alerts before it was built
- Refines: 0103 (a client's journey), 0190 and 0200 (rejoins), 0233, 0242, 0250 and 0306 (a named client that struggles), 0259 (drops), 0303 (resends over busy minutes)

## Context

- **Several detectors each decided on their own whether a client was having trouble.** The inventory counted five, with their own windows and bars.
- **Two of them were one definition already.** Coming online again and again (`rejoins`) is one function for the journey and the alert; dropping off again and again (`drops`) is one for the journey and the Leaving list.
- **What was double was how a client struggles** (0233): moves between one AP's bands, frames sent again, a rate slow for the signal. That lived with the alerts, in `internal/api`, apart from the journey's own signs, and two of its three were said another way in the journey:
  - **Resends.** The journey: over a fifth of the frames, over three busy minutes of one session. The alert: three in ten, over ten busy minutes in two hours.
  - **Slow.** The journey: under 30 Mbit/s on average on 5 or 6 GHz, a note. The alert: slow for how well the client heard the AP.
- **So a page and an alert could disagree.** A client's own page, "To look at", listed the journey's issues only. A named client with a struggling alert could read as nothing to look at on its page.
- **The page had no word for how the client is.** It listed what it found over the span asked for, a day or a week, with nothing to say whether any of it is still so.

## Decision

- **The signs a client struggles by are `internal/journey`'s,** beside rejoins, drops and resends: `Struggles`, with the bars it had. The alert of a named client and the client's page both ask it. The thresholds and the alert's words are unchanged.
- **Each sign has a bar worth a look and a bar that is trouble,** kept side by side:
  - resends: over a fifth, over three busy minutes of a session, is worth a look; three in ten, over ten busy minutes in two hours, is trouble;
  - rejoins, drops, and moves between one AP's bands are trouble;
  - a weak signal, moving back and forth between two APs, and no DHCP are worth a look;
  - a static address and a low rate over a session are notes.
- **A client's page says how it struggles,** over the last two hours whatever span is asked for, of any client, named or not. Each such reason says it is of the last two hours.
- **Slow for its signal is said only of a client a person named.** That bar was set by phones and laptops (0242): a client of one stream, or of 20 MHz alone, runs under it on any AP, and would read as worth a look for ever. A client no one named keeps the note of a low rate. Where slow for its signal is said, that note is taken back, so slow is said once.
- **The journey has a verdict, of now:** `ok`, `look` or `trouble`, the worst bar crossed by an issue that is of now. An issue is of now where it began in the last two hours, or is of the session the client is in or was last in. An older one stays listed, with how long ago, and is no part of the verdict.
- **The page shows the verdict beside "To look at",** and each issue with its bar, those of now first.
- **The alerts stay as they are, and stay two.** `rejoins:<mac>` and `struggling:<mac>` keep their keys, bars, words and rules: struggling only of a client a person named (0306), heard in the last ten minutes, on the AP it struggles on. Their history, episodes and notify rules hang on the keys.

## Not done

- **One alert a client.** The inventory asked for it. Merging the two keys would break what hangs on them, and widen or narrow what is sent, for no more than a tidier list. A client with both has two alerts, each on the AP it is of.
- **A bar for slow that fits the client.** Capping the bar by what the client can do, from its streams and width or from the best it ran at lately, would let slow for its signal be said of any client. It is the better rule, and is left for when it is wanted.
- **A verdict in the client list.** The list is to stay dense (0284); the verdict is on the client's own page.

## Consequences

- **A named client's page and its alert say the same,** by one function.
- **A client's page reads "fine", "worth a look" or "in trouble" for now,** where it listed a day's or a week's findings with nothing to weigh them.
- **No alert fires more or less often,** and no steering changes.
- **`GET /v1/clients/{mac}` gains `verdict`, and `bar` and `now` on each issue,** and three kinds of issue: `band-flips`, `resent`, `slow-for-signal`. Nothing is taken away.
