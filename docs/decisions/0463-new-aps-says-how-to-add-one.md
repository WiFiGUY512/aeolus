# 0463. New APs says how to add one

- Status: Accepted (Griff, 2026-12-21: "Merge #590 and #591"). Released in v0.432.0, which was published on 2026-12-22
- Date: 2026-12-20
- Proposed by: Claude, from the first run of the Home Assistant work (0458): a new person signs in to an empty manager and is told only "No APs here yet."
- Refines: 0083 (installing from the manager), 0033 (enrolling, and the certificate's fingerprint), 0455 (the address APs are told to use)

## Context

An AP joins a manager with one line, run on it as root. The line holds the manager's address and the fingerprint of its certificate.

Only the installers print it: `install.sh` at its end, the Home Assistant app in its log, the container guide by hand. The manager's own pages never say it. A person who signs in for the first time finds an empty Overview that says "No APs here yet.", and a New APs page that says "No APs are waiting. An AP running the agent lands here when it enrolls". Neither says how. They must go back to wherever the line was printed, or to the documentation, and for a manager installed weeks ago, or by someone else, work the fingerprint out again with `aeolus fingerprint`.

The manager knows all of it: the address it tells APs (0455), and the certificate it serves.

## Decision

- **`GET /v1/install/line`**, for anyone signed in: `{url, fingerprint, line, advertised}`.
  - `line` is `wget -qO- --no-check-certificate <url>/install | sh -s -- -f <fingerprint>`, as the installers print it.
  - `url` is the manager's as the installer script is given it (0455): the advertised address where the certificate served covers it, else the Host the request came by.
  - `fingerprint` is the certificate served now, so it follows a renewal (0375).
  - None of it is secret: the script and the certificate are handed out with no token (0083). It is behind sign-in only because nobody else has a use for it.
  - `404` where the manager hands out no agent.
- **New APs shows it**, in a panel, Add an AP: what it needs (OpenWrt 24.10 or later, root, SSH), the line, a Copy button, and one sentence on what the line does and that nothing on the AP changes until it is moved into a site.
  - With no AP waiting, the panel is the page, in place of "No APs are waiting". With some waiting, it comes after them.
  - Where the address is not an advertised one, the panel says so: it is the one the page was opened at, and the AP must reach the manager by it too. Where that is a name, it says to put the manager's IP address in its place, as getting-started.md has it: OpenWrt's DNS refuses a name that answers with a private address.
- **The page is titled as its link names it:** New APs, where it said Landing Zone (the name it was made with, 0032) under a link that said New APs.
- **A first network's VLAN:** the field's mouseover, and what the form says when it is left empty, now say that 1 is the network the AP itself is on, for a place with one network and no VLANs, as getting-started.md does. The form still starts empty: a network put on the AP's own network by a number nobody chose is not one to make by default.
- **An empty Overview points there:** "No APs here yet. An AP is added in New APs, and moved into a site from there."

## Consequences

- The first minutes are: sign in, New APs, copy, paste on the AP, and it is there to adopt. No log to go back to, and no fingerprint to work out.
- The line is always the manager's own word for its address and certificate, so it is right after a renewal or a changed advertised address, where a line kept from the installer's output would not be.
- A viewer sees the line too. It lets them do nothing: an AP that runs it waits in New APs for someone who may adopt it.
- The demo (0438) hands out no agent, so its New APs page is as before.

## Not yet

- No first-run page that walks a person through a site and a first network after the AP is there.
- The panel does not offer `-u <port>` for an AP whose bridge has more than one port; the installer says so when it is needed.
- Nothing for an AP that cannot run the line: one with no shell access.

## Checked

- `internal/api`: the line as given to an admin and to a viewer; refused with no token; `404` with no installer; the fingerprint that of the certificate served, of the manager's own book and of one handed to the installer; an advertised address given when the certificate covers it, and not when it does not.
- The page, against a manager in a container: see the pull request.
