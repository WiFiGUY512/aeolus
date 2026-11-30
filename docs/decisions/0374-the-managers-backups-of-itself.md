# 0374. The manager's backups of itself, and putting one back

- Status: Accepted (Griff, 2026-11-14: "do the rest", of the gaps a comparison with Arista's CloudVision ranked; asked which rest, both the proofs still open and the gaps not yet chosen. This is the first half of 5: the manager's backup and restore. The renewal of its certificate is 0375)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0043 (the change log is one process's alone), 0176 (sign-ins), 0177 (what an admin at the Org alone may do), 0183 (the manager's own releases), 0369 (alerts by group)

## Context

- **A manager is a few small files, and losing them is losing the site's Wi-Fi as it is managed.** The change log holds the Org, every setting and everyone's rights. The secret key opens every passphrase and password the log holds sealed. The TLS certificate and its key are what every AP knows the manager by: an AP pins the certificate, and a manager with another is a stranger to it.
- **Nothing made a copy of them.** The lab's releases copy the databases beside themselves as they install; an outside site has not even that, and a disk lost means every AP joined again by hand.
- **Only the manager can copy its change log whole.** It keeps every other process out of the file while it runs (0043), and a copy of a database's file made as it is written to is not a database.
- **The records of the APs are another matter:** gigabytes, where the settings are under a megabyte, and a manager without them still manages.

## Decision

### What a backup is

- **One file: a gzipped tar, a manifest first.** The manifest names each file with its size and SHA-256, when the backup was made and by which release.
- **It holds the change log, the sign-ins, the secret key, and the TLS certificate and key.** The SSH key the APs let in is made of the secret key, and comes back with it.
- **With `records`, it holds what the manager has recorded of the APs and clients too.** Not unless asked.
- **Each store writes a copy of itself as it runs,** whole as of one moment (SQLite's `VACUUM INTO`), which is then packed. Nothing stops, and no AP waits.

### Sealed, or kept on the host

- **`system.backup.passphrase`, at the Org, seals the backups:** scrypt makes a key of it, and the file is encrypted with AES-256-GCM in pieces, each numbered, the last marked. A backup cut short, changed, or opened with another passphrase is refused.
- **A backup that is not sealed is never handed out.** It holds the secret key in the clear; it stays in the manager's directory, which is the manager's alone to read, as the key itself is.
- **A sealed one can be downloaded,** by an admin at the Org, and is put back with the passphrase and nothing else. The passphrase is kept sealed in the change log, as every secret is; kept by a person, it is what outlasts the disk.
- **Whoever takes a sealed backup and has its passphrase has the manager's keys.** That is an admin at the Org, who sets the passphrase too (0177); each one handed out is in the manager's log with who took it.

### When

- **By itself every 24 hours, the newest 7 kept:** `system.backup.every` (hours; 0, none) and `system.backup.keep`, at the Org. The manager looks every ten minutes and makes one where the newest is older than that, so one missed while it was off is made as it starts.
- **Now, when asked:** Back up now on the Org's Settings, `POST /v1/backups`, or the MCP tool `make_backup`, as before a change that is hard to take back.
- **In `backups` beside the change log,** or where `-backups` (`AEOLUS_BACKUPS`) says; `off`, the manager keeps none.
- **A backup the disk has no room for is not begun,** and says so.

### When one is not made

- **The alert `backup-failed`, the Org's,** for an admin there: a backup was due and was not made, with why. It is of a new group of alerts, `manager`, the manager's own, which a site sends where it likes, as any group (0369).
- **One asked for by hand that fails says so where it was asked,** and raises no alert while the last made by itself is not late.

### Putting one back

- **`aeolus restore -from <the backup>`, on the manager's host, the service stopped.** It is the same on the host the backup was made on and on a new one with Aeolus installed.
- **The whole backup is read and checked before anything is touched;** `-list` stops there, and says what it holds.
- **A manager that runs is refused,** and so is a backup made by a newer release than the one installed, whose log this one may not read.
- **A manager's files that are there already are refused.** With `-force` they are kept beside, their names ending `.before-restore`, a database with its write-ahead log, which would otherwise be read into the database put back.
- **The APs know the manager put back by its certificate,** at the name or address they have for it. Nothing is done at an AP.

## Consequences

- **A backup on the manager's own disk is lost with the disk.** It guards against a bad change, a bad release and a database gone wrong. Against the disk, a sealed one taken away does; the manager says of its backups whether they are sealed.
- **A manager put back from yesterday's backup has yesterday's settings.** An AP that runs the config of a change made since is sent the manager's, and takes it: the settings go back, which is what putting a backup back means.
- **A log put back numbers its next change 100,000 past its last.** An AP's config version is the number of the change that last altered it, and the log put back knows nothing of the changes made since the backup, whose numbers some AP may hold. A new change given one of those numbers would be taken by that AP for the config it already runs. Past the gap, no number is given twice; the gap in the log's numbers is the mark that it was put back.
- **An AP joined since the backup is unknown to the manager put back,** and enrols again; one removed since is known again.
- **Sign-ins made since the backup are gone,** and tokens issued since are unknown: those people sign in again.
- **Without the records, a manager put back begins them again:** the clients' history, the minutes, the alerts' log, and with them a portal's vouchers and the guests it let on (0371, 0372), who agree or are given a code again. The APs report as before, and nothing of how they run is changed.
- **A backup with the records reads all of them at once,** minutes on a store of gigabytes, with the disk busy meanwhile.
- **The passphrase changed, the backups made before are sealed with the old one** until they are let go of.

## Not yet

- **A backup sent somewhere by the manager:** to another host, or a bucket. Today a person downloads one, or the host's own tools copy the directory.
- **Putting one back from the page.** It replaces the manager under the page.
- **A second manager kept ready.**
- **The renewal of the manager's certificate** (0375).

## Checked

- **A backup made by a running manager, put back in an empty place, is that manager:** its log replays to the same Org, its accounts sign in with their tokens, and its key opens a passphrase the log holds sealed.
- **Sealed:** opened with its passphrase alone; refused without, with another, changed, or cut short, and nothing put back.
- **Handing out:** a sealed one to an admin at the Org; not one in the clear; not to an operator; not a name that is no backup's.
- **By itself:** one where there is none, none more while the newest is young, another once it is a day old, none with `every` 0; what one stopped half made left behind is cleared.
- **The alert:** raised where the directory cannot be made, the Org's, shown to its admin alone.
- **Restore:** refuses a running manager, files that are there, a newer release's backup, a file that is no backup; with `-force` keeps what was there beside. The first change after is numbered past the gap.
- **On the page,** in the test manager: the panel, a backup made, a passphrase set, the next one sealed and offered for download.
- **Not proven yet: a backup of the lab's manager put back on another host.** Tried with this release.
