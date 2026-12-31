# 0464. In Home Assistant's sidebar, viewing only

- Status: Accepted (Griff, 2026-12-30: "we need an option to have it show in the side bar", after a tester missed **Show in sidebar**); **not seen inside Home Assistant's own pages yet** (see "Checked")
- Date: 2026-12-21
- Proposed by: Griff (the Home Assistant brief: "implement and test a Home Assistant ingress option on an isolated branch"). Built by Claude
- Builds on: 0461 (looked into, and the shape proposed), 0458 (the app), 0455 (the address the manager says)

## Context

0461 found that Home Assistant's sidebar (ingress) puts an app's pages on Home Assistant's own origin, beside every other app's and every custom card's. A script in any of them can reach into the manager's frame and act as whoever is signed in there. So a sidebar entry that *manages* is Home Assistant given admin access to the Wi-Fi, which the brief forbids. 0461 proposed the one shape that is safe: an entry that can only look. This builds it.

## Decision

**The manager gets a second listener that only shows.** `aeolus serve -viewing <addr> -viewing-from <addresses>` (`AEOLUS_VIEWING`, `AEOLUS_VIEWING_FROM`). It is off unless both are given, and the manager does not start with one and not the other: there is no default for who may ask.

- **Plain HTTP, and only for the addresses named.** Anyone else gets `403`. The Home Assistant app names the Supervisor, `172.30.32.2`, as Home Assistant's pages ask of an app.
- **Whoever asks is a viewer, and nobody is signed in.** Every request is the account `(viewing)`, shown as "Home Assistant": viewer of the whole Org, made for the asking and kept nowhere. No sign-in page, no cookie, no token. The name cannot be made an account (`400`).
- **Reads only.** Anything but `GET` and `HEAD` is `405`. The installer (`/install`), the AP routes (`/v1/ap/…`), sign-in (`/v1/session`), the terminal and `/mcp` are `404` there.
- **The same pages.** They are served addressed relative to where they are (`ui/app.js`, not `/ui/app.js`), so they work under Home Assistant's `/api/hassio_ingress/<token>/`, and may be framed by the site that serves them (`frame-ancestors 'self'`). The manager's own pages on 8443 are as they were: `frame-ancestors 'none'`.
- **They say so.** The top bar reads **Viewing** and **Open the manager**, a button that opens the manager's own pages in a new tab, at the address the manager says of itself (0455). The account menu holds the theme and no more. **New APs** says an AP is added in the manager, with the same button.

The app turns it on: `ingress: true`, port 8099, the title **Aeolus**, the icon `mdi:wifi`. The person turns **Show in sidebar** on themselves, as with every app.

## What it costs

- **Open Web UI opens the viewing pages, not the manager.** Home Assistant's page for an app shows one button. With `ingress: true` it opens the app's ingress pages, and the `webui` address is not offered at all (Home Assistant's frontend, `supervisor-app-info.ts`, read 2026-12-21: `_computeShowWebUI` is `!addon.ingress && addon.webui && running`). So the first thing a new person sees is an empty manager they cannot change, and the way in is the button in its top bar. One click more on the first day, every day.
- **Home Assistant's administrators see who is on the Wi-Fi with no Aeolus account.** That is what a viewer reads: clients, their names and addresses, alerts, the change log, settings (never a passphrase: those are sealed from every reader). `panel_admin` is left at its default, so only administrators get the entry, and Home Assistant refuses the others the pages (its core, `hassio/websocket_api.py`, read the same day).
- **Whatever shares Home Assistant's origin can read the same.** Another app's page or a custom card can read what the frame shows. It can read; it cannot change, sign in, or learn a passphrase. That is the whole of the trade, and it is why the listener's rights are the listener's and not a person's.
- **A listener more.** Port 8099 inside the app's container, published nowhere. It refuses the host and the other containers.
- **The app's rating by Home Assistant's count goes from 5 to 7** (ingress is +2), which is a gain.

## Checked

- **The manager's tests:** the listener is a viewer and no more; every `GET /v1/…` route in `api.go` answers the listener as it answers a real viewer account (81 routes compared); who may ask is told exactly; the page is relative, marked, and framed by its own site only; no page or stylesheet names anything from the top; the manager does not start with half of it set.
- **The app's check** (`deploy/homeassistant/check.sh`, 17 checks, podman, a made-up Supervisor): the port refuses the container's own address; on it everything is a viewer, nothing changes, the installer is not there, and the manager's own port still signs the admin in.
- **The pages in a frame, under a prefix:** a stand-in proxy on a PC, the demo's hotel. Every one of 126 requests stayed under the prefix; Overview and Clients drew with their data; no cookie, nothing stored. A stand-in, not Home Assistant.
- **On Home Assistant OS 18.4** (Supervisor 2026.12.4, a virtual machine): the app updated to this build, with a backup; Home Assistant gives it an ingress address and rates it 7. The port answers the Supervisor's own container as `(viewing)`, with the relative page and `X-Frame-Options: SAMEORIGIN`, and refuses the host and three other containers with `403`. `POST` is `405`; `/install`, the terminal and `/mcp` are `404`. The manager's own port still asks for a sign-in and still says `DENY`.
- **Again on 2026-12-30,** merged with v0.454.0: the update taken, **Show in sidebar** turned on over the Supervisor's API and Aeolus listed among the sidebar's entries, the port's gates as before.
- **Not run: the Supervisor's proxy itself, and the frame in Home Assistant's pages.** Both need a person signed in to Home Assistant: the Supervisor makes an ingress session only for a named Home Assistant user, and the test machine has none. Without a session the proxy answers `401`, which is all that was seen of it.
