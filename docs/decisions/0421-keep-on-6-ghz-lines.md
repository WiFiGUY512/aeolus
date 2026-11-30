# 0421. Keep on 6 GHz's own lines

- Status: Accepted (Griff, 2026-11-29, about 10:35 CST: "We need to make this the limit where aeolus allows it back on 5ghz", then "I had to change it because the phone wanted improvement before it would use home wi-fi again. 6ghz"; and about 11:10 CST: "How about making it adjustable? Also it would need to change for the channel width. 160 require 3db better than 80 and 6 db more than 40")
- Date: 2026-11-29
- Proposed by: Claude
- Refines: 0300 (Keep on 6 GHz)

## Context

- **Keep on 6 GHz (0300) begins to keep a client the moment one look hears it at -72 dBm or better, and lets it go after two looks in a row under -72.** One line serves for both, and it is fixed in the agent.
- **a phone sat on the Living Room's 6 GHz on Home Wi-Fi until 09:23 CST on 2026-11-29, heard there on average at -74 to -76 dBm**, with single readings anywhere from -60 to -83.
  - Between 07:51 and 09:33 CST it was kept off that AP's 5 GHz some 45 times, each ending at -73 to -83. Each time, a single reading at -72 or better began a keeping, and the next weak looks ended it.
  - Back on the Living Room's 6 GHz at 10:26, after an hour on the C260's 5 GHz, it was heard at -79, and 47% of the frames to it were sent again. The phone itself heard the same AP's 5 GHz at -63.
  - The phone said Home Wi-Fi needed improvement and would not use it, so Griff moved it to Home_Wi-Fi_IoT at about 10:30, where it joined the same AP's 5 GHz at -69.
- **A phone wanders about any single line as it is carried or set down.** With one line, the keeping starts again at each strong reading.
- **The same signal is worth less on a wider channel.** Twice the width takes in twice the noise, 3 dB, so 160 MHz needs 3 dB more signal than 80 for the same link, and 6 dB more than 40.
  - The AP judges the client by how strongly it hears it. A phone sends no louder on a wider channel, and its acknowledgements and management frames go at 20 MHz whatever the width, so the reading does not rise with the width.
  - Home Wi-Fi's 6 GHz runs at 160 MHz on every C-360, and its 5 GHz at 40 MHz. The Phone-B's -79 on 6 GHz at 160 was like -85 at 40, beside the -63 to -69 it had on 5 GHz.

## Decision

- **Two settings of a network, beside `steering.keep_6g`:**
  - `steering.keep_6g_from`: the signal, in dBm, at or above which a client on the network's 6 GHz on an AP begins to be kept there. Unset, or weaker than `keep_6g_under`, it is `keep_6g_under`. From -85 to -50.
  - `steering.keep_6g_under`: the signal, in dBm, under which a kept client is let go, two looks running. Unset, -72, as before. From -85 to -55.
- **Both lines are as at 80 MHz.** Each AP moves them by its 6 GHz radio's width: up 3 dB at 160 MHz and 6 dB at 320, down 3 dB at 40 and 6 dB at 20. A width it does not know is as 80.
  - The width is the radio's mode as netifd has it (`HE160`, `EHT320`), read by the steering daemon with the radio's networks.
  - This holds for the unset -72 too. So a network that sets no line now lets a client go under -69 on a 160 MHz radio, and under -66 on a 320 MHz one.
- **Everything else of 0300 stands:** only a client on 6 GHz on that AP is ever kept, a client that leaves that 6 GHz is let go at once, and every other AP stays open to it.
- **The renderer writes a network's lines into the steering daemon's section only where one of them is set:** `list keep_6g_with '<network> from=<dBm> under=<dBm>'`, from as under where it is not set, and under -72 where it is not. The manager's render check wants the same.
  - A network that sets neither renders as before. So an agent from before this one passes the check until a network sets a line, and the lines are set only once every AP runs an agent that has them.
- **The daemon reads each entry as it reads sticky's and balance's (`with_of`):** a line out of its bounds, or one it does not know, is as unset.
- **The UI shows them under Roaming and steering, after Keep on 6 GHz:** "Keep from (dBm, as at 80 MHz)" and "Let go under (dBm, as at 80 MHz)".
- **Home Wi-Fi gets `keep_6g_from` -68 and `keep_6g_under` -75** once the fleet runs the agent with them. On its 160 MHz radios that is -65 and -72. At the spot where the Phone-B gave the network up, it is then kept only on a reading of -65 or better, which is rare there, and let go under -72.

## Consequences

- **A phone carried to where 6 GHz is weak is let go, and is not taken back at the next strong reading.** It reaches the AP's 5 GHz by its own roaming, and stays on the network.
- **Near the AP, at -65 or better, a phone is still kept on 6 GHz as 0300 meant.**
- **Nothing restarts when a line is set or changed.** Only the steering daemon's section changes.
- **Each network has its own lines.** A household network and a lab network may keep clients differently.
- **A radio moved to another width moves its lines with it,** with nothing to set again.
