# 0447. Beacon requests ask for no frame bodies

- Status: Accepted
- Date: 2026-12-13
- Proposed by: the porting session's finding on B265, and Griff's "Do the fix" (2026-12-13, 22:5x CST), during the stabilization of 0446: a narrow fix, with a check that fails without it.
- Refines: 0206, 0289, 0399

## Context

On 2026-12-13 the C-200's IPQ6018 Wi-Fi firmware (2.7.0.1-02409) crashed four times on port build 267, at 12:57, 13:12, 15:02 and 17:25 CST. Each time it hit the same assertion: a message to the host larger than the firmware allows. All four recovered.

What the records show:

- **The manager's records:** at every crash a Samsung S2x Ultra phone was on the C-200's 2.4 GHz network. It was the S26 three times, and the Phone-B a minute after it joined.
- **The C-200's remote syslog:** the last hostapd line before each crash is the phone's acknowledgement of a beacon request. No report for that request ever arrived.
- **What the phone sends:** from 12-06 to 12-13 the S26 answered 7 of 14 requests on 2.4 GHz.
  - Its answers held up to 9 entries, and up to 2070 bytes in one frame.
  - aeolus-live names its own BSSID in the request, so a well-behaved client sends one entry. The phone ignores the filter.
  - The largest answer the firmware ever passed was 2217 bytes.
- **Conclusion:** an action frame from a client near the 802.11 maximum (2304 bytes) kills this firmware. Aeolus's beacon requests are what draw the large frame out.

Why the frames are that large: a request with no Reporting Detail subelement leaves the client to the standard's default. The client then puts each beacon's whole frame body in its report, up to 224 bytes an entry.

Aeolus reads only a report's fixed fields: its operating class, channel, RCPI, RSNI and BSSID (`measure.report`, `measure.notified`). It never reads the bodies.

## Decision

- **Every beacon request names Reporting Detail 0** (802.11-2020 9.4.2.20.7): no frame body in the report.
  - Both senders build the request in one place, `measure.request`, so neither can leave it out:
    - aeolus-live, which asks of the AP's own BSSID (0206, 0399);
    - aeolus-steer's `beacon` action, which asks of a network's SSID (0289).
  - A ten-entry answer is then about 300 bytes. Every AP and every client gains airtime.
- **It is not a fix for one client.** It asks only for what Aeolus reads, which is how the request should always have been made. Under 0446's stabilization, it is the narrow fix for B265.
- **A hostapd that does not know the field ignores it.** Stock OpenWrt 25.12.5's (Shed) does not have `reporting_detail`.
  - Checked by asking for an absent client, so no frame was sent:
    - stock 25.12.5 (Shed) and port build 115 (Office) gave the same answer with and without the field: no such client;
    - a request missing its duration was refused as an invalid argument. So the request was parsed, and the unknown field passed.
  - There the requests go out as before, and the R7800's radios are not the IPQ6018.

## Consequences

- **Test:** agent/test/measure.uc prints the three kinds of request.
  - `TestAgentMeasure` fails without `reporting_detail: 0` in them.
  - Both daemons compile with CI's ucode.
- **Proof on the air:** after the release, porting's remote syslog of the C-200 shows the Samsungs' report sizes, and the clients' "heard" values in the manager keep coming.
  - Porting's deliberate test stays a separate question for Griff: the Phone-B asked once with each detail.
- **What this does not fix:** the firmware's limit stays.
  - A client could still send a large action frame of another kind. That is porting's, with Qualcomm's firmware.
  - The C-200's hang of 12-11 is a separate bug (B266).
