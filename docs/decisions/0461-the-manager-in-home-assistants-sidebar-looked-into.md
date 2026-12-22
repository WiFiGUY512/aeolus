# 0461. The manager in Home Assistant's sidebar, and the APs as its Bluetooth radios: looked into

- Status: Proposed. Looked into only: nothing here is built, and nothing was tried on a Home Assistant
- Date: 2026-12-20
- Proposed by: Griff (the Home Assistant brief: "explore" a sidebar entry by ingress, and the Bluetooth proxy of 0156). Written up by Claude
- Builds on: 0458 (the app, opened by **Open Web UI** on its own port), 0460 (the read-only integration), 0156 (an AP's Bluetooth radio, lent)

## Context

Two things a Home Assistant user will ask for on the first day:

- **"Why is it not in my sidebar?"** Home Assistant shows an app's pages inside its own, through the Supervisor: *ingress*. The app of 0458 does not use it. Its pages open in a tab of their own, on port 8443, with the manager's own certificate and sign-in.
- **"Can my access points be Bluetooth proxies?"** Home Assistant users buy and flash ESP32 boards for that. An AP that has a Bluetooth radio already does it (0156).

Home Assistant's developer pages on ingress and on Bluetooth were read on 2026-12-20, and the manager's code beside them.

## What ingress asks, and what the manager does today

| Ingress (Home Assistant's pages) | The manager today |
|---|---|
| The Supervisor connects to the app over HTTP, from `172.30.32.2`; the app is to refuse every other source. HTTPS to the app is not described | HTTPS only, one listener, port 8443, for everyone |
| The pages are shown in a frame inside Home Assistant's own | Every answer says `frame-ancestors 'none'` and `X-Frame-Options: DENY`: a browser refuses to frame it |
| The browser's address is `/api/hassio_ingress/<token>/…`. Nothing is rewritten: "Use relative URLs everywhere". The prefix is in `X-Forwarded-Prefix` (new in Home Assistant 2026.12; the older `X-Ingress-Path` goes in 2027.12) | `index.html` names `/ui/…` four times; the pages ask for `/v1/…` and `/healthz` from the top. All requests go through two functions in `api.js`, and the pages route by `#`, which a prefix leaves alone |
| Home Assistant has signed the person in. The app is told who: `X-Remote-User-Id`, `-Name`, `-Display-Name`, "not guaranteed". **No header says whether they are an administrator.** `panel_admin` (the default) shows the sidebar entry to administrators only | Its own accounts, roles and sign-in. A session is a cookie: `Path=/`, `Secure`, `SameSite=Strict` |
| WebSockets and streamed answers pass | The pages use neither |

So ingress is not a setting to turn on. Four things in the manager would change: a second, plain listener; the frame headers; every address the pages use; and the cookie.

## The finding that decides it: one origin for every app

Under ingress the manager's pages are served **from Home Assistant's own origin**. So are the pages of every other app with a sidebar entry, and every custom card and panel the user has installed. To a browser they are one site:

- **A script in any of them can reach into the manager's frame,** read what it shows and act as the person signed in there. A cookie's `Path` does not stop that; the browser's same-origin rule is the only wall, and under ingress the wall is not between them.
- **The cookie would have to lose what protects it.** Most Home Assistants are reached as `http://homeassistant.local:8123`: a `Secure` cookie is not kept there. `Path=/` would hand the manager's session to Home Assistant and to every app.
- **Home Assistant would be signing people in to the manager.** Whoever can open the sidebar entry is whoever Home Assistant says. The manager cannot ask it whether they are an administrator.

That is the "general admin access" the brief says Home Assistant is not to have. A manager's admin session holds every network's passphrase to set, and every AP to reflash.

## Proposal

- **Open Web UI stays the way to manage.** Its own origin, its own certificate, its own accounts. Nothing here changes it.
- **If a sidebar entry is wanted, it is one that can only look.** Built later, as its own decision, in this shape:
  - The manager gets a second listener, off unless the app asks for it (`AEOLUS_INGRESS=…`), plain HTTP, that answers the Supervisor's address and no other.
  - **Everything that arrives on it is a viewer,** whatever account exists: reads only, no sign-in page, no session cookie at all. The rights are the listener's, so no script on Home Assistant's origin can gain more by anything it does there.
  - The pages on it are the same pages, addressed relative to where they are served, framed by Home Assistant only (`frame-ancestors 'self'`), with a line that says "Viewing. Open Aeolus to change things" and the link.
  - What a viewer may see is still a lot (who is on the Wi-Fi). `panel_admin` stays on, and the app's page says what the sidebar shows and to whom.
- **Not before the stabilization period ends,** and not in the first public version. It changes the manager's program in four places; the first version changes it in none. It would also raise the app's rating by Home Assistant's count (ingress is +2).
- **Until then the answer to "why is it not in my sidebar" is one line in the app's page:** managing Wi-Fi is done on a page that only you can sign in to. A dashboard card from the integration (0460) with a link to the manager is the sidebar entry for now.

## Bluetooth: built already, and not yet easy

0156 is built and was tried live in October: an AP set `system.ble_proxy` is an ESPHome Bluetooth proxy on port 6053, added in Home Assistant under **ESPHome** by its address. Nothing in the app or the integration is needed for it. What stands between it and "it just appears":

- **Home Assistant does not find it.** 0156 left that undone: the AP does not announce `_esphomelib._tcp` by mDNS. With it, Home Assistant offers each lent AP by itself. That is agent work, and needs a bench AP.
- **The port asks no password and is not encrypted** (0156: the ciphers are not in ucode). Home Assistant takes it so; the app's page has to say who can reach it.
- **It has been tried on one model,** the Arista C-360, whose radio is an nRF52833 on a serial port. Any AP with a controller the kernel has as `hci0`, and BlueZ's tools installed, should do the same: not tried.
- **It listens and scans; it makes no connections.** Sensors and beacons, not locks.
- **Home Assistant's own way for a custom integration to hand it advertisements** (a scanner registered with `bluetooth.async_register_scanner`) was read too. It would need the manager to carry every advertisement from every AP to Home Assistant, a stream the manager does not have and should not: 0156's path goes from the AP to Home Assistant directly, and works with the manager down. Not proposed.
- **The integration can say which APs are lent,** once `/v1/aps` or a read beside it carries the AP's `ble` state for a viewer: a row in its sensor table. Not built.

## Not shown

- Nothing here was run. Whether the Supervisor will connect to an app over HTTPS was read, not tried.
- 0156 has not been tried from the test Home Assistant of this work, or over days.
