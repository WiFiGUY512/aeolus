# 0444. The outside review's second pass

- Status: Accepted
- Date: 2026-12-13
- Proposed by: the second outside review (R2, of 0443), and Griff's decisions on it, 2026-12-13: fix the three confirmed bugs, the Journey wording and the harness's version, and make the five inexpensive improvements; keep healthy sites quiet; never let missing information look like a confirmed zero; preserve every permission and inheritance protection; fleet-scale reading is its own proposal (0445).
- Refines: 0185, 0333, 0392, 0428, 0442, 0443

## Context

R2 ran fifteen checks. Eight passed:

- the six API checks of 0442 and 0443 (site scope, AP scope, restore, collision, sibling, the nested campus);
- stale previews kept out;
- the six buttons that can be tried again.

Seven failed, all reproduced here first. They are three bugs:

1. **Find.**
   - A result picked for earlier words was opened for later ones.
   - A client search answering after Escape, or after leaving the box, opened the list again.
2. **Drafts.**
   - Choosing a theme redrew the page over a draft.
   - While the next page was being read, the old one stayed live: what was changed on it was dropped without a word.
3. **Coverage.**
   - A config that could not be read counted as an AP with no clients. A site whose reads failed said "No Wi-Fi client is on here now".
   - Journey said "no AP has it on now" when it could not know.

It also found:

- the harness said it was v0.341.0;
- network cards overflowed at common widths;
- the tree lost the selected row in a large Org, and did not keep a branch the person opened;
- Adopt was a menu item labelled Move;
- Add a network sat below every card.

Two of R2's suggestions are not taken:

- **Going back to the previous route on a failed load.** The address would no longer say what is shown.
- **A coverage note on every page.** Healthy sites would no longer be quiet.

## Decision

### Find

- A pick belongs to the words it was made for. Typing clears it, and the list shown is the list for the words in the box. Enter opens the pick only if it was made for those words; otherwise it searches them.
- Escape, leaving the box, and new words all cancel the client search under way. A late answer is dropped and never opens the list.
- While the clients are asked for, the list says so ("Looking for …").

### Drafts

- **A page being left is inert** from the moment its replacement is asked for. It is dimmed, marked busy, and topped by "Opening…". Nothing on it can be changed, so nothing typed there is lost.
- If the next page cannot be read, the error is shown at its address with Retry. The page before is not restored.
- **A quiet redraw does not draw over work.** That covers refreshes, and a change made elsewhere. It skips when, since it began reading:
  - a draft has been started on the page, or
  - something has been typed into a field still being edited.
  It tries again later.
- **A redraw the page asks for itself asks first over a draft.** Examples: a band picked, Retry, Cancel. The question is Stay or Discard. A change just applied is no longer a draft.
- **The theme** is applied by CSS at once. The page is redrawn for it only when it holds no draft and no open form. Until then, charts keep their old colours.

### Missing is not zero

- Every read of an AP's config says whether it failed. A page that leaves out an AP it could not read says so, once, at its top:
  - "*N* of the *M* APs this page reads could not be read just now: this page leaves them out, so a count may be short and an empty list may not be empty."
  - It has Retry.
  - Nothing is shown when every read succeeded.
- **The client list** says it in its own words:
  - which APs are not heard from, and which could not be read;
  - when none could: "Who is on here now is not known";
  - when some could: "No Wi-Fi client is on the APs here that could be read; of the rest, who is on is not known."
  It never says "No Wi-Fi client is on here now" unless every AP was read and heard from.
- **Journey** says "on now not known: an AP it was on could not be read just now", or names the AP that has not reported. It says "no AP has it on now" only when that is known.

### The harness's version

The harness reports the build's own version, set at build time as the manager's is (`-X main.version`). It is "dev" when built without one.

### Five improvements

1. **Network cards** stay cards.
   - The grid is fluid: three across at 1440, two at 1280, one at 1024 with the tree, and one on a phone.
   - Within a card, labels and values wrap and shrink, and switch labels, choices and chips wrap.
   - A form's text box is never wider than its card, and a help line's long example (an address with a port) wraps rather than run past it.
2. **The tree**
   - It stays in view as the page scrolls, and scrolls on its own.
   - It keeps its scroll from page to page, and brings the selected row into view only when it is not.
   - Past 60 APs, a site's APs are listed only where an AP is selected, or where the person has opened them. What was opened is kept on this browser.
3. **Adopt.** An AP waiting in New APs has "Adopt into a site…" as its first, primary action. Move is not offered beside it. The review says what the site gives it:
   - the site's settings;
   - its profiles' networks, and the site's own by SSID;
   - that its page will say when it applies them.
4. **Add a network** is on the line that says where a change is saved, above the cards, on a site's, an AP's and a profile's Networks tab. It is primary when there is no network yet.
5. **Protections.** Nothing here changes who may do what, what is locked or inherited, what is previewed, or what the manager refuses.
   - Adopt is the same move, with the same preview and checks.
   - 0443's refusals and waits stand: an ID in use, a profile not read, Add waiting.

## Consequences

- **The client list's empty states.** A site that is fine is drawn as before. Where reads fail, the list may be emptier than it was, and says why rather than "nobody".
- **Retry** on a coverage note redraws the page. Over a draft, it asks first.
- **The UI tests** run in a browser against the harness. Each of R2's fifteen checks has a predicate there, with new ones for Adopt, layout, the tree and forms. Their method and results go with the R3 review.
- **Go** gains a test of R2's nested campus: VLAN set at campus, building, floor and one AP, then the floor's taken away.
- **Fleet scale.** The client list and Journey still read each AP's config. Their cost at thousands of APs is 0445's, not this one's.
