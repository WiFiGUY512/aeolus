# 0369. Alerts: by mail, by kind, and in hand

- Status: Accepted (Griff, 2026-11-14: "build 1, 2, 3, 6", of the gaps a comparison with Arista's CloudVision ranked; 3 is alert handling: email, routing by kind, acknowledgement)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0101 (sending alerts), 0109 (the alert log), 0218 (an AP in maintenance), 0168 (who sets where the manager signs in)

## Context

- **Alerts go to an ntfy topic and one webhook a node, with one line for how severe** (0101). Mail was "left for later", with a webhook to a mail gateway until then.
- **Mail is what every small site already has.** Its own mail server keeps an alert off any cloud.
- **A site cannot silence one noisy kind,** or send the security alerts to other people than the rest.
- **The only way to quiet an alert is maintenance** (0218), which quiets a whole AP. A person who has seen an alert and is dealing with it cannot say so, and it goes on counting as needing attention.

## Decision

### Mail

- **`notify.email`, addresses, beside the ntfy topic and the webhook:** inherited as they are, and filtered by the same least severity.
- **`system.mail.*` is the server it goes through:** host, port (587 unless set), security, user, password, and the address mail is from.
  - **`starttls` unless set:** the line begins in the clear and is made secure before anything is said. A server that offers no STARTTLS is told nothing, and the send fails.
  - **`tls`:** secure from the first byte. **`none`:** in the clear, for a relay on the site's own network; no one is signed in over such a line, so the password is never said in the clear.
  - **The password is sealed** (0027). The settings are the manager's own, and only an admin sets them (0168): whoever sets where could send the password set above it anywhere.
- **One message an alert, to all its addresses:** what is wrong in the subject, as an ntfy push is titled; in the body, the alert in full, its AP, how severe, its kind, and since when.
- **A send that fails is logged, not retried,** as the others are (0101). Errors name the server by its host, never what it was signed in with.

### By kind

- **Every kind of alert is in one table,** with the group it is of: the AP itself, its radios, its clients, the wire, and security. `GET /v1/alerts/kinds` lists them. A test holds every alert the package raises to the table.
- **`notify.mute`: kinds a node sends none of.** They are still listed and kept. A kind there is none of is refused when it is named.
- **A group may go somewhere of its own:** `notify.<group>.email`, `.ntfy`, `.webhook`, in place of where the rest go; or, `notify.<group>.off`, nowhere. With nothing set for a group, its alerts go where the rest do.
- **Five groups, not rules.** A rule a kind, with its own receivers, is the larger systems' model. Five groups with three places each is a form anyone can fill in, and says what sites ask for: security to the people who deal with it, the noisy group off.

### In hand

- **A person says they have an alert in hand:** `POST /v1/alerts/ack`, with a note if they like. It takes the actions right where the alert is.
- **The alert stays listed and kept,** greyed, with who and when and the note. It comes after those no one has in hand, and is counted apart.
- **It is not sent.** One sent before it was taken in hand still says when it ends, so whoever had it is not left waiting.
- **The word lasts as long as the alert.** One that ends and comes back is a new one, and needs attention again.
- **It is kept on the alert's row in the alert log** (0109), so the history says who had it and when after it has ended. So an alert can be taken in hand once it is in the log: from when it has lasted two minutes.
- **Taken back, it is an alert like any other again,** and is sent if it was not.

### A test

- **`POST /v1/notify/test`, and Send a test on a folder's Alerts:** a test alert to the folder's webhook, its ntfy topic and its addresses, each tried by itself, each said to have gone or why not. Nothing of where they go is said back.

## Consequences

- **A site with a mail server needs nothing else** to be told at night.
- **Nothing changes for a site that sets none of this:** its alerts go where they went.
- **The store is at schema 44,** for the three columns on the alert log. A manager older than this one will not open it.
- **A test alert is of no kind in the table,** so no group or mute applies to it: it tries the node's own places.
- **Not here:**
  - a send tried again, or one that began and ended while the manager was down (0101's open ends);
  - SNMP traps and syslog of alerts;
  - a severity of a site's own for a kind;
  - an alert on the share of clients with a fault (0368);
  - reports by mail on a schedule.

## Checked

- **The alerts' tests:** the table of kinds; an alert going by its kind (muted, its group off, its group's own place, the rest); one in hand not sent, sent once that is taken back, and its end said where it was sent before; mail through a mail server of the test's (each address, the subject one line whatever it holds, nothing said in the clear to a server that was to be reached by STARTTLS, errors that name the host alone).
- **The API's tests:** a node's places read from its folders' settings; a kind there is none of refused; the mail server an admin's to set; a test to each place; an alert taken in hand, listed last, counted apart, kept in its history, taken back, and not carried over to the alert that comes after it.
- **The store's tests** pass with the new step, a store from before it brought up among them.
- **In the UI harness:** In hand… with a note, the alert greyed and counted apart, Take back; Send a test where nowhere is set; an alert's kind under what it says; and the three sections of the settings.
- **Not proven yet: mail through a real server.** The lab has none set; a test from a folder's Alerts tries one as soon as it has.
