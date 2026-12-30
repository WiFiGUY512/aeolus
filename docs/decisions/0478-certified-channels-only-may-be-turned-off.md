# 0478. Certified channels only may be turned off, on one AP

- Status: Accepted (Griff, 2026-12-30: "is there a 'testing' country that will allow any capable channel?", "with warnings of course")
- Date: 2026-12-30
- Proposed by: Griff. Written up by Claude
- Refines: 0302 (a model held to its grant), 0477 (a channel a model may not use is skipped)
- Refined by: 0479 (an AP template may turn it off too)

## Context

- **Aeolus holds a model to its FCC grant wherever it is.** The table goes by the AP's board, not its country. A model may be approved for more elsewhere, and an approval can be tested past in a shielded box or under an experimental license.
- **No country code means "test".** The world domain, 00, is stricter than most: it mostly listens. A false country would also change power limits and radar rules, so it is no way to do this.
- **The country isn't what stops it.** The US rules in the driver allow channel 144. Only Aeolus's own check holds a W-118 off it.

## Decision

- **`radio.5g.certified`, on unless turned off: "Certified channels only".** Off, the config check and the page hold the 5 GHz radio to what it reports, not to its model's grant, in channels and widths.
- **On one AP at a time.** A site or an AP template can't set it, so it's never inherited, and an AP adopted later never has it by accident.
- **The page offers it only on an AP whose model has a limit its radio passes,** beside Channel compatibility.
- **It warns twice:** in the review before it's applied, and on the AP's page for as long as it's off. It names what the approval leaves out, and says that using it may be illegal and is on the person.
- **Nothing else moves:** the country, the power limits and radar detection stay the driver's. A width or channel the radio or the country doesn't allow still isn't used.
- **It's the manager's own:** the AP is sent the channels and width that follow, not the choice.

## Consequences

- **A W-118 can use 144, and a C-360 160 MHz on 5 GHz,** for a person who turns this off on that AP.
- **Who did it and when is in the change log,** as with every setting.
- **Approvals by country are still to come,** if a grant from outside the US is read: the table would go by board and country, and no switch would be needed there.
