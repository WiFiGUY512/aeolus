# 0360. Settings no AP applies are not offered

- Status: Accepted (Griff, 2026-11-13: "go ahead with Y1, Y3, Y5 and Y11", of the consolidation inventory's list; this is Y1)
- Date: 2026-11-13
- Proposed by: Claude, from the consolidation inventory (docs/consolidation.md)
- Refines: 0013 (locations and services), 0027 (the field schema), 0039 (the render check), 0048 (fields offered from the schema)

## Context

- **Seven settings could be set and did nothing.** The schema has had them since its first days, for parts that were to come, and the forms offered them as they offer every field (0048):
  - an AP's management: `system.management.vlan`, `addressing`, `address`, `gateway` and `dns`;
  - a network's limits: `network.*.rate_limit.down_kbps` and `up_kbps`.
- **No AP acts on any of them.** The agent's renderer reads none; the render check lists each as not checked (0039). An AP is managed where its uplink puts it, and a network's clients are not limited.
- **The page said otherwise.** A change of a management setting was previewed with "Applying reloads each AP's network", which it did not.
- **Two more on the inventory's list were not as it said,** and are left as they are:
  - **A port's LACP mode and its bond** are not offered already, unless set, and the config check refuses them where they are.
  - **A port's `uplink`** is bound up with the kinds of AP and their ports (0092), which is being worked on.

## Decision

- **The schema marks a field no AP applies yet:** `x-aeolus-unbuilt`, true, and its description says so. The seven above are marked.
- **A marked field is not offered.** A form built from the schema leaves it out, in the folder's settings, a template's, and a network's alike.
- **Where one already has a value, it is shown,** with "no AP applies this yet" beside it, so that a person sees it and can take it away. A network's limits, where set, say the same.
- **The API takes them as before.** A value set before today, or by a script, stays valid: nothing is refused, no change log needs mending, and no AP's config is held. The schema's own description tells a tool it is not applied.
- **The false warning goes.**
- **A field's own description beside a reference is given with it.** The gateway is one of several fields the schema defines by reference to a shared form, with a description of their own beside it. The manager gave out the shared form alone, so such a description, and the mark, were lost. It gives both now: the forms gain a hover text for the syslog host, the RADIUS servers, a port's bond and a few more.

## Consequences

- **A person is not led to set what does nothing.**
- **Building one of them later is: make the agent apply it, have the render check check it, and take off its mark.** A test holds the three together: a field marked is one the render check says is not applied yet, by this record's number, and the other way round. While the mark is there, the test fails if the check starts covering the field, and the forms offer the field again when the mark goes.
- **Nothing was removed from the schema,** so nothing kept anywhere stops being valid. Removing them outright would have needed every kept value found and unset first, in every manager there is.
