# 0397. What the manager never answered is not what it took

- Status: Accepted (Griff's standing word on Aeolus's own development; the question 0395 left open)
- Date: 2026-11-21
- Proposed by: Claude, from the Office AP's minutes lost at the manager's restarts
- Refines: 0145 (the line, and the way up), 0198 (a terminal), 0207 (what each minute came to), 0395 (a minute kept from one run of the daemon to the next)

## Context

- **Every minute the Office AP's record lacks since 2026-11-08 is at a restart of the manager:** seven. Four were the agent's own update a minute after (0395). Three had no update with them: 2026-11-08 20:17, 2026-11-15 02:54 and 2026-11-15 17:31 UTC. The manager restarted without updating the agents about 22 times in those two weeks, and no other AP lost a minute at one.
- **The AP was recording at those restarts** (0207 part 3: its clients' retries), so it sent every five seconds. `aeolus-live` closes its connection up after ten seconds with nothing to send: an AP that sends its minute once a minute makes a new one each time, and one that records, is watched or traces keeps one open.
- **The manager, stopping, closes the connections nothing is on,** with TLS's close_notify. libuclient hears it and says nothing: the request before was answered, and the connection is over for it already.
- **The next request goes out on that connection.** libuclient takes one whose last request is over to be good to use (`uclient_http_connect`). The request is over at once, and that is told as an answer that ended (`data_eof`), not as an error.
- **The status libuclient gives then is that of the answer before:** `status_code` is not cleared from one request to the next.
- **`aeolus-live` asked the status when a connection said it was over, and took 200 for the manager having taken what went up.** What that request carried was let go: what five seconds came to, and, where the stop came in the seconds before a minute's end, the minute.
- **The request after that fails as it should.** The AP's log has it at each of the three: "connection error 2", ten seconds after the stop, which is the second request's five seconds run out. By then what the first carried was gone.
- **`aeolus-shell` reads its POSTs' status the same way,** on a connection it keeps for a terminal's whole life.

## Decision

- **What goes up is taken where an answer's header came for it,** and by that answer's status. A connection that is over with no header since the request was sent has answered nothing: the request failed, what it carried waits, and the connection is closed and made anew, as after any failure.
- **Said once, `answered` in `aeolus.base`,** which `aeolus-live` goes by. `aeolus-shell` takes in none of the agent's files, a terminal being what is left when they are broken, and writes it out for its own POSTs.
- **The agent's own requests (`aeolus-agent`) are as they were:** each makes its connection anew, and reads the status as the header comes.
- **libuclient's part is told to those who keep the port,** to be mended there and upstream: it uses a connection the server has closed, says its end as an answer's, and keeps the status. This is no way round that. A status is an answer's, and before its header there is none.

## Consequences

- **An AP that records or is watched when the manager restarts says so in its log,** "what was seen did not reach the manager (the connection ended with no answer); it waits", and sends it on a new connection when the manager is back.
- **The update that brings this is as any other.** The three minutes lost are not had back: the soak record (0396) counts them missed, and the four at updates apart.
- **A request the manager answered is taken though the answer's body never came whole:** the manager writes before it answers.
- **Where the manager cannot write a minute it answers 200 still,** and logs "minutes not kept". None is in its log for the two weeks looked at. Not changed here: the same request carries what must not be taken twice.
- **An AP on any OpenWrt gets this,** the port's fix or not: the agent runs on stock releases too.

## Checked

- **The record and the logs:** the Office AP's seven minutes against the manager's restarts and its own updates, from the manager's record and journal; and its log at the two restarts of 2026-11-14 and 15 it still holds, each with a recording going on and "connection error 2" ten seconds after the stop as the only word of it.
- **libuclient, read** (2026.06.07, the APs', and upstream's): the connection used again, the end told as an answer's, and the status kept.
- **libuclient, tried, on the W-318** (the port's main build) against a server that closes as the manager does: a request on a connection closed four seconds before is over in 1 to 2 ms, at 200 bytes and at 60,000, with `status()` reading `{ eof: true, data_eof: false, status: 200 }` and no header come. The same where the server reads a request and closes with no answer. The request after is over the same way, or runs its five seconds out.
- **The daemon as it was (v0.365.0), a copy beside the AP's own on the W-318,** watched live by a stand-in for the manager that stops two seconds into a minute and is back 14 s on: the minute before never came, and its log said only "connection error 2", 13 s after the stop. Stopped three seconds before a minute's end instead, it lost what five seconds came to and no minute: the minute goes up five seconds into the next, on the second request after the stop, which failed as it should.
- **The daemon with this, beside it against a second stand-in stopped at the same second:** "what was seen did not reach the manager (the connection ended with no answer); it waits", three seconds after the stop; the minute came 15 s after the stop, on a new connection, a second after the stand-in was back; no minute missing of five.
- **`answered`,** with the CI's ucode, on the Shed AP (OpenWrt 25.12.5) and on an Arista C-200 (the port's main build), to the same output: answered, refused, over with no answer whatever the status says, and no status. Both daemons compile on both.
- **Nothing left behind:** the copies, the stand-ins and their files are gone from the W-318 and the CI's runner.
