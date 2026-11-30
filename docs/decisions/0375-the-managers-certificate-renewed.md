# 0375. The manager's certificate, renewed before it ends

- Status: Accepted (Griff, 2026-11-14: "do the rest", of the gaps a comparison with Arista's CloudVision ranked. This is the second half of 5, after the manager's backups, 0374)
- Date: 2026-11-14
- Proposed by: Griff, from the comparison. Written up by Claude
- Refines: 0033 (an AP pins the manager's certificate), 0083 (the fingerprint a person checks), 0374 (the manager's backups), 0369 (alerts by group)

## Context

- **Every AP knows the manager by one certificate and no other.** The manager makes it for itself as it first starts, self-signed, and an AP pins it as it joins: the file its TLS trusts holds that certificate alone.
- **The certificate is made for two years.** Not longer, because some clients' TLS refuses a certificate no public CA made that lasts much longer.
- **Nothing renewed it.** Two years after a manager was installed, every AP would refuse it at once, each to be joined again by hand, and nothing said the day was coming.
- **A new certificate cannot simply be served:** an AP that does not hold it takes the manager for a stranger. The APs have to hold it first, and the only line to give it to them by is the one the current certificate keeps.

## Decision

### The next certificate, and the one before

- **Half a year before its certificate ends, the manager makes the next one:** for the same names and addresses, with a key of its own, for two years. It is kept beside the current one and not served.
- **Every answer to an AP's poll names the certificates the AP is to hold,** in a header, `Aeolus-Certs`: the one served, the next where there is one, and the one before while it has not ended, each by the SHA-256 of its DER.
- **An AP that lacks one fetches it,** `GET /v1/ap/cert/<sha256>`, over the line a certificate it already holds keeps, takes it only where its SHA-256 is the one named, and writes the file its TLS trusts whole, with all of them: beside its place, read back, and put there only where it reads as it was written. Where the certificates are the same, the file is not touched. Every program of the agent's reads that one file.
- **An AP's word is not gone by where it names as served a certificate the AP does not hold,** or is not wholly as it should be: the AP reached the manager by one it holds, so such a word is wrong, and the file is left as it is.
- **An AP says in its state report which certificates it holds.**

### The switch

- **A month before the current one ends, once every AP that calls holds the next, the manager serves it.** An AP that calls is one heard from in the last 30 days.
- **A week before the end it is served whoever holds it:** an AP without it is lost at the end anyway, and the rest are not to be lost with it.
- **A switch is two files' names changed and one pointer.** No connection is broken and the manager does not restart. Cut short, it is finished at the next start, before anything reads the files: a certificate is never left with another's key.
- **The one before is kept, and the APs hold it until it ends.** A manager put back from a backup made before the switch serves the old certificate again, and is still known.

### By hand

- **An admin at the Org renews at a time of their choosing,** on the Org's Settings or `POST /v1/system/certificate`: make the next one now; serve it now, refused while an AP that calls does not hold it unless forced; drop a next one not yet served; forget the one before, as where its key is no longer trusted.

### What is said

- **The Org's Settings show the certificate served, when it ends, the next one, how many APs hold it and which do not.** The MCP tool `get_certificate` reads the same.
- **The alert `certificate-ends`,** of the manager's group (0374): the certificate ends within a month and the next one is not served, because some APs do not hold it, named, or because it was not made. Critical in the last week.

### With the backups

- **A backup holds the next certificate and its key, and the one before,** so a manager put back is as far along in its renewal.
- **`aeolus restore` keeps a certificate that is newer than the backup's,** with its key: it is the one the APs know the manager by now. `-old-certificate` puts the backup's back all the same.

## Consequences

- **A manager left alone renews itself,** and its APs with it. Nothing is asked of a person where every AP calls.
- **After a switch a browser asks about the certificate again,** as it did the first time. A script or an MCP client that pins the certificate needs the new one: the Org's Settings and `aeolus fingerprint` say it, and the next one can be read there half a year ahead.
- **An AP that was off through the whole half year,** and so never held the next certificate, no longer knows the manager when it comes back, and is joined again by hand.
- **An AP with an agent from before this release says nothing of what it holds,** and is counted as not holding the next. The APs take their agent from the manager, so that lasts a few minutes after an update; an AP that cannot update holds the switch back until the last week.
- **The renewal needs the APs' clocks to be right,** as their TLS does already: an AP whose clock is years off refuses any certificate.
- **A manager whose certificate has ended already,** as one installed more than two years ago and updated only now, makes and serves a new one at once, and its APs are joined again by hand. That could not be mended from the manager's side.
- **The one before stays trusted by the APs until it ends,** a month at most where the manager switched by itself. Where it was renewed because its key was thought lost, forget it.

## Not yet

- **A certificate from a CA,** the site's own or a public one. The manager's stays self-signed, and pinned.
- **The switch at an hour a site names.** It is served the hour it falls due.
- **Other names for the next certificate than the current one's.** A manager that moves to another name gets a certificate made for it by hand, and its APs are joined to that.

## Checked

- **The certificate's book:** the next one for the current one's names with its own key; served, the one before kept; opened again, the same; a switch cut short at each of its steps finished at the next start; the one before said until it ends, and until forgotten.
- **When it falls due:** renewed at 180 days and not before, served at 30 days where every AP holds it, at 7 where not.
- **The manager:** the header on an AP's poll through a renewal, a switch and a forgetting; the next one handed to an AP, and nothing else by a name; a switch refused while an AP lacks it; by itself, made, held back, the alert, and served once the AP holds it.
- **The agent, on the CI's ucode and on a 25.12 AP's:** a certificate's SHA-256 as openssl has it; the manager's word read, and anything else refused; the file through a renewal, a switch, a next one dropped, a manager put back from before the switch; and a word that names as served one the AP does not hold, a next one that cannot be fetched, and one fetched that is another, each leaving the file as it is.
- **An AP's TLS takes a file of two certificates,** on a test AP and on a 25.12 AP (ustream-mbedtls): the manager reached with its certificate first in the file or second, and not with another's alone. The file as the agent's own module writes it does the same, and with one certificate is the file an AP has now, byte for byte.
- **Restore:** a newer certificate here kept; the backup's put back when told to; a backup's newer one in an older one's place.
- **Not proven yet: a renewal on real APs,** from the next one made to the switch. The lab's certificate ends on 2028-09-26, so nothing falls due by itself before March 2028; a renewal by hand on the lab is Griff's to say.
