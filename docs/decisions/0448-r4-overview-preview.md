# 0448. The R4 Overview, phase 1: a preview beside the current look

- Status: Accepted. Merged on 2026-12-14, inside the stabilization period, on Griff's word ("Merge it now"), ahead of the independent review it was packed for. Released in v0.421.0. Amended by [0449](0449-r4-the-default-look.md): R4 is the default look, and the current one is kept as Classic.
- Date: 2026-12-14
- Proposed by: the R4 design package, its assessment (`reports/R4-assessment.md`), and Griff's approval of phase 1 on 2026-12-13:
  - keep today's density, with R4's hierarchy, type, colour, grouping and look;
  - four compact status cards and the secondary row;
  - keep channel, width, power, noise, clients, airtime and status in the AP table, and the band picker apart;
  - a graphic only where a measurement stands behind it;
  - failed joins and the clients they touched, not a rate, until every attempt is counted;
  - unknown, unavailable, stale and a counted zero told apart;
  - healthy sites quiet;
  - on a phone, what needs attention before the charts;
  - light and dark alike;
  - built on an isolated branch with a switch to compare, with no manager or AP touched, and the stabilization period kept through December 27.
- Refines: 0284, 0294, 0368, 0392, 0409, 0428, 0444, 0446

## Context

R4 proposes a new interface. Its assessment found that most of what it shows the manager already knows, and that the Overview is where the gap between what Aeolus knows and what it shows is widest. Phase 1 is that page alone, beside the current one, so the two can be compared on the same data.

Two things R4 drew are not measured:

- **A rate of successful joins.** The manager records the attempts that fail (0409), not every attempt.
- **A history of each client's VLAN.** The manager keeps what a network was configured to give, by config version, and what each client's report says it was given now.

## Decision

### A switch, not a replacement

- **Look**, in the menu under the user's name, beside Theme: Current, or R4 preview. It is kept per browser (`aeolus.look`) and set before the page is first drawn, as Theme is.
- Under R4 preview:
  - a site's or a folder's Overview tab is the R4 Overview;
  - every page takes R4's colours, as the same tokens, so nothing is drawn in two palettes.
- The current look is as it was. The one addition to its tokens, `--up`, is what it already drew upload in.
- The R4 Overview says it is a preview, with a button back to the current look.
- System fonts and Aeolus's own icons stay: no web font and no icon set is fetched, so nothing new is asked of the CSP or of the internet (cloud independence).

### The page

From the top:

1. **What the band picker governs here, and the span.**
   - The picked band sets the airtime card and the AP table's radio columns. Clients are counted on every band.
   - The span (a day by default; also hours, a week, 30 days, a year) sets the history: the joins, the activity, and the small charts that are history.
2. **Four cards.**
   - **Access points.**
     - How many are up, of all of them.
     - Then what is not as it should be, each said apart: offline, in maintenance, held, not in sync.
     - Then how many are in sync. Only an AP that is up, not held and says what it runs is counted in sync.
     - A bar of them by state appears only when not all are up and in sync.
   - **Clients now.**
     - Each client once, on the AP it was last active on (0251).
     - Where some APs could not be read: "seen on x of n APs".
     - Where none could be read: "—, Not known", never 0.
     - An AP whose reports stopped (0392) puts no client on now, and the card says how many APs are not reporting.
     - Its small chart is the most clients at once over the span, and its label says so: not the clients on now.
   - **Failed joins.**
     - The attempts to come online that failed over the span, by how many clients.
     - It opens the list of them, where each stopped and why (0409).
     - A counted 0 reads "none failed over a day", in a quiet tone.
     - Records that cannot be read read "—, Not known".
     - No rate and no word of success is given.
   - **Airtime.**
     - The busiest radio on the picked band, as its busy share of the last minute measured within five. The AP and channel are named, with the middle value of the radios measured.
     - It turns amber at 95%, the flight recorder's line (record.uc). There is no other threshold for airtime.
     - Its small chart is that radio's last hour.
     - No radio measured in five minutes reads "Not measured".
     - It is read only where the page covers 60 APs or fewer (see Reads).
3. **The secondary row,** where there is something to say:
   - client tests (assurance);
   - roams over a day;
   - the client that moved the most.
4. **Needs attention,** beside the activity on a wide page.
   - **What it lists:**
     - the live alerts, those alike on several APs as one line;
     - the clients a fault touches, as client health judges them (0368), a line per fault.
   - **Order:**
     - critical alerts first, then the worst faults, then warnings;
     - after severity, the most APs or clients;
     - then the oldest.
   - **What it shows:**
     - the two that matter most, each with where and how long;
     - the way to all of them;
     - how many are acknowledged or in maintenance.
   - **With nothing to list,** one quiet line says so.
5. **Activity:**
   - Traffic (down and up) or Clients (each band, and failed joins), over the span;
   - a key that says what is drawn ("At most N clients at once");
   - the figures as a table, and the busiest clients and APs, folded.
6. **The AP table:**
   - status, clients on the picked band, channel, width, power, noise, airtime and time up;
   - sortable by any column, with unknowns last either way;
   - a usual status is plain text, and anything else is a chip;
   - an AP not read, offline, in maintenance or with its reports stopped shows "—", not 0, and says which;
   - it shows sixty rows, and the rest on asking.

### Unknown, unavailable, stale, zero

- **Unknown,** a read that failed: "—" and "Not known: …" on the card or panel. The page's coverage note (0444) names the APs left out and offers Retry.
- **Unavailable,** not measured or not reported: "Not measured", "No 5 GHz radio: …".
- **Stale:** "Reports stopped" on the AP. Its last report counts no client on now.
- **Confirmed zero:** a figure 0, said as "none … over …".
- **Charts:** a small chart is drawn only from two points or more, and a bar chart only where a bar is above zero. A gap in the data is a gap in the line.

### On a narrower page

The layout follows the width the Overview is given, not the window's, because the tree beside it takes more or less of the window (container queries):

- **Under 980 px:** the cards go two by two.
- **Under 820 px:**
  - one column;
  - Needs attention comes straight after the cards, before the row and the charts.
- **Under 700 px:** the AP table scrolls with its names held.
- **Under 480 px:** the small charts go and the figures are smaller.

### Reads

- The R4 Overview reads what the current one reads, and one more: the last hour of radio minutes on the picked band (`/v1/minutes?under&band&hours=1`) for the airtime card and column.
- The AP config reads are the same in number. Nothing new is asked per AP.
- **The minutes read is heavy,** about 15 kB an AP for an hour of one band. Measured in the harness:
  - 237 kB for a 16-AP site;
  - 11.7 MB for the Org of 803 APs, against 6.0 MB for the whole of the current Overview (4.9 MB of it the config reads).
- **So it is read only where the page covers 60 APs or fewer,** the AP table's page of rows: under a megabyte.
  - Beyond that, the airtime card says it is not read for that many APs at once, and points to a site's Overview or Radios › Load.
  - The table's airtime cells say the same on hover.
  - At that size the R4 Overview moves what the current one does, plus nothing.
- **Phase 1 changes nothing on the server,** so the cap stays. The narrow change to propose after the stabilization period is a `latest` form of `/v1/minutes`: each radio's last minute and its hour of busy alone. It would lift the cap. Fleet-scale reading stays its own decision (0445).

### For phase 2: what a client was given is not what was configured

Phase 2 investigates incidents. Two VLANs can differ for the same client at the same moment:

- **Configured.** The VLAN its network was configured to give, which history keeps by config version.
- **Assigned.** The VLAN the client was actually given, which its AP's report carries (`vlan` per client). A RADIUS server can assign it (dynamic VLAN), or a per-user key can (0070).

The investigation keeps both, labelled as what they are, and never infers one from the other. A changed configuration does not say what an associated client was given, and a client's VLAN does not say what was configured. A DHCP failure alone does not prescribe a VLAN change (R4's acceptance item 07).

### The stabilization period

- The period (0446) runs to 2026-12-27.
- It was built on a local branch, `r4-overview`, for an independent review, to be merged after the period.
- Griff had it merged on 2026-12-14, inside the period ("Merge it now"). It is an exception to the period's rule of no new features, made on his word, and it is written in the stabilization record.
- What keeps it small: it is UI only, with no server, schema or agent change, and the current look stays the default. The R4 Overview shows only in a browser where Look › R4 preview is chosen.
- No manager and no AP was touched to build it. Releasing it is a separate word.
- The independent review still reads it; what it finds is fixed on `main`.

## Consequences

- **Two looks to keep** until one is chosen. The R4 Overview shares the current Overview's parts (its traffic and clients charts, client health's causes, the strip's tiles), so a fix to one reaches the other.
- **Older browsers.** A browser without container queries (before Chrome 105, Safari 16, Firefox 110) gets the wide layout at every width.
- **Managers without radio minutes** show "Not measured" for airtime.
- **Plotly's warning.** When Plotly is first used it tries to add a style element, and the CSP refuses it with a console warning. That happens in both looks and was there before this change; its styles come from `plotly.css` (0294).
