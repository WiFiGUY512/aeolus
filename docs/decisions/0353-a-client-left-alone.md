# 0353. A client left alone

- Status: Accepted (Griff, 2026-11-13: "do all of these", of a per-client "leave alone" setting)
- Date: 2026-11-13
- Proposed by: Griff. Written up by Claude
- Refines: 0319 (where a client belongs), 0321 (the nearest AP), 0138 (steering a network at a time), 0289 (sticky), 0299 (community sharing), 0300 (keep on 6 GHz)

## Context

- **Steering has many ways to move a client:**
  - band steering's suggest, and its hold off 2.4 GHz (0138);
  - sticky (0289);
  - community sharing's reach to other APs (0299);
  - keep on 6 GHz (0300);
  - a rule of where it belongs, or of the nearest AP (0319, 0321).

  A network turns each on or off for all its clients.
- **Some clients do worse for being moved,** and a person knows which ones. Examples:
  - The ESP gate opener does not move by a kick (2026-11-05).
  - A device whose driver mishandles 802.11v.
  - Something a person is testing.

  Pinning one to an AP (0319) still moves it to that AP, and band steering still asks it up.
- **Griff (2026-11-13):** a per-client switch to leave it alone.

## Decision

- **`homes.<mac>.alone`, a boolean in the client's rule** (0319), set at a folder or the Org like the rest of it. Set, no steering asks anything of that client, on any network:
  - band steering neither asks it up nor holds it off 2.4 GHz;
  - keep on 6 GHz bars it from no band, and a client kept when it is set is let go at the next look;
  - neither sticky, community sharing, nor its own rule moves it;
  - it is not asked what it hears (802.11k) for sticky's sake.
  - It roams by its own lights.
- **Alone is the whole rule.** With it set, `aps`, `nearest`, `bands` and `hold` are not used. The renderer writes the steering daemon's entry as `list home '<mac> alone'` and nothing else; the manager's check holds it so.
- **The client's Steering form has "Leave alone"** beside Off, Nearest AP and Pin. It takes the rest of the rule away in the same change. Off takes alone away too. The client's chip says "left alone".
- **The sticky list (0340) shows such a client as "Left alone",** green, as asked: no steering would help it, as a person said so. The pin-moved warning does not look at it.
- Setting it takes the clients right, as the rest of a client's rule does.

## Consequences

- **What the person picked is all that moves it:** its own roaming, and an AP or radio going away.
- **An agent from before this renders no alone entry.** Where a rule reaches it, the check refuses its config until its agent is the manager's own, a minute later, as 0319 had it.
- **Checked:**
  - agent/test/steer.uc: a client left alone, beside another that is not, on 2.4 GHz near, probing on 2.4 GHz, on 6 GHz with keep on, and weak on a sticky network. The other is asked up, held, kept and moved; the one left alone is asked nothing.
  - The renderer's steering case writes an alone entry over a rule that also names APs, and rendercheck refuses one missing, or rendered as its other fields.
  - sticky_test.go: a listed client left alone is shown so.
