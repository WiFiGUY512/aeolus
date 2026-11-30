# 0372. A portal's vouchers

- Status: Accepted (Griff, 2026-11-14, of the gaps a comparison with Arista's CloudVision ranked: "build 1, 2, 3, 6". This is the rest of 6: vouchers, after the portal itself, 0371)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0371 (a network's guest portal)

## Context

- **Agreeing lets anyone on.** A site that wants only the people it chose hands them something: a front desk gives a guest a code.
- **Aeolus has per-user keys (0070),** which do this on a WPA2 network, each its own passphrase. They are not for an open network, nor for one code good for a guest's three devices for a day.
- **The portal (0371) already has what a voucher needs:** a page a guest must pass, a set of who is let on, and the APs of a network coming to one word of it through the manager, which is not in a guest's path.

## Decision

### A network's portal takes vouchers

- **`network.<id>.portal: voucher`.** The page asks for a code where `click`'s has a button. What the site says is above it, as before.
- **A voucher is a code and three numbers:** the minutes it is good for, the devices it allows, and the days in which it may be first used.
- **Its minutes run from its first use,** for every device of it: a second device, an hour in, has what is left.
- **A code is eight letters and digits,** none of those taken for one another, shown in two halves. It is typed as it comes: small or capital, with the dash or without.

### A person makes them, at the manager

- **On the network's card: so many at once,** up to 200, each with the same numbers and a note. They are shown to be copied and handed out, and stay listed, with what has become of each: not used yet, in use and until when, run out, never used in its time, revoked; and how many of its devices have used it.
- **Making and revoking them takes the keys right** at the network's folder, as a network's per-user keys do. A viewer there sees the list without the codes.
- **Revoke ends it:** it lets no one on any longer, and those it let on are off every AP within seconds.
- **The MCP adapter has them too,** and the portal's guests: `list_vouchers`, `make_vouchers`, `revoke_voucher`, `list_portal_guests`, `end_portal_guest`.

### An AP checks a code itself

- **The APs of the network are sent each voucher's hash,** not its code, in the answer they already hold open for who is let on (0371), within seconds of its making. An AP hashes what a guest types and compares.
- **A code is good with the manager away,** as when the AP last heard from it.
- **The AP lets the client on until the voucher's time ends,** and tells the manager, as it tells of any client it let on, with the voucher.
- **The manager counts a voucher's devices across the APs,** and is the one word of when its minutes began. What an AP let on that the manager does not take, as a third device of a voucher for two that two other APs let on first, the manager says, and the AP takes that client off again.
- **Six wrong codes in a minute and a client waits,** on that AP.

## Consequences

- **With the manager away, a voucher for one device can let one on at each AP,** until the manager is back and says which were too many.
- **A voucher's hash is no secret from someone who holds an AP:** eight characters can be tried one by one against it. An AP is trusted with the network's passphrases already.
- **A code is a guest's whole proof,** typed over plain HTTP, on what may be an open network. It is good for a while, on a counted few devices, and can be revoked.
- **The manager keeps a voucher a week past its end,** and then forgets it.
- **A client is still its MAC.** A phone that changes its MAC is another device of the voucher, or one too many.

## Not yet

- **Printing them,** a sheet a row, or with the network's QR code.
- **A voucher that limits how much its devices send** (0360's `rate_limit`).
- **A voucher for one named guest,** with an e-mail address to send it to.

## Checked

- **0371's trial, finished on v0.338.1:** the manager took what the first test AP told it, and the second, given the network, held the first's client as let on 45 seconds later, most of them the AP applying its config; a restart of the firewall and of the portal itself each left the client let on; and its ten minutes over, it was sent to the portal again.
- **The portal's own judgement,** printed by the real ucode: a code as it is compared; a voucher never used, begun, begun by another device, never used in its time, run out, none such, another network's; two devices this AP let on that the manager has not counted; the page; a good code, a wrong one, a good one after too many tries.
- **The manager and the agent make the same hash** of the same code: the API's test holds the manager's to what the agent's test prints.
- **The store:** a first use starting the minutes, a second device held to the same end, a third refused, after its time and never used in its time refused, revoking taking its clients off.
- **The API:** making within bounds and by right, the list with codes and without, the AP sent hashes and never a code, clients let on by a voucher and refused, revoking.
- **The agent's render case** with a network whose portal takes vouchers; the manager's check passes it.
- **In the UI harness:** the card's row, the vouchers' list, Make and what it made, Revoke.
- **A real client at a portal turned from agreeing to vouchers,** on the test APs, v0.339.0: it was still shown the button, and let on for pressing it; the manager refused each, and the AP took the client off again, seven times of seven. The agent's portal served each request with the settings its socket was opened with. It reads them as they are now, in v0.339.1.
- **Not proven yet: a real client typing a real code at a real AP.** It takes a voucher made on the live manager, by a person or through the adapter's new tools, which a session started before this release does not have.
