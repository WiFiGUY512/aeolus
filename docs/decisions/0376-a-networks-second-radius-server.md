# 0376. A network's second RADIUS server

- Status: Accepted (Griff, 2026-11-14: "do the rest", of the gaps a comparison with Arista's CloudVision ranked. This is 7: a second RADIUS server, then RadSec and CoA)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0098 (WPA Enterprise against a RADIUS server), 0111 (a server may disconnect a client), 0112 (MAC authentication), 0114 (each AP asks its RADIUS servers how they are), 0297 (hostapd's own options, where OpenWrt has none)

## Context

- **A network that signs its clients in against one RADIUS server stops letting anyone on when that server does.** Clients already on stay until their keys are renewed; no one new joins, and no one roams where the keys are not kept.
- **hostapd takes several servers, each with its port and secret,** turns to the next when the one it uses does not answer, and can be told to try the first again after a time.
- **OpenWrt's options take a list of servers, with one port and one secret for all of them.** Two servers of one site often differ in secret, and sometimes in port.
- **Each AP already asks its RADIUS server how it is** every half minute, with a Status-Server request (0114), and says so in its state report: a server that is down is an alert before a client finds out.
- **Of what the comparison named beside it:** a server disconnecting a client (CoA's Disconnect-Request) is there since 0111. RADIUS over TLS (RadSec) is not in the hostapd OpenWrt builds, the port's and 25.12's alike: its own words for it are "RADIUS: TLS not supported".

## Decision

### The setting

- **`network.<id>.radius.backup`: the second server.** `auth_server`, by its IP address; `auth_port` and `auth_secret`, the first server's unless set. For a network with accounting, `acct_server`, `acct_port` and `acct_secret` likewise; an accounting secret unset is the second server's sign-in secret where that is set, else the first accounting server's.
- **`network.<id>.radius.retry_primary`: every so many seconds an AP on the second goes back to the first,** by the clock. Unset or 0, as it is unless a site says otherwise, the AP stays on the second until that one fails in its turn. The first trial on real APs set this default: see the consequences.
- **For WPA Enterprise, and for a network with MAC authentication** (0112), as the first server is.
- **Refused as it is set:** a second server that is the first, at the same port; and one with no first to be second to.

### On the AP

- **The first server is written as before, by OpenWrt's options. The second is written as hostapd's own lines after it** (`hostapd_bss_options`): its address, its port, its secret, and for accounting the same; and `radius_retry_primary_interval` where retry_primary is set. hostapd reads its servers in the order they are written.
- **The AP asks the second server how it is too,** every half minute, as it asks the first. What hostapd counts of sign-ins is of the first.

### What is said

- **The AP's state report names both,** the second marked `second`. The network's RADIUS table shows it so.
- **Three alerts in place of one:**
  - **`radius-on-second`, a warning:** the first does not answer this AP, and the network's clients sign in against the second.
  - **`radius-second-silent`, a warning:** the second does not answer, and will not be there if the first fails.
  - **`radius-silent`, critical, as before:** no server of the network answers, and no one signs in.

### The secret, kept out of what the manager keeps

- **A secret in a line of hostapd's own is blanked as any other** in the copy of an AP's rendered config the manager keeps, and left out of what a failed check says: such a line is `name=value`, and its value is blanked where it is a secret of the config or its name ends `_shared_secret`.

## Consequences

- **Setting a second server restarts the network's Wi-Fi on each AP, once,** as any change to how it signs clients in does.
- **Turning to the second takes some 45 seconds of sign-ins that fail.** hostapd tries the server it is on several times, with longer waits between, before it takes the next: on the test AP, 41 to 50 seconds from the first sign-in that got no answer. A client that keeps trying is on within the minute; after that the AP is on the second, and sign-ins are as quick as ever.
- **Going back by the clock costs the same each time the first is still down.** hostapd's timer for it runs from when the network starts, not from when it turned, and it does not ask whether the first answers: on the test AP, with 60 seconds set, it was back on a first server that was down ten seconds after it had left it, and the network spent most of each minute letting no one on. Hence none unless set; a site that sets it should set an hour or more.
- **Left on the second, an AP stays there after the first is mended,** until the second fails or the network's Wi-Fi next starts. Both servers are taken to be as good as each other. The alert that says a network is on its second ends when the first answers again, whichever hostapd is on.
- **The second server must know each AP,** by its address and the secret, as the first does.
- **A server that takes no Status-Server requests** is said to be unverified, not silent, as for the first (0114); the alerts go by silent alone.
- **The setting reaches an AP only through an agent that knows it:** an older agent renders the network without its second server, the manager's check refuses that, and the AP keeps what it runs.

## Not yet

- **RADIUS over TLS (RadSec).** hostapd as OpenWrt builds it has none. It is asked of the port's build; where a hostapd has it, the lines are hostapd's own, as these are.
- **More than two servers.**
- **A second server that may disconnect clients** (0111 names one).
- **hostapd told to go back as soon as the first answers,** by the AP's own asking.

## Checked

- **The agent's render cases:** a second server with a port and secret of its own, for sign-ins and for accounting, and a time to go back; and one with nothing set but its address, on a network without accounting, and no going back. The manager's check holds the rendered config to the same.
- **The agent's reading of its own lines,** for the asking: each server with its port and secret, an accounting server's lines not a sign-in server's, one with no secret left out. The same print on the CI's ucode and on a 25.12 AP's, where the agent and the prober compile.
- **The manager:** a second server that is the first, or has none, refused; the three alerts, by which servers are silent; the secret blanked in the kept config and in what a failed check says.
- **On a real AP, over the air** (2026-11-14, v0.344.0: a throwaway network with MAC authentication on the W-318 test unit, two stand-in RADIUS servers on the other test AP at one address and two ports, each with its secret, and that AP's radio as the client):
  - **hostapd's own config had both,** the first by OpenWrt's options, the second after it with its port.
  - **Both up:** the client's sign-in went to the first, and each was asked how it was.
  - **The first stopped:** 41 to 50 seconds of the client's tries failed, hostapd said "No response from Authentication server ... failover", and the client was let on by the second; 75 seconds later it was let on at once, by the second again. The AP's report said the first silent and the second up, and the alert `radius-on-second` was raised.
  - **With 60 seconds set to go back,** hostapd was back on the stopped first ten seconds after it had turned from it: what set the default to none.
  - **The first started again and the second stopped:** `radius-second-silent`; hostapd, still on the second, turned back to the first after the same 45 seconds, and the client was let on.
  - **Both stopped:** `radius-silent`, critical, naming both.
  - **Ended, nothing was left** on either AP.
- **Not tried: accounting's second server, and WPA Enterprise** (the trial's network signed its client in by its MAC address). The lines are hostapd's own for both.
