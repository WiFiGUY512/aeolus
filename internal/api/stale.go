package api

import (
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
)

// An AP's last report says who was on it then (0392). It speaks for the AP
// now only while the AP is heard from: the clients of an AP that went
// offline hours ago were listed as on now, each as that report had it
// (Griff, 2026-11-16, of such a client: "is offline and has been for a bit
// because the AP is also offline").
//
// stale is why an AP's last report does not speak for it now, and since
// when:
//
//   - offline: it has not called for as long as makes it so (alerts.Offline),
//     or its line to the manager went (0165) and it has not called since:
//     known within seconds, where the first takes minutes;
//   - reports: it calls, and its last state report is older than three of
//     them should take (0315): what it has is from then.
type stale struct {
	Why   string    `json:"why"`
	Since time.Time `json:"since"`
}

// staleOf is whether, at now, what an AP last said (l) is too old to speak
// for it: poll is how often it calls, downAt when its line to the manager
// went, where down says it did and it opened no other. Nil where it speaks
// for the AP, and for one never heard from, which has said nothing.
func staleOf(l conditions.Latest, poll time.Duration, downAt time.Time, down bool, now time.Time) *stale {
	if l.Seen == nil {
		return nil
	}
	if down && !l.Seen.At.After(downAt) {
		return &stale{Why: "offline", Since: downAt}
	}
	if now.Sub(l.Seen.At) > alerts.Offline(poll) {
		return &stale{Why: "offline", Since: l.Seen.At}
	}
	if l.State != nil && now.Sub(l.State.At) > 3*alerts.StateEvery {
		return &stale{Why: "reports", Since: l.State.At}
	}
	return nil
}
