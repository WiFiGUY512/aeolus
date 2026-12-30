# 0479. An AP template may turn Certified channels only off

- Status: Accepted (Griff, 2026-12-30)
- Date: 2026-12-30
- Proposed by: Griff: "can we put the certified channels only on/off into the profile as well for a c250? that way any one that gets adopted gets that moniker?", then "template I guess". Written up by Claude
- Refines: 0085 (what a template may set), 0478 (certified channels only may be turned off, on one AP)

## Context

- **0478 let it be turned off on one AP at a time.** Someone who runs many of one model where it's approved for more would set it on each, and on each new one.
- **What a model is certified for goes by the model,** and so does an AP template (0085). An adopted AP takes its model's template by itself.

## Decision

- **An AP template may set `radio.5g.certified`.** Its APs take it, those adopted later too. An AP's own setting still comes first, so one AP can be kept to its approval.
- **A site still can't set it:** it holds APs of every model.
- **The template warns as an AP does:** in the review, when a file that turns it off is imported, and on its page for as long as it's off. It says that APs adopted later are included. Each AP that takes it shows its own warning too (0478).

## Consequences

- **An AP may be past its certification from the moment it's adopted,** with nobody having opened its page. That is what was asked for, and why the template's warning names later APs.
- **No template Aeolus ships turns it off.**
