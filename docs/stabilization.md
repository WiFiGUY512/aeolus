# Stabilization (0446)

Two weeks from the day the 0446 release candidate is deployed, with new features held except for the decisions recorded below. What is met is written here as it is met, newest first in each section. Times are US Central.

- Started: 2026-12-13, when Griff approved the release candidate (9:41 PM); it ships as v0.419.0.
- Ends: 2026-12-27.
- The same evening the APs went to port build 270 (OpenWrt; kernel and modules as 267's). Anything new on an AP from then on may be either one's.
- **Exception, 2026-12-14:** Griff had the R4 Overview preview ([0448](decisions/0448-r4-overview-preview.md)) merged inside the period ("Merge it now"). It is UI only, with no server, schema or agent change. It shows only where a browser picks Look › R4 preview; the current look stays the default.
- **Exception, 2026-12-14:** Griff had R4 made the default look ([0449](decisions/0449-r4-the-default-look.md): "make R4 the default look"). It is UI only, again: the look a browser shows when it has picked none. Look › Classic in the account menu puts the look before it back, in that browser.
- **Exception, 2026-12-14.** Griff approved the first part of 0445 during stabilization. [Org Clients](decisions/0450-org-clients-summary.md) reads one page of current Wi-Fi clients from the manager. The agent and database schema are unchanged.
- **Exception, 2026-12-14.** Griff approved extending 0445 to [Org Overview](decisions/0451-org-overview-summary.md), including merge and deployment. Both looks read one AP page and current service totals. No AP agent or schema change.
- **Exception, 2026-12-15.** Griff approved [Org APs and Networks](decisions/0452-org-aps-and-networks.md), including merge and deployment. This completes the four Org views measured in 0445. The agent and schema are unchanged.
- **Exception, 2026-12-15.** Griff approved [expandable network overrides](decisions/0453-network-card-overrides.md), including merge and deployment. Network cards compare inherited and configured values. The agent and database schema are unchanged.
- **Exception, 2026-12-15.** Griff approved [DHCP by network](decisions/0454-dhcp-by-network.md), including merge and deployment. The manager summarizes existing observations. The agent and database schema are unchanged.
- **Exception, 2026-12-17.** Griff asked for [the address APs are told to use](decisions/0455-the-address-aps-are-told-to-use.md) ("build the advertised address setting now"), for a manager behind NAT or in Kubernetes. Nothing changes on a manager that does not set it. The agent and database schema are unchanged.
- **Exception, 2026-12-17.** Griff asked for [a container image](decisions/0456-a-container-image-for-clusters.md) as an install path, "though not the one home users should be advised to take". It adds release files and a guide; the manager gains only the Updates card's word for a container. The agent and database schema are unchanged.

## Defects

What went wrong, how it was found, and what became of it: the fix and its check, or why it waits.

- **2026-12-20 22:47: two APs were said to send reports the manager could not take, with nothing wrong with them** ([0466](decisions/0466-an-asking-has-no-longest.md)). `report-trimmed:heard` on OfficeOpenWrt and Shed-AP, at every report since.
  - **What:** the manager refused a device heard asking (0410, 0413) whose asking had gone on for more than a week. The agent keeps one asking for as long as a device asks, so a week after an AP starts, every device near it that never stops is refused: on Shed-AP, two neighbours that began at its last start, 12-13 22:46, with 97,881 and 70,947 probes since. The other APs would have followed as each passed its week.
  - **Worse than the warning:** the same limit ended the stuck alert of a device of ours stranded for a week. None has been.
  - **Why it was not met before:** it takes an AP that has run for a week with the same device asking all the while. These two had, since 12-13 22:46. Not caused by v0.430.0. The alert log has the same warning on Shed-AP once before, 12-09 23:28 to 12-10 10:02, which nobody followed; whether it was this was not looked into.
  - **Found:** 12-21, checking the alerts after v0.430.0 went on.
  - **Fix:** 0466, in the manager alone: an asking is taken however long it has gone on, and its count past ten million. The agent is unchanged. Tested, and the test seen to fail without it. Merged on Griff's "Merge and release" and released as v0.431.0 on 2026-12-21.
  - **Check:** the lab's manager went to v0.431.0 at 14:23 (down for 22 s). The four askings it had refused, two on each AP and each 7.65 days long, are taken again and brought up to date by every report. The warning ended on both APs as the manager started and had not come back 16 minutes on, where after v0.430.0's start it was back within 3. All 10 APs reported; no error and no restart in its log; the other alerts are those from before. The agent is unchanged. Read from the manager's store and alerts, not from the Heard page.

- **2026-12-20 22:59: a manager fell over when its AP was removed, and would not start again** ([0465](decisions/0465-an-ap-removed-with-clients-lately.md)). Not the lab's manager: the one on the Home Assistant test machine, with one bench AP.
  - **What:** an AP removed within an hour of a client coming online at it ends the manager with a nil pointer, at once and at every start until the hour has passed. In every release since 0368 (2026-11-14), v0.428.0 and v0.429.0 among them.
  - **Why it was not met before:** nobody had removed an AP that had clients in the hour. The lab's manager would do the same.
  - **Found:** the morning after, by reading the app's state on that machine. Nothing had said so in the ten hours between.
  - **Fix:** 0465, three parts, each tested and each test seen to fail without its part. Merged on Griff's "Merge and release" and released as v0.430.0 on 2026-12-21.
  - **Check:** the lab's manager went to v0.430.0 at 10:57 (down for 30 s). All 10 APs reported within 5 minutes; no error, no failed pass and no restart in its log; the alerts are those from before. The agent is unchanged. No AP was removed from the lab's manager to prove it there: the test is the proof.

- **2026-12-13 22:10: the C-200 (OpenWrt0b3f) on 267 stopped reporting, then its Wi-Fi firmware crashed.** Porting found this before flashing it to 270, and is holding the flash.
  - **Silence:** it went from healthy to fully silent with no warning, and only a power cycle brought it back.
    - Its last health report (12-11 13:30) showed it up 24.3 h since the 267 flash, load 0.08, 541 of 899 MB free, 110 processes.
    - Its last wire test passed at 13:31 and its last radio minute was 13:33. Then nothing from it for 33 h.
    - Griff says he probably power-cycled it; it came back on a fresh boot at 12-12 22:29.
    - No watchdog rebooted it. The log of the hang went with the power cycle.
  - **Crashes:** on 12-13 its IPQ6018 firmware crashed four times, all recovered: 12:57:04, 13:12:04, 15:02:04 and 17:25:04. Each was the same assertion (htc.c:1476, a host message larger than its endpoint allows). All four fell at the same second of a 60 s cycle since boot.
  - **What the records rule out:** nothing in the manager's records lines up: no config apply, action, steering, power change or client event at those times.
  - **Porting's lead (B265):** the minute is aeolus-live's. At the first tick of each minute it sends 802.11k beacon requests (rrm_beacon_req) to up to 8 clients, each client every 300 s. The idea is that a large report from one client makes the firmware's message to the host too big.
  - **The manager's records fit that lead:** at every crash, a Samsung Ultra phone was on the C-200's 2.4 GHz "Home Wi-Fi". It was Griff's S26 Ultra at 12:57, 13:12 and 17:25, and the Phone-B Ultra at 15:02, a minute after it joined. The other 2.4 GHz clients are IoT devices that never answer beacon requests.
  - **What the C-200's remote syslog showed:** porting read it on Hermeneus.
    - At all four crashes, the last hostapd line is the phone's acknowledgement of a beacon request (BEACON-REQ-TX-STATUS, ack=1). The firmware assert follows in the same second, and no report for that request ever arrives.
    - Over 12-06..12-13 the S26 answered 7 of 14 requests on 2.4 GHz, with up to 9 entries and 2070 bytes in one frame. It ignores the BSSID that aeolus-live names and sends each beacon's whole frame body. The largest answer the firmware ever passed was 2217 bytes.
    - **Conclusion:** a client's action frame near the 2304-byte maximum kills the IPQ6018 2.7 firmware.
    - **The fix:** every beacon request now names Reporting Detail 0, so a 10-entry answer is about 300 bytes. Griff said "Do the fix"; it is [0447](decisions/0447-beacon-requests-ask-no-frame-bodies.md). Porting's Phone-B test stays a separate question for him.
  - **The 11-22 crash spells were not this:** on both the W-318 and the C-200 they were porting's B173 teardown tests.
  - **The hang is B266, and the box stayed alive:** the C-200's watchdog is armed (qcom_wdt, 30 s, fed by procd), and it did not fire, so only its network went quiet. Its remote log stops after an ordinary line at 13:33:05.
  - **Any fix must be narrow:** a fleet-wide change is not wanted for one client's or one firmware's bug.
- **2026-12-13 22:25: the C460's kept package copies had not been refreshed since 11-22.**
  - **Why:** the hourly keep replaces the copies only when it can fetch every package beyond the ROM. The C460 has 40 such packages, and its 21 IoT ones come from no feed it reaches, so every keep since they went on stopped at "kept as they were".
  - **Effect:** the 19 copies still hold 6.18.60 kmods, so a sysupgrade's early restore cannot put kmod-vxlan, veth or nft-bridge back. They come from the manager's feed only once the network is up.
  - **Possible fix:** keep the copies a feed has, and leave out those none has.
  - **What happened on its 270 flash (22:23):** all 19 came back from the 270 feed once the network was up. The keep still says "35 of 40" each hour.
- **2026-12-13 22:00: an AP kept a package that is not its build's.** Found during the 270 flash. After its sysupgrade, the C360-AP could not put back its kept `ustp-2026.10.28~1be05eb1-r2` before the network came up. That package needs `libubus20261123`, which no port build has had; every staged build feed carries ustp r1. The kept file dates from 2026-12-10 13:01, the hourly keep after that day's flash to 267. Garage and Living-Room kept r1 within the same few minutes. So the keep most likely took it from the snapshot mirror: same version, a newer libubus, as with libubox on 11-05 ([0315](decisions/0315-a-builds-own-packages.md)). Once the network was up, the restore installed r1 from the 270 feed, so nothing stayed broken. Still open: why the keep reached past the build's feed, and whether the next keep replaces the r2 file.

## Performance

- **2026-12-14 · Org Clients (0450).** On the synthetic 803-AP fixture, the median of three 5 GHz page opens fell from 3,927 ms on v0.422.0 to 365 ms. The page made 8 API requests including one summary, down from 812. It read zero AP configs on opening and during 41 seconds idle, down from 803 each time. One AP was unheard. The first page showed 200 of at least 3,203 matches. Org Overview still read 803 configs.

- **2026-12-14 · Org Overview (0451).** On the same 803-AP fixture at 5 GHz, the median of three R4 opens fell from 3,497 ms on v0.423.0 to 983 ms. API reads fell from 816 to 13 including one summary, decoded bytes from 6.31 MB to 1.24 MB, and AP config reads from 803 to zero both on opening and during 41 seconds idle. The page showed 802 APs up, at least 4,803 clients and the busiest of 800 radios with fresh measurements.

- **2026-12-15 · Org APs and Networks (0452).** In three 803-AP runs against v0.424.0, median APs readiness improved from 2,754 to 415 ms, and Networks from 2,560 to 397 ms. Median API requests fell from 812 to 9 for APs and from 815 to 13 for Networks. Both tabs read zero AP configs on opening, down from 803 each. In 41 seconds idle APs went from 803 config reads to zero. Networks stayed idle on both builds.

## Workflow friction

What was slow, unclear or easy to get wrong, and for whom.

_None yet._
