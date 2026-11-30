package conditions

import (
	"path/filepath"
	"testing"
	"time"
)

// Who a network's portal let on (0371): kept by network and MAC, let on
// until the later time, ended by a person for good until agreed anew, and
// forgotten a while after.
func TestPortalSessions(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	s, err := Open(filepath.Join(t.TempDir(), "conditions.db"), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	let := func(mac string, at, until time.Duration, want bool) {
		t.Helper()
		changed, err := s.LetOn(PortalSession{Folder: "guests", Network: "guest", MAC: mac, AP: "ap-1", At: now.Add(at), Until: now.Add(until)})
		if err != nil || changed != want {
			t.Fatalf("LetOn %s: changed %v, %v; want %v", mac, changed, err, want)
		}
	}
	live := func(at time.Duration) int {
		t.Helper()
		l, err := s.PortalLive("guests", "guest", now.Add(at))
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	let("02:00:00:00:00:01", 0, time.Hour, true)
	let("02:00:00:00:00:01", time.Minute, 30*time.Minute, false) // sooner than it has
	let("02:00:00:00:00:01", time.Minute, 2*time.Hour, true)     // later
	let("02:00:00:00:00:02", 0, time.Hour, true)
	if live(0) != 2 || live(90*time.Minute) != 1 || live(3*time.Hour) != 0 {
		t.Fatalf("live: %d now, %d at 90 minutes, %d at three hours", live(0), live(90*time.Minute), live(3*time.Hour))
	}
	if l, _ := s.PortalLive("others", "guest", now); len(l) != 0 {
		t.Fatalf("another folder's network of the same name has %d", len(l))
	}

	// Ended by a person: off, and what an AP still holds of it does not
	// bring it back; agreeing again after that does.
	if ended, err := s.EndPortalSession("guests", "guest", "02:00:00:00:00:01", "griff", now.Add(10*time.Minute)); err != nil || !ended {
		t.Fatalf("end: %v %v", ended, err)
	}
	if ended, _ := s.EndPortalSession("guests", "guest", "02:00:00:00:00:01", "griff", now.Add(11*time.Minute)); ended {
		t.Fatal("ended twice")
	}
	let("02:00:00:00:00:01", time.Minute, 5*time.Hour, false)
	if live(20*time.Minute) != 1 {
		t.Fatalf("after its end: %d live", live(20*time.Minute))
	}
	let("02:00:00:00:00:01", 15*time.Minute, 75*time.Minute, true)
	if live(20*time.Minute) != 2 {
		t.Fatalf("agreed anew: %d live", live(20*time.Minute))
	}
	all, err := s.PortalSessions("guests", "guest", now.Add(-time.Hour))
	if err != nil || len(all) != 2 || all[0].EndedAt != nil || all[0].AP != "ap-1" || !all[0].Until.Equal(now.Add(75*time.Minute)) {
		t.Fatalf("sessions: %v %v", all, err)
	}

	if n, err := s.PrunePortalSessions(now.Add(70 * time.Minute)); err != nil || n != 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
	if live(0) != 1 {
		t.Fatalf("after forgetting: %d live", live(0))
	}
}
