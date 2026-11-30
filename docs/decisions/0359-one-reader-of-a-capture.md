# 0359. One reader of a capture

- Status: Accepted (Griff, 2026-11-13: "go ahead with Y1, Y3, Y5 and Y11", of the consolidation inventory's list; this is Y3)
- Date: 2026-11-13
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md)
- Refines: 0147 (a capture read in the page), 0341 (the packet viewer)

## Context

- **A failed attempt keeps a capture** (0135): the client's frames as the AP heard and sent them, and those that crossed its wire side.
- **It could be read two ways, by two decoders:**
  - **In words, by the manager** (0147). `GET /v1/connections/{id}/capture/frames` read the file in Go and gave each frame as a line: when, which side, from and to whom, what it was. The attempt's "Capture" line opened to a table of them.
  - **In the packet viewer, by the page** (0341). The same line's "Packets" link opened the same file in a window: the packets in a list, timed from the attempt's start, each taken apart into its layers and fields, with its bytes, a filter, and the file to download.
- **Two decoders of the same frames can come to differ** in what they name a frame or how they read a field, and each had to learn every new kind of frame.
- **The viewer shows all the table did, and more:** the time from the attempt's start, the side, the source and destination, the protocol, the signal and what the frame says, with trouble and the key exchange coloured.

## Decision

- **The manager's decoder goes:** `GET /v1/connections/{id}/capture/frames`, and the Go code that read a capture into words.
- **The attempt's capture is one line:** how many frames it holds and how big it is, a link that opens it in the packet viewer, and a link that downloads it.
- **The file itself is as it was:** `GET /v1/connections/{id}/capture`, for whoever may capture on the attempt's AP (0177), each reading logged.

## Consequences

- **One decoder to keep right,** the page's (`packets.js`).
- **A person reads a capture in the viewer,** one click from the attempt, where before the table opened in the attempt itself. The table's plain names for the two ends ("Client", "AP") are gone: the viewer shows addresses, as Wireshark does.
- **A tool that asked for the frames in words gets a 404.** None in the repository did: the page was its only caller.
- **About 800 lines go,** the decoder and its tests.
