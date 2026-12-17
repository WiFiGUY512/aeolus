# 0442. A site's own networks, and no profile

- Status: Accepted
- Date: 2026-12-13
- Proposed by: Griff, on 2026-12-13: "In profiles I feel like the networks can be added in there, and then applied at the folder level, but if we add a network at the folder level it should not add to the profile, but should remain as a customization at that folder. As it is it simply adds to the profiles, which makes the profile meaningless." Then: "there also needs to be an option for no profile so the location can be fully customized." Asked where an edit made on a site's page goes, he chose this site only.
- Refines: 0013, 0320, 0432

## Context

A network lived in a profile alone (0013). A site's Networks tab drew the networks of the profiles it uses, and anything done there changed a profile:

- Edit and the steering switches saved to the network's profile, for every site that uses it.
- Add a network put the new network into a profile the site uses, or made a new profile for it (0320).

So a change made for one site changed every site with that profile, and the profile stopped meaning anything. The only way to change one site was a variant profile below the first (0432), made on the Profiles side.

A site could not use no profile, so every network it had needed a profile, even one made for that site alone.

## Decision

### A site sets a network's fields too

- A site or an AP may set any field of a network, `network.<id>.<field>`, as a profile does (`x-aeolus-also` in the schema). Sites inherit them field by field down the tree, as all their fields.
- **Over its profile.** Where an AP takes a network from a profile, what its site, or a site above it, sets of that network replaces the profile's value. The profile is unchanged.
- **A profile's lock wins.** A field the profile locks keeps the profile's value, whatever a site sets.
- **A site's own network.** A network no profile of the AP has is the site's own where the site, or one above it, names its SSID. Its security and transport are set there too, as a profile's are; an AP whose network lacks one has its config held.
- **Set, but nowhere.** What a site sets of a network that is neither, such as one its profile no longer has, reaches no AP. It is kept, and applies again if a profile with that network comes back.
- **No profile.** A site may use no profile: `assign-services` with an empty list. Its APs then have only the networks of its own. The Uses row offers it beside "As …" and "Set here".

### On the site's page

- **Edit and the switches save at the site,** for it and the sites and APs below it. The preview says so: "This changes it at Sandbox alone, and the sites and APs below it; Profiles › Sandbox stays as it is."
- **A field the profile locks** is greyed out, "locked by Profiles › …".
- **Differs** says what is set at the site, or a site above it: "Set here: Hidden on · the rest as Profiles › Sandbox".
- **Use the profile's** takes away what the site sets of a profile's network, in one change.
- **Add a network** makes the site's own network, saved at the site; no profile is made or changed. A network for many sites is added on the profile's page.
- **Delete** shows on a site's own network, at the site that made it. A profile's network is deleted on the profile's page; at a site it is switched off with its Enabled field.

On the profile's page nothing changes: what is changed there is the profile's.

### What a site's own network has not

- **Per-user keys** are kept by a profile's network (0070). A site's own network gets none, and its card does not offer them.
- **Vouchers and the guests list** are kept by a profile's network (0371, 0372). A click-through portal works on a site's own network; vouchers cannot be made for one, and its card says so.
- **Importing an AP's own network** (0137) still puts it into a profile.

### Checks

- A site's node check (0029) leaves out what it sets of networks: those are a few fields over a profile's. Each AP's config check sees the network whole, as profile and site make it, and holds a config where it is not.
- Where a concentrator or a VNI is in use, the sites' tunnels are counted with the profiles'.

## Consequences

- A profile means what it says for every site, unless a site's page says otherwise, and the profile's page still says only the profile's.
- A site set up apart from the rest needs no profile of its own.
- Variant profiles (0432) still work. They suit a change several sites share; a site's own setting suits one site.
- A later change could let a site's own network keep keys and vouchers, import an AP's own network into a site, and list on a profile's page the sites that set its networks otherwise.
