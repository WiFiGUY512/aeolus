# 0471. A support file its owner can read

- Status: Accepted (Griff, 2026-12-26: "yes happy", of this design). Nothing is built yet
- Date: 2026-12-26
- Proposed by: Griff, 2026-12-26: "yes, write up the support file design", of the ideas a router vendor's guides gave. Written up by Claude
- Builds on: 0041 (secrets blanked in a kept copy), 0104 (actions an AP is asked for), 0177 (roles), 0323 (Suggest a feature), 0412 (the log read over ubus)

## Context

- **Aeolus is used by people we can't sit beside.** When something goes wrong for one of them, we ask for a log, then a release, then a config, a message at a time, and they have to know which commands to run.
- **What they send is posted in public.** Problems go in the public repository's issues. A log pasted there has their network's name, their devices' names and MACs, and their addresses.
- **The usual answer is a file only the vendor can open.** Its owner cannot tell what they are handing over.
- **Aeolus has most of what is needed:** the state reports, the alert log, the change log, and each AP's config with its secrets blanked. What it lacks is the AP's own log, and a way to hide names that keeps the file useful.

## Decision

### 1. One text file, read before it is sent

- **Support file makes one plain text file.** It opens anywhere and attaches to an issue as it is.
- **The page shows the whole file before it can be downloaded,** with a search box, so its owner can look for their own name in it. Each section can be left out.
- **Aeolus never sends it.** There is no upload and no address to send it to. The person downloads it and decides.
- It begins with what the person says went wrong, and when. The rest of the file is read against that.

### 2. Where it is

- **An AP's ⋯ menu: Support file,** for a problem with that AP.
- **The Admin page: Support file,** for the manager, with any APs the person ticks, five at most.
- **`aeolus support` on the manager's host,** for a manager that does not start.
- **`aeolus-setup support` on an AP,** for one that cannot reach its manager. It holds that AP's part alone.
- An admin of the AP's folder may make one for that AP. The manager's part needs an admin at the Org.

### 3. What goes in

Only what is in this table. It is a table in the code too, a row a section, each with where it comes from, how it is hidden and its longest size.

| Section | What it holds | From |
|---|---|---|
| Summary | Releases of the manager and agent, how the manager is installed, each AP's model, OpenWrt build, uptime | the manager |
| Alerts | Those of the last 7 days, when each began and ended | the alert log |
| Changes | Those of the last 7 days: when, and which settings. Not who, and not the values | the change log |
| AP state | Its latest state report: radios, networks on the air, ports, tunnels, how many clients | the manager |
| AP config | Its wireless, network, firewall, DHCP and system config, secrets blanked | the AP |
| AP health | Memory, storage, load, processes by name, package versions, crash records | the AP |
| AP log | The system and kernel log, from the programs listed for it: the kernel, hostapd, netifd, procd, usteer, Aeolus's own | the AP |
| Manager log | Its last 2,000 lines, kept in memory, so it is the same in a container | the manager |

- **A log line from a program not listed is left out, and counted.** "214 lines of 3 other programs left out" says so without saying what they were.
- **The newest lines are kept where a section is too long,** and the file says what was cut. The whole file is 2 MB at most.

**Never in it, whatever is asked:**

- passphrases, passwords, tokens, private keys, certificates' keys;
- captures, what clients looked up, and guests' details;
- accounts, and who did what;
- backups, or any database;
- where the site is: its map, its coordinates, its time zone. Times are in UTC;
- serial numbers, and a modem's or SIM's numbers.

### 4. How names are hidden

**Each name becomes the same stand-in all through the file,** so a reader can still follow one client from AP to AP.

| What | Becomes |
|---|---|
| A network's name | `network-1` |
| An AP's or folder's name | `ap-1`, `folder-1` |
| A client's MAC | `client-7 (Apple)`: the vendor is kept, as it often is the cause |
| An AP's own MACs | `ap-1/5g/network-1` |
| Any other MAC, as a neighbour's | `device-12` |
| A device's or person's name | `host-4`, `user-2` |
| A private address | `net-2.host-9`: which are on the same subnet still shows |
| A public address | `public-1` |
| A domain | `domain-1` |

- **The numbers are given in the order names are met, anew in each file.** Two files cannot be laid side by side to follow a person, and nothing in a file leads back to a name. A MAC hashed could be found by trying them all.
- **The page has the key, the file does not:** `client-7` is Dad's phone. When someone asks about `client-7`, its owner can look. The key stays on the manager.
- **What the person typed is hidden the same way.**
- **It is done in one place, on the manager,** for what comes from the AP too, which comes over the connection its reports use. The AP blanks its secrets before it sends anything. The two commands use the same rules; on an AP by itself, which has no list of clients' names, the log is left out unless asked for, and the command says why.

### 5. What catches a mistake

- **It is taken in by a list, not cleaned by one.** Something new in OpenWrt stays out until someone adds it.
- **The finished file is searched** for every secret, network name, AP name, client name, MAC and address the manager knows, in the forms logs write them: with colons, dashes or none, in capitals, a passphrase as text or as hex.
  - A secret found: no file is made, and the page says which section held it, not what it was.
  - Anything else found: that line goes, and is counted.
- **A name too short or too plain to search for,** as a network called "Home", is replaced where a line's form says it is a name. The page lists such names and asks the person to look for them.
- **It can't promise everything.** A log can hold a name the manager has never met. So the page says, beside the download: "Aeolus hid the names it knows. Look through the file before you share it."

### 6. Getting it from the AP

- **It is one more action (0104), `support`.** The AP hears of it at its next poll, gathers its sections, and sends them in one piece, compressed, 1 MB at most.
- **Each part has a time limit and is asked over ubus where it can be:** a hung `logread` once held an agent for 21 hours (0412). A part that does not answer is left out and said.
- **Nothing is restarted, changed or written to flash,** and nothing is read that is known to upset a radio, as its driver's debug files.
- **An AP that does not answer in 3 minutes, or whose agent is older,** has its part made from what the manager has, and the file says so. A file about an AP that is down is still worth having.

### 7. How long it is kept

- **On the manager for 7 days, with its key, then gone.** The latest five are kept, and one can be removed at once.
- The manager's log says who made one and who downloaded it.

## Not in this

- Sending it anywhere, or opening an issue with it.
- Reading a file and saying what is wrong.
- A capture. It has its own page and its own rule about who may take one.
- Files made by themselves when something fails.

## Turned down

- **An encrypted file for the maintainers.** Its owner could not check it, and it could not go in a public issue.
- **A tar of `/etc` and `/var/log` with secrets taken out.** Whatever the list forgets is published.
- **Leaving names in and asking people to edit them out.** They would miss some, and different edits to one name break the thread.

## In order

1. The table, the hiding and the search, for what the manager holds already; the page and the download. It is useful by itself.
2. The AP's own part: config, health and log, by the action.
3. The two commands.

## How it will be checked

- A made-up site with a known value of every kind planted in every section and in each form: none may be in the file.
- A file made in the lab and searched for the lab's own names, by something other than the code that hid them.
- A real fault from the lab, given as a file alone to someone who was not there: could they tell what was wrong? If not, the table is wrong.

## Settled with the design

- **Private addresses are hidden,** though `192.168.1.x` tells nobody much: people are uneasy to post it.
- **A client's vendor is kept,** though in a small home it says what someone owns.
- **7 days** of alerts and changes, and 7 days kept.
