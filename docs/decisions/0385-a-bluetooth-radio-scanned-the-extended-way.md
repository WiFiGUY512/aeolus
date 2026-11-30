# 0385. A Bluetooth radio scanned the extended way

- Status: Accepted (Griff, 2026-11-14, as relayed by the port's session, of an AP's Thread and Zigbee radio and "some way to expose that in home assistant"; the same chip is that AP's Bluetooth radio, which 0156 lends)
- Date: 2026-11-15
- Proposed by: Claude
- Refines: 0156 (an AP's Bluetooth radio lent to Home Assistant), 0281 (btmon where BlueZ has no hcidump)

## Context

- **An Arista C-460's Bluetooth radio heard nothing for Home Assistant.** Lent as any AP's is (0156), its proxy listened for Home Assistant and had the controller scan with `hcitool lescan`, as on every AP before it. The controller refused: "command disallowed".
- **A controller has two sets of commands to scan by.** The first is all an older one has. One with extended advertising (Bluetooth 5) has a second, and once its host has used any command of that set it refuses the first. Linux asks such a controller how many advertising sets it has as it brings it up, which is of the second set: so under Linux a controller with extended advertising refuses `lescan` from the start.
- **Read on the lab's APs, 2026-11-15.** The C-460's controller says it has extended advertising; it answered the first set's scan parameters with command disallowed, and the second set's two commands with success, and reported what it heard at once, as extended advertising reports. The controllers of the lab's C-360s, its W-318 and its C-260 say they have not, and scan the first way as before.

## Decision

- **The proxy asks the controller, once, whether it has extended advertising** (LE Read Local Supported Features). One that does not answer, as while it is down, is asked again at the next start.
- **One that has is told to scan by the second set's two commands,** sent with `hcitool cmd`: its settings (the 1M PHY, no gap, listening only, or actively where a Home Assistant asked, from the controller's random address as before), then to scan, every advertisement reported. A small shell holds the scan as `hcitool lescan` does for the others: interrupted, it tells the controller to stop; killed outright, it tells it nothing. So everything the proxy does around a scan (another's scan let finish, the survey given the radio and taken back, a scan the controller would not begin) is as it was.
- **What it hears is read from extended advertising reports,** each handed to Home Assistant as an advertisement was. Left out: one with no address, one whose data is not whole, one longer than ESPHome's API carries (62 bytes), and one whose signal the controller could not say.
- **What the controller is told is read both ways:** another's scan by the second set is let finish as one by the first is.
- **A controller without extended advertising is scanned as before.**

## Consequences

- **Only an AP whose controller has extended advertising changes.** In the lab, the C-460.
- **An advertisement only such a controller hears** (sent the extended way, not the old) reaches Home Assistant where it is whole and short enough. Long ones, and ones sent in parts, do not.
- **The controller must be up.** On the other APs their firmware brings it up; the C-460's did not when this was built, and does since its side was told. The proxy does not bring a controller up itself.
- **A controller set up again under the proxy stops scanning,** as the C-460's is when its radio's daemon starts again. The proxy starts the scan again when it has heard nothing for 30 seconds, as it did before this.
- **Scanning the coded PHY** (long range), which such a controller could, is not asked for.

## Checked

- **The reading of extended reports** (`aeolus.esphome`), with the CI's ucode and on two APs (OpenWrt 25.12.5 and the port's main build) to the same output: reports as the C-460's controller sent them, one and two to a packet, an answer to a scan, one sent the extended way; and those left out.
- **How a controller is had to scan** (`aeolus.hciscan`), the same three ways: a controller's answer that says extended, not, an error, and none; what it is told of scanning, both ways; the shell that holds the scan, listening and actively.
- **On the lab's C-460 by hand, 2026-11-15, before it was built:** the first set refused (0x0C), the second taken, and extended reports of legacy advertisements arriving from the devices around the bench.
- **The other lab controllers** (two C-360s, a W-318, a C-260) say they have no extended advertising, and keep `lescan`.
- **The daemon compiles on both builds.**
- **On the lab's C-460, 2026-11-15, the proxy itself, before its release:** run for half a minute beside the installed one, on a port of its own. It said the controller has extended advertising, held the scan by the shell, and in 16 seconds heard 709 advertisements from 13 devices, listening only. Ended, the shell told the controller to stop and left nothing running, and the controller reported nothing more.

## Not proven

- **A Home Assistant taking the C-460's advertisements.** None is connected to it yet.
- **An active scan the extended way,** which a Home Assistant asks for: tested as the shell it runs, not on the controller.
