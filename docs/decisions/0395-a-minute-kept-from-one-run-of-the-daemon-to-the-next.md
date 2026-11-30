# 0395. A minute kept from one run of the daemon to the next

- Status: Accepted (Griff asked for the cause and its fix, 2026-11-20)
- Date: 2026-11-20
- Proposed by: Claude, from what Griff saw in the radios' minutes
- Refines: 0207 (what each minute came to), 0351 (the uplink's minutes)

## Context

- **At about one update of the agent in ten, an AP's record lacked a minute:** every radio of it at once, the minutes before and after there. From 2026-11-11 to 2026-11-20, 31 of 332 updates on nine APs, each followed by the AP's `agent updated` event 35 to 50 seconds into the minute after the missing one.
- **The daemon holds its minutes in memory alone.** `aeolus-live` samples every five seconds; a sample on the minute ends the minute, and the next, five seconds later, makes a minute of the samples and sends it. An update restarts the whole service, the daemon with it.
- **The minute lost was the one being sampled, not one waiting to be sent.** A daemon stopped before that sample five seconds after a minute's end never made the minute, and the one started after it took its own first sample at that mark or later, in the next minute. The Garage AP's log of 2026-11-19 has it to the second: the agent restarted the service at 16:52:04, a second before the sample at 16:52:05 that would have closed 16:51; the new daemon was up at 16:52:04.7 and began with 16:52.
- **The window is the five seconds after a minute's end and the two or three a restart takes before it:** six seconds in sixty. A minute already made and on its way at the stop would be lost too, in a window of well under a second; none of the 31 was that.
- **The same stop at any other second left its minute partial:** the new daemon began with no sample to reckon from, so the minute's counts were of the seconds after the restart alone (on the Garage AP that day, a client said there 35 s of the minute after, and the uplink 55 s).
- **procd starts each daemon of the service again as the old one ends,** so a file the old one writes as it stops is there for the new one.

## Decision

- **A daemon that is stopped keeps what would end with it,** in `/var/run/aeolus/live.minutes.json`, written whole: the minutes the manager has not taken, those on their way among them, and the minute being sampled, as its samples.
- **The daemon started after it takes that up at its first sample,** once, and removes the file whatever it holds.
- **The minute goes on where it is still the minute:** the new samples follow the kept ones, and it comes to what it would have.
- **A minute that ended while the daemon was stopped across its end is closed at that first sample,** from the kept samples, and the next minute is reckoned from the last of them: where that is no more than 15 s before the minute's end.
- **A minute that ended longer ago is said as far as it got,** with the minutes not sent, and the daemon begins afresh, as it does where nothing was kept.
- **Nothing is taken up that cannot be a minute of this AP's now:** the minute sampled must not be after the minute now nor more than an hour before it; a minute not sent must be said with its start, on a minute, before the minute sampled and no more than an hour back, and once; a sample must be said with its time, in its minute, after the one before it. What is not as it should be is passed over, not gone on from.
- **The manager is as it was:** it keeps each minute of a radio, a client and a port once however often one is sent, and where a client is moves only forward in time. A minute that was on its way at the stop, and is sent again, changes nothing.
- **What decides is in `aeolus.minutes`** (`kept`, `restore`), with no time or file of its own, and tested there.

## Consequences

- **The update that brings this keeps nothing:** the daemon it stops is the old one. Every restart of the service after it does.
- **Kept in memory, as all of `/var/run` is:** an AP that restarts, or a daemon that is killed or crashes, loses its minute as before.
- **A minute gone on after a stop may be a sample short:** its counts are whole, a client there all of it is said there 55 s, and what is averaged is averaged over one sample fewer.
- **A daemon stopped before its own first sample leaves the file it was handed,** for the one after it.
- **Not kept:** news and what five seconds came to while watched, which go up at once; the flight recorder's half hour; what clients said they hear of the AP, asked again within minutes.
- **Two lone minutes on the Office AP were not this, and are not mended by it** (2026-11-15, 02:54 and 17:31 UTC): the daemon ran on, the manager was restarting, and a recording was going up. Neither minute reached the manager, radios, clients or uplink; why is not established. A reused connection to a server that has gone says an error on the main build, as it should, with plain HTTP; with TLS it was not tried.
- **A minute lost to an AP's own restart is not this either:** an Arista C-460's two of 2026-11-19 were its reboots.

## Checked

- **The cause,** in the manager's record from 2026-11-11 and the Garage AP's log of 2026-11-19 against it: the minute lost is the one whose closing sample the stop came before.
- **What decides (`aeolus.minutes`),** with the CI's ucode and on two APs (OpenWrt 25.12.5 and the port's main build) to the same output: a stop in a minute, with the next sample in time and with it missed; a first sample at the time of the last kept, and of the only one; a stop after a minute's last sample, which is how one was lost; a stop across its end; a last sample 15 s, 20 s, ten minutes, an hour and more than an hour before; a clock since set back; the minutes not sent, good and bad, and more than are kept; a file that is nothing a daemon keeps; and one with odd things in it.
- **The daemon, on an Arista C-360 on the port's main build,** a copy beside the one procd runs, with no manager to send to, stopped and started again once it had gone, as procd does: two seconds after a minute's end; in the middle of the next minute; and after that one had closed. Each time it went on from what the one before kept, with no sample missed. The minute that would have been lost, and the one stopped in, came to what the AP's own daemon sent the manager of the same minutes: each radio's busy time and its most, its packets and bytes, each client's seconds, and the uplink's bytes, to the number.
- **The manager,** by its own test of a minute sent again: kept once.
