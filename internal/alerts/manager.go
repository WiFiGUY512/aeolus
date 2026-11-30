package alerts

import (
	"fmt"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// What needs attention on the manager itself, not on an AP: its alerts are
// the Org's, at the root of Locations, named by the manager.

// ManagerName is what an alert of the manager's own is named by.
const ManagerName = "the manager"

// BackupGrace is how long past its hour a backup may be before it is said
// to be late: a manager that was off at the hour makes it as it starts.
const BackupGrace = time.Hour

// BackupInput is what is known of the manager's backups of itself (0374).
type BackupInput struct {
	Node    hierarchy.NodeID // the root of Locations
	Now     time.Time
	Every   time.Duration // how often one is made by itself; 0, none is
	Last    *time.Time    // when the newest one kept was made; nil where there is none
	Err     string        // why the last one tried was not made; "" where it was
	Started time.Time     // when the manager began
}

// ForBackup is what needs a person's attention about the manager's backups
// of itself (0374): that one was due and was not made, with why. A manager
// set to make none says nothing, and one a person asked for by hand that
// failed says nothing while the last made by itself is not yet late.
func ForBackup(in BackupInput) []Alert {
	if in.Every <= 0 {
		return nil
	}
	since, has := in.Started, "it has none"
	if in.Last != nil {
		since, has = *in.Last, "its last is of "+in.Last.UTC().Format("2006-01-02 15:04 UTC")
	}
	late := in.Now.Sub(since) >= in.Every+BackupGrace
	// The first of all is due at once: one that failed is said at once.
	if !late && !(in.Err != "" && in.Last == nil) {
		return nil
	}
	why := "none was made when one was due"
	if in.Err != "" {
		why = in.Err
	}
	hours := int(in.Every / time.Hour)
	at := since.UTC()
	return []Alert{{AP: in.Node, Name: ManagerName, Severity: Warning, Kind: "backup-failed", Key: "backup-failed",
		Short: "the manager's backup was not made",
		Message: fmt.Sprintf("the manager makes a backup of itself every %d hours, and %s: %s. Without one, a lost disk loses the Org, every setting, and the keys the APs know the manager by",
			hours, has, why),
		Since: &at}}
}

// How long before the manager's certificate ends its alert is raised,
// where the next one is not served yet, and how long before it is
// critical: when the manager serves the next one whoever holds it.
const (
	CertWarn     = 30 * 24 * time.Hour
	CertCritical = 7 * 24 * time.Hour
)

// CertInput is what is known of the manager's certificate (0375).
type CertInput struct {
	Node    hierarchy.NodeID // the root of Locations
	Now     time.Time
	Ends    time.Time // when the certificate served ends
	Next    bool      // the next one is made
	Lacking []string  // the APs that call and do not hold the next one, by name
}

// ForCert is what needs a person's attention about the manager's
// certificate (0375): it ends within a month and the next one is not
// served, because some APs do not hold it yet, or because it could not be
// made. Every AP knows the manager by its certificate alone, so one that
// ends unrenewed loses them all.
func ForCert(in CertInput) []Alert {
	left := in.Ends.Sub(in.Now)
	if left > CertWarn {
		return nil
	}
	// Every AP holds the next one: the manager serves it at its next look.
	if in.Next && len(in.Lacking) == 0 && left > 0 {
		return nil
	}
	sev := Warning
	if left <= CertCritical {
		sev = Critical
	}
	on := in.Ends.UTC().Format("2006-01-02")
	var msg string
	switch {
	case left <= 0:
		msg = fmt.Sprintf("the manager's certificate ended on %s: an AP that holds no other no longer knows the manager, and is joined again by hand", on)
	case !in.Next:
		msg = fmt.Sprintf("the manager's certificate ends on %s, and the next one is not made: the manager's log says why. Every AP knows the manager by its certificate alone", on)
	default:
		names := strings.Join(in.Lacking, ", ")
		msg = fmt.Sprintf("the manager's certificate ends on %s, and these APs do not hold the next one yet: %s. The manager serves the next one on %s whoever holds it, and an AP without it then no longer knows the manager: have them call before then, or join them again after",
			on, names, in.Ends.Add(-CertCritical).UTC().Format("2006-01-02"))
	}
	ends := in.Ends.Add(-CertWarn).UTC()
	return []Alert{{AP: in.Node, Name: ManagerName, Severity: sev, Kind: "certificate-ends", Key: "certificate-ends",
		Short: "the manager's certificate ends " + on, Message: msg, Since: &ends}}
}
