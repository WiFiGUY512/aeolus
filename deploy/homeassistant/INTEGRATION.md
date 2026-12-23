# Aeolus in Home Assistant: the integration

The integration shows an Aeolus manager's access points, alerts and client
counts in Home Assistant, for dashboards and automations. It reads. It changes nothing
on the manager or the access points, and it takes an account that may
only view.

It is separate from the Aeolus app. The app *is* the manager, running on
Home Assistant OS. The integration watches a manager wherever it runs: the
app, a container, a Proxmox machine, another site. Either works without
the other.

## What you get

For the manager, one device:

| Entity | What it says |
| --- | --- |
| Needs attention | On while there is a critical alert or a warning. Its attributes list them in a few words each |
| Access points | How many access points the account can view |
| Access points down | How many of them have lost their line to the manager |
| Wi-Fi clients | How many clients are on now, over all access points. Its attributes say how many on each band, and how many have a weak signal. A number: it names nobody |
| Critical alerts, Warnings | The manager's own counts. Alerts of an access point in maintenance, and those someone took in hand, are left out, as on the manager's pages |
| Alert | An event, once for each new alert: its type is `critical`, `warning` or `info`, and it carries the access point's name and the alert's words. What automations wait for |

For each access point, a device under the manager:

| Entity | What it says |
| --- | --- |
| Connected | On while the access point holds its line to the manager. `down_since` says when it was lost |
| Needs attention | On while the manager has a critical alert or a warning for this access point |
| Settings applied | On while the access point runs the settings the manager holds for it |
| Settings | Ready, Held or Not assigned |
| Wi-Fi clients | How many clients are on this access point now |
| Firmware | The release the access point runs |
| Last seen | When it last called the manager. Off until you turn it on: it changes at every poll |

Home Assistant asks the manager every 30 seconds. While it cannot reach the
manager, every entity but **Alert** is *unavailable*: it does not say an
access point is down when what it lost is the manager. It then asks less
often, up to every 5 minutes, and every 30 seconds again once the manager
answers.

Not in this version: anything that changes the Wi-Fi.

## Presence: who is home

Off unless you turn it on. Which phone is on the Wi-Fi, and when, is
private, and is not Home Assistant's to have until you say so.

**Settings > Devices & services > Aeolus Wi-Fi Manager > Configure**, and turn on
**Track Wi-Fi clients**. Home Assistant then asks the manager, at each
poll, for the clients that are on now, and makes a tracker for each one
it sees:

- A tracker says *Home* while an access point has the client, and *Away*
  once it has gone unseen for 3 minutes (yours to change: a phone moving
  between access points, or asleep for a moment, is not gone).
- **A tracker starts disabled**, unless Home Assistant already knows the
  device from another integration (the phone's own app, say), in which
  case it joins that device. Turn on the ones you want under the
  integration's entities, and give them to a person under
  **Settings > People**.
- It says which access point, network and band the client is on, and its
  signal. Not what the client does, how much, or where it has been.
- A phone that uses a different private address on each network is one
  tracker per address it has shown. One that changes its address daily is
  no use for presence: set it to keep one address for your network.
- While Home Assistant cannot reach the manager, nobody is marked away.
- Turn it off, and every tracker is removed, and the manager is no longer
  asked.

It asks only for the clients on now: no history is fetched, of anyone.

## Before you add it

Make an account for Home Assistant in Aeolus, under **Admin**:

1. Add an account, for example `homeassistant`. Aeolus shows a temporary password once.
2. Give it the **viewer** role at the top of **Locations** and of **Services**. No other role.
3. Sign in to Aeolus once as that account, and set its password.

The integration refuses an account that can change anything. Home
Assistant then holds something that can only look, whatever happens to
Home Assistant.

## Adding it

**Settings > Devices & services > Add integration > Aeolus Wi-Fi Manager**.

1. **Address.** Where you open the manager's pages: `192.0.2.10`, or `wifi.example.com:8443`.
2. **Certificate.** The manager made its own certificate, so no authority vouches for it. Home Assistant shows the fingerprint of the certificate that address presents. Compare it with the manager's own word: the Aeolus app's **Log** says it at every start, and `aeolus fingerprint` says it on the manager's host. You can paste the manager's to have them compared for you. From then on Home Assistant talks only to a manager that shows that certificate.
3. **Account.** The view-only account and its password. The password is used once, to make a token of the account's own, and is not kept. The token is listed on the account's page in Aeolus, named "Home Assistant (read-only integration)".

Removing the integration revokes its token.

If the manager's certificate changes (a restore onto a new machine, a new
address), Home Assistant stops, says so, and asks you to sign in again
after comparing the new fingerprint. It never accepts a new certificate
by itself.

## Blueprints and examples

Two blueprints, in `blueprints/automation/aeolus/`. Import one with
**Settings > Automations & scenes > Blueprints > Import blueprint** and
its file's address; the repository's front page has a button for each.

- **An access point is down** (`access_point_down.yaml`): pick the
  access points, and how long one may be down before you hear of it (5
  minutes, so a restart or a firmware update says nothing). It tells you
  again when one you were told about is back. The manager being away
  says nothing.
- **A new alert** (`new_alert.yaml`): once for each new alert of the
  severities you pick.

Each makes a notification in Home Assistant unless you put your own
action in, such as your phone's.

`examples/automations.yaml` is the same two written out in full, and
`examples/dashboard.yaml` a Wi-Fi view. Both use the entity names of the
demo's hotel: put your own in.

## For developers

The tests need `pytest-homeassistant-custom-component`:

```sh
cd deploy/homeassistant && python -m pytest
```

They run the config flow, the entities, presence, the two blueprints and
the examples in Home Assistant's own test harness, against a made-up manager that answers with
what a real one said (`tests/fixtures`, recorded from the demo of
`cmd/demo`). Three more run only where they are told of a real manager,
and say how in their first lines: `tests/live_check.py` takes the
integration's client through one; `tests/test_live.py` has Home
Assistant's core add the integration to it, and remove it;
`tests/test_live_ap.py` does the same where the manager has a real
access point with a client on it, and can watch that access point go
down and come back.
