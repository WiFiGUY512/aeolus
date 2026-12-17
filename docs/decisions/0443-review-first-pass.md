# 0443. The outside review's first pass

- Status: Accepted
- Date: 2026-12-13
- Proposed by: an outside review of the v0.416.0 UI (findings 01 to 07), and Griff's decisions on it, 2026-12-13: fix 01 to 06 in a first pass, preserve 0442, and defer 07's visual redesign ("Preserve cards for now. We will evaluate a selectable table view separately").
- Refines: 0013, 0185, 0203, 0392, 0442

## Context

The review found seven things:

1. A preview could answer late, after the form had changed, and be shown or applied as if it were of the form.
2. Six action buttons could stay disabled after a failure: the event's button was read after an await, when the event has none.
3. Find said nothing when it found nothing. Leaving a page dropped unsaved changes without asking.
4. A Networks tab silently left out a profile it could not read. A site network could then look like the site's own, and a new network's ID, made only from what the page drew, could fall on an existing network and become its override.
5. Where a change is saved was said only once editing began.
6. Find jumped to the first match it had, and Journey's "Now on" disagreed with the site's client list.
7. The UI's look as a whole.

## Decision

### Previews (01)

- `ask()` gives a preview only while its own "Checking…" is still in the box. A second Save, Undo, Cancel, a change of the draft, or an edit of the form takes it away; a late answer, success or error, is then dropped.
- A form given to `ask()` takes the box away on any edit outside it. A shown preview goes as soon as the form changes, before another is asked.

### Buttons (02)

- Each of the six keeps its button before the await, and enables it again on failure: Back up now, the certificate's actions, a change's actions, In hand, Take back (with its error beside it), and Reconnect.

### Find and leaving (03, 06)

- **Find** is a combobox with a list. Results are grouped (APs, Sites, Clients, up to 8 each). Each shows its path and what identifies it: an AP's or site's ID; a client's MAC, last AP and when.
- The arrow keys move through the list, Enter opens the one picked, and Escape closes the list.
- **Enter with nothing picked** goes to the match only where there is exactly one exact match and the client search did not fail. Otherwise the list says why: nothing found, or clients could not be searched. The page is not redrawn.
- **Leaving** asks only where something is unsaved: a page save's draft, or a changed field inside an open form. The question is a dialog, "Changes not saved"; Stay is the default, and Escape and the backdrop also mean Stay.
  - Links, Find and Sign out ask.
  - Browser Back and Forward ask: each history entry is numbered, so the move is undone while it asks and redone on Discard.
  - Reloading or closing the page asks with the browser's own prompt.

### A profile not read (04)

- A Networks tab that cannot read a profile it uses says so in an alert, with each profile's name and why, and Retry. Retry asks first if something is unsaved.
- What was read is shown, and what is shown can still be changed.
- What rests on knowing every network there waits, saying why:
  - Add a network;
  - deleting a site's own network;
  - importing an AP's own network.
- A network that looks the site's own while a profile is unread is marked "unsure", and cannot be edited or deleted until the profile is read.

### A new network's ID (04)

- A set that makes a network says so: `network`, the new network's ID. It sets only that network's fields.
- The manager refuses it, 409, where a field of that ID is already set somewhere it would be laid together with the new one:
  - for a site's or an AP's own network: in any profile, or at a site or AP above, at or below it;
  - for a profile's network: in a profile above, at or below it, or at any site or AP.
- Two sites apart, or two profiles apart, may each still make one of an ID.
- The check is the commit check's, so a preview and the change itself both hold to it. A log from before it replays as it was.
- The page offers the ID made from the SSID. Where the manager refuses it, the page tries the next (`pond`, then `pond-2`), at most 20 times.
- An import says so too, so an imported network never becomes a site's network's profile.

### Where a change goes (05)

- A site's or an AP's Networks tab says, above its networks and before any editing: "Changes made here are saved at Sandbox, for it and the sites and APs below it. The profiles stay as they are." An AP's says "for this AP alone".
- A profile's page says "Changes made here are saved in Profiles › Sandbox, for every site that uses it."
- 0442's per-card wording in the preview stays as it is.

### One "now" for a client (06)

- Journey's "Now on" is what the site's client list says (`onNow`, 0185, 0392): read from the latest reports and minutes of the APs the client was on in the last hour, and its last AP.
- It no longer comes from whether its last session ended less than 15 minutes ago.
- Where no AP has the client on now, it says "Last seen … on …, no AP has it on now". An AP not heard from lately has no client on now.

### Deferred (07)

- The look of the UI is left as it is: cards stay.
- A selectable table view is to be weighed on its own.

## Consequences

- An API client that makes networks should send `network`, and try another ID on 409. A set without it is taken as before: it can still set any network's fields, as a site's setting of a profile's network must.
- Journey reads the config of up to six APs each time it is drawn.
- Things that redraw a page other than navigation still redraw over a draft, such as a theme change or another tab's sign-out.
