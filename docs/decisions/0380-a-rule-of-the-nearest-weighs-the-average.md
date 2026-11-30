# 0380. A rule of the nearest weighs the average of a client's looks

- Status: Accepted (Griff, 2026-11-15: "2 go", of "go or no-go on judging 'nearest' by the average reading, after the TV's bad move on Nov 13")
- Date: 2026-11-15
- Proposed by: Claude, from the steering watch owed by 0356
- Refines: 0321 (wherever a client is heard best), 0356 (one judgement and one move for "heard better elsewhere")

## Context

- **A client with a rule of the nearest is on the AP that hears it best** (0321). Its AP sends it away in two cases:
  - another AP hears it more strongly, by the network's margin, at two looks running;
  - no other AP has a reading of it on its band for two minutes while it is heard here under -75 dBm: the APs cannot compare, and it is put off to choose again.
- **Both set the other APs' readings, or -75, against how it is heard here, and that was hostapd's word at that look:** the level of the last frame the radio took from it.
- **One frame may be far under the rest.** The TV in the living room, the one household client with such a rule that takes requests, is heard on the Living Room AP's 5 GHz at -67 or -68, minute after minute, -69 at its weakest. Twice a look read -76:
  - **2026-11-10, 22:21 CST.** No other AP had a reading of it. It was told to go, went to the Garage's 2.4 GHz at -81, and was back within the minute.
  - **2026-11-13, 23:42 CST.** The same. It was put off, landed on the C260's 5 GHz at -80, was put off there half a minute later (the Living Room's scan radio heard it at -59), came back to the C260, and stayed there at -80 for half an hour until its rule moved it home.
- **The minutes around both show nothing weak:** -67 and -68 on average before and after, -69 at the weakest. The level it was put off for was one look's.
- **The two-minute case acted on a single look.** The comparison takes two looks running, ten seconds, which one odd frame does not span but two may.

## Decision

- **A rule of the nearest weighs how a client is heard here by the average of its looks over the last half minute,** to the nearest dB, this look with them: six looks, as the daemon looks every five seconds. Half a minute is how long another AP's reading of the client holds, so both sides of the comparison are of the same time.
- **Both cases use it:** another AP must hear the client more strongly than that average, by the margin; and it is put off to choose again only where that average is under -75 dBm.
- **The record says the average:** an asking by the rule gives, as the level the client was heard at here, what it was judged by.
- **A look at which hostapd says no level is left out** of the average. With no level in the half minute there is none, and nothing is done, as before with no level at the look.
- **The looks are kept with the client while it is on this AP,** and only for one judged by its rule of the nearest. They are not kept across a restart of the daemon: it takes the looks it then has.
- **Sticky is as it was.** A network's "heard better elsewhere" (0289) still sets the others' readings against the last look. It acts only while a client is heard here under the network's floor, and changing how every client of a network is judged was not what was asked.

## Consequences

- **One odd look moves no one.** Five looks at -67 and one at -76 are -68 or -69 on average: not under -75, and an AP that hears the client at -70 is not 5 dB over it.
- **A client that has moved, or is steadily weak, is acted on as before, a little later.** One that drops from -67 to -80 and stays there is under -75 on average at the fourth look, fifteen seconds on. Rules of the nearest are for things that stay where they are, so the wait costs nothing.
- **It works the other way too.** A client heard at -75 that reads -66 at one look is still sent to an AP that hears it at -67.
- **A level that stays wrong for a quarter of a minute still acts.** The average guards against one or two looks, not against a radio that misreads a client for longer.
- **`better()` takes one more option,** `here`: how strongly the client is heard here, where that is not hostapd's word at the look. A rule that wants another measure gives it there.
- **No setting.** The half minute is a constant of the agent, `NEAREST_OVER`.

## Not done

- **The driver's own average** (nl80211's `signal_avg`) is of many frames and would be steadier still. hostapd does not give it on ubus, and the steering daemon would have to read each station from the driver at every look. The average of the looks needs nothing new and is the same on every driver.
- **A scan radio's reading set too high against the serving radio's.** On 2026-11-09 the TV was sent from the Living Room (-67 there, the other AP's scan radio -57) to the C360 and back half a minute later (-69 there, the Living Room's scan radio -59): each AP's scan radio read it 10 dB over the other's serving radio. "Back twice, it is left there" (0321) ended it. It is a matter of how the scan radios are set against the serving radios (0321), not of the looks, and is not changed here.

## Checked

- **`agent/test/steer.uc`, with the CI's ucode and on OpenWrt 25.12's (musl), to the same output.** Every case from before prints unchanged: their clients are heard at one level throughout, where the average is the look. New cases:
  - two clients heard at -67 that read -76 at two looks running: one no AP has a reading of is left (-70 on average), and one the other AP hears at -70 is left too;
  - one read at -80 and -74 by turns, with no AP's reading of it, is put off at two minutes, and its record says -77;
  - one read at -75 but for one look at -66, which the other AP hears at -67, is told to go at the second look, and its record says -73;
  - the average itself: to the nearest dB, a look with no level left out, the looks of the last half minute only.
- **The agent compiles on OpenWrt 25.12.5.**
- **To watch after its release:** the TV's askings in the steering records. None by its rule with no AP named, while its minutes on the Living Room AP stay at -67 or so.
