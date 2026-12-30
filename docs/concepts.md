# How Aeolus holds a network

## Two trees

Everything is set in two trees under the **Org**:

- **Sites: where the APs are.** A site can be a campus, a building or a floor, and holds sites of its own to any depth, with the APs in them. A site sets radio settings (bands, channels, power) and system settings (time zone, updates), and says which profiles it uses.
- **Profiles: what the APs offer.** Networks (an SSID with its security, VLAN or tunnel, and roaming), in profiles of their own, nested the same way.

An AP serves the networks of the profiles its site uses, plus networks defined at its site or inherited from sites above it. **No profile** lets a site use site networks alone. Add a network under **Profiles** to share it or under **Sites** to keep it on one branch.

In the API and the change log the two trees keep their first names, `locations` and `services`, and a site or a profile is a folder there (`add-folder`, `remove-folder`).

## Settings inherit, field by field

A setting made on a site or a profile holds for everything below it, field by field. A site or AP below can set a field differently, an override, and keep every other field as inherited. Each value shows where it comes from: set here, inherited from above, locked, or Aeolus's default.

- **Lock** a field, and nothing below may set it otherwise.
- **Break Hierarchy** starts a branch of its own: from there down, nothing is inherited from above it.

## Every change is logged

Each change is one entry in the change log, with who made it and when, and a note where it helps. Before a change that reaches APs, **Review** shows which APs it touches and what each will run.

## What happens on an AP

1. The manager gives each AP its config: what its site and profiles resolve to.
2. The agent renders that as OpenWrt config and has the manager check the result.
3. The agent applies it, with an automatic revert if the AP loses the manager.
4. It reports what it runs.

If the manager is away, the AP keeps running what it has. New APs wait in **New APs** until someone adopts them into a site.

## An AP as the internet gateway

An AP can also be the network's way to the internet. It stays an AP: its radios and networks do not change. How it reaches the internet is a **Gateway profile**, made once and put on one of its ports or its modem; other ports can back it up. It gains an **Internet** tab with its connections in the order they are used, such as fiber first and Starlink as the backup. When the one in use stops reaching the internet it moves to the next by itself, whether or not the manager is up, and goes back once the better one has worked for a while.

Your own router keeps giving out addresses and running your networks. The gateway only carries what goes to the internet, so your router is pointed at it.

## Releases

The manager runs one channel, **stable** or **testing**. The APs take their agent from the manager. See [install.md](install.md#updates).
