# 0453. Compare overrides in the network card header

Accepted 2026-12-15. Updates [0432](0432-a-place-offers-sets-and-a-network-says-where-it-differs.md) and [0442](0442-a-sites-own-networks.md).

## What the count means

The previous Differs row repeated whole lists of settings on each network card. Griff asked for a compact header count and an expandable comparison of inherited and overridden values.

One override on a network card means one profile or location supplying its own settings for that network. A profile setting three fields for five sites counts once. A site supplying another setting counts separately. This is a count of sources on this card. The page's Overrides menu still counts individual settings in its tree.

The button starts collapsed. A card without overrides has no button. Expanding shows one table per source and keeps the profile link and the sites that use it. A value explicitly set to the same value as its parent still appears because it will stay fixed if the parent changes. The table describes saved settings. Opening it leaves any draft alone.

## How the comparison works

The manager resolves the value beneath each network setting at the node that set it, including an older copy saved when inheritance was broken. It checks permission to view that source and masks secrets on both sides. For a site's setting, a value from a site above takes precedence over the selected profile. When nothing above sets it, the card can use the profile it already read. A locked profile setting still wins.

The table says **Not set** when no inherited setting exists, **Unavailable** for a restricted value and **Hidden** for a secret. It compares configured values. A device default can still apply where a setting is absent.

The card reuses the existing profile reads for this tab. The browser creates tables only on first expansion. Toggling sends no requests and changes no settings.

## Checks

- A child profile sets a tunnel, type and VNI. Its parent card shows one override and the three comparisons. Add a second child and verify two separate tables.
- With a profile VNI of 10, a site setting 20 and a nested site setting 30, the nested site compares 20 with 30. Test a hidden ancestor, a masked passphrase, a false boolean, a saved baseline and a network with no overrides.
- Check Enter and Space, focus, independent cards, the profile link and an unsaved edit. Inspect both looks and a 390 px phone.
