# 0377. Attacks seen in the joins, names that read as ours, and a radio known whole

- Status: Accepted (Griff, 2026-11-14: "do the rest", of the gaps a comparison with Arista's CloudVision ranked. This is 10: attack detection, and a rogue classification policy)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0106 (`rogues.known`), 0118 (every try to come online is recorded), 0133 (a wrong passphrase is told from no answer), 0160 (threats), 0362 (one meaning of rogue)

## Context

- **Aeolus tells a rogue AP by where it is:** on our wire, or sending one of our SSIDs from a BSSID not ours (0160, 0362). It says nothing of what is done to a network from the air.
- **Every try to join is already recorded, with where it stopped and why** (0118): a wrong passphrase, told from a client that went silent (0133), a try that never got past its first frames. The manager kept them for the client's own page, and looked at no pattern across them.
- **An evil twin need not use our name letter for letter.** "Home W1-Fi" beside "Home Wi-Fi" was any other network.
- **`rogues.known` named BSSIDs one at a time.** A radio gives each of its networks a BSSID that differs in a byte, and a test AP beside the site grew a dozen entries.

## Decision

### Attacks, from the tries to join

- **Nothing new is asked of an AP.** Every minute the manager looks at the tries of the last ten that failed, an AP's network at a time.
- **`passphrase-guessing`, a warning:**
  - one device with 10 wrong passphrases or more;
  - or 5 devices or more, none of them that many, with 20 or more between them: guessing under addresses that change.
  - WPA2's wrong passphrase stops at the keys, WPA3's at its confirm: both count.
- **`join-flood`, a warning:** 30 devices or more that began to join one AP's network and none of which got as far as its keys: made-up devices that fill a radio's list of clients.
- **Each says what else it may be:** a device that keeps trying an old passphrase; a passphrase changed and its devices not told; a crowd at the edge of an AP's reach.
- **The APs' own test clients are left out,** which try a wrong passphrase on purpose.
- **Both are of the security group** (0369), sent where a site sends those.

### A name that reads as ours

- **An SSID that reads as one of Aeolus's at a glance, from a BSSID not the APs', is a suspect,** as one of that very name is: listed with the rogues, an alert on each AP that hears it, with the name it reads as.
- **Reads as:** the same once its case, its spaces and its joining marks (`_`, `-`, `.`) are gone and the digits and signs that stand in for letters are read as them (0 as o, 1 and ! as l, 3 as e, 4 and @ as a, 5 and $ as s, 7 as t).
- **Not a name of under five letters,** which another is like by chance.
- **`rogues.known` quiets one,** as it does any suspect: a neighbour whose name happens to be like ours.

### Known by its beginning

- **A `rogues.known` entry is a whole BSSID, or its first three, four or five bytes,** and then every BSSID that begins so is known: a maker's prefix, or a radio's.
- **Networks heard gains "Its radio…" beside "Mark known…":** the first five bytes of the BSSID, which covers every network that radio sends.
- **What airscan is told to trust (0304) is whole BSSIDs alone,** as before.

## Consequences

- **A site that changes a passphrase sees `passphrase-guessing` until its devices are told.** It says so.
- **A device with an old passphrase that never gives up raises it too,** every ten minutes it keeps on: it is the same on the air as one that guesses, and blocking it on the network (0100) ends both.
- **A flood is seen only as far as the APs record it.** An AP that is so flooded it records nothing says nothing; its other alerts would.
- **A prefix knows more than it names.** Three bytes is every AP of a maker: a rogue of that make is then known too. The page offers five.
- **Nothing here stops an attack.** It tells a person of one.

## Not yet

- **A BSSID of our own sent by another** (spoofing). An AP reports its BSSIDs without the network each is of; with that, one of ours heard elsewhere under another name is told.
- **Deauthentication floods.** They are aimed at clients, and an AP does not hear what is sent in its name; a scan radio could count them.
- **Rules by maker, signal or security** for what is a rogue.
- **Taking clients off a rogue** (containment), as 0160 left it.

## Checked

- **Known by its beginning:** three, four and five bytes, and a whole BSSID; none by an empty list.
- **Reads as:** case, marks and stand-in digits; not a longer name, a shorter one, or one of under five letters; and what such a network is, known, on the wire, or from one of the APs' own BSSIDs.
- **Attacks:** one device that guesses and one that mistyped; six devices with four wrong tries each, by WPA3's confirm; thirty devices that never finished and twenty-nine; tries that failed after the keys, which are neither; the test client left out; and the alerts they raise.
- **The tries that failed, from the store:** by device, stage and reason, with how many and when; not those that got on, nor those from before.
- **Not seen yet on real APs:** nothing in the lab guesses or floods. The lab's last day had no wrong passphrase at all, and 20 tries that stopped before the keys. Of the names the lab's APs hear, none reads as one of its own: the rule raises nothing new there.
