# 0402. Minutes the manager could not keep are not taken

- Status: Accepted (Griff, 2026-11-21: "fix the small things found today")
- Date: 2026-11-21
- Proposed by: Claude, from reading the way up for 0397
- Refines: 0207 (what each minute came to), 0397 (what the manager never answered is not what it took)

## Context

- **An AP lets go of a minute once the manager has answered 200 for it** (0397), and keeps for an hour what was not taken, to send again.
- **The manager answered 200 whether or not its store took the minutes:** where the store failed it wrote a line in its log, and the AP let the minutes go. None was lost so in the two weeks looked at; a full disk or a store held by something else would lose every AP's minutes for as long as it lasted, with every AP told all was well.

## Decision

- **Where the manager's store does not take an AP's minutes, it answers 503,** and takes nothing else that was sent with them: not its traced events, its news or its points.
- **The AP then does what it does with any answer that is no 200:** it keeps what it sent, the last hour of its minutes, and sends it again.
- **The minutes are kept first,** before anything else in what was sent, so nothing is taken twice when it comes again. A minute is kept once however often it is sent.

## Consequences

- **A store that stays down** has every AP sending again, a little later each time, for as long as it is down: their minutes of the last hour are kept once it is back, and older ones are gone, as before.
- **What was sent with minutes that could not be kept waits with them:** a traced client's events come late then, in the order they happened.

## Checked

- **Over the API:** minutes sent are kept and answered 200; with the store gone from under the manager the same request is answered 503.
- **The agent** needed no change: any answer but 200, or one it knows as a refusal, has it keep what it sent (0397's test of the way up).
