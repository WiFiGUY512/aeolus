# 0424. A change that breaks a folder's rules is not saved

- Status: Accepted (Griff, 2026-11-30, about 20:20 CST: "I was allowed to create an SSID with no vlan or vxlan, services rejected it but it allowed on the network page")
- Date: 2026-11-30
- Proposed by: Griff. Written up by Claude
- Refines: 0026 (preview runs every check), 0179 (a test network), 0422 (a network's form)

## Context

- **Change 1219 made a network with a VLAN transport and no VLAN.** It was a test network, so it was off, made from Add a network.
  - The Services folder's page said at once that it broke the folder's rules. That page checks the folder's own resolved settings, every network in it, against the schema.
  - Change 1220 gave it VLAN 10 a minute later.
- **Two gaps let it through:**
  - **The form** asked a VXLAN transport for its tunnel and VNI, but asked a VLAN transport for nothing.
  - **Review** ran each AP's check, and only that. An AP's check sees only what the AP runs. A test network switched off, or a folder no location takes, is on no AP. So nothing in Review stopped it.

## Decision

- **The form asks a VLAN transport for its VLAN** (primary and fallback), as it asks a VXLAN one for its tunnel. A network with no way to travel at all is asked to pick one.
- **Review also checks each folder the change sets, and the folders below it,** by that folder's own rules, the same check its page shows.
  - A preview answers `rules`: each folder the change newly breaks, with what breaks.
  - Review lists them under "This would break what these folders need, so it cannot be saved as it is", and Apply stays off, as it does for a config Aeolus would hold.
  - **Only what the change brings is said.** A folder broken already does not hold back an unrelated change that leaves it as it was.
  - APs are left to their own check, as before.
- **Commit is unchanged.** Every change in the UI goes through Review. A change sent straight to the API, or by `make_change`, is saved as before; `preview_change` says the same `rules`.

## Consequences

- **A network can no longer be saved without its VLAN or tunnel** from the UI, test network or not.
- **A change at a folder that breaks a folder inside it is caught too.** Unsetting a VLAN in Sandbox names Sandbox and Lobby off, its folder inside.

## Checked

- **`TestPreviewRules`:**
  - A test network with a VLAN transport and no VLAN gives `rules` for its folder, naming the network.
  - With its VLAN, none.
  - A change to a folder already broken by another network gives none.
- **UI harness:**
  - Add a network with no VLAN: Review says "Give the primary its VLAN: a VLAN transport needs one."
  - On Services › Sandbox, Follow Example on Aeolus Guest's Primary VLAN: Review lists Sandbox and Lobby off under the new heading, and Apply is off.
