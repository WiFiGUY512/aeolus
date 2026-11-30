package conditions

import (
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The report an AP sent last before a time (0396): its own, and none
// where it sent none before it.
func TestStateBefore(t *testing.T) {
	s, clock := open(t)
	start := *clock
	for i, ap := range []string{"ap-1", "ap-2", "ap-1", "ap-2", "ap-1"} {
		*clock = start.Add(time.Duration(i) * 5 * time.Minute)
		must(t, s.RecordState(hierarchy.NodeID(ap), int64(i), []byte(`{"n":`+string(rune('0'+i))+`}`)))
	}
	for _, c := range []struct {
		ap     string
		before time.Duration
		want   string
	}{
		{"ap-1", 30 * time.Minute, `{"n":4}`},
		{"ap-1", 20 * time.Minute, `{"n":2}`}, // not the one at that very time
		{"ap-1", 11 * time.Minute, `{"n":2}`},
		{"ap-1", 10 * time.Minute, `{"n":0}`},
		{"ap-2", 30 * time.Minute, `{"n":3}`},
		{"ap-2", 6 * time.Minute, `{"n":1}`},
		{"ap-1", 0, ""},
		{"ap-2", 5 * time.Minute, ""},
		{"ap-3", time.Hour, ""},
	} {
		st, err := s.StateBefore(hierarchy.NodeID(c.ap), start.Add(c.before))
		must(t, err)
		got := ""
		if st != nil {
			got = string(st.Report)
		}
		if got != c.want {
			t.Errorf("%s before +%s: %q, want %q", c.ap, c.before, got, c.want)
		}
	}
}

// An AP's logged alerts of one kind since a time (0396).
func TestAlertsOfKind(t *testing.T) {
	s, clock := open(t)
	now := *clock
	for _, a := range []struct {
		ap, kind, key string
		ago           time.Duration
	}{
		{"ap-1", "fw-crash", "radio0", 50 * time.Hour},
		{"ap-1", "fw-crash", "radio1", 20 * time.Hour},
		{"ap-1", "dhcp-silent", "lab", 10 * time.Hour},
		{"ap-1", "fw-crash", "radio0", 2 * time.Hour},
		{"ap-2", "fw-crash", "radio0", time.Hour},
	} {
		_, err := s.BeginAlert(LoggedAlert{AP: hierarchy.NodeID(a.ap), Key: a.key, Kind: a.kind, Severity: "warning", Message: "m", Began: now.Add(-a.ago)})
		must(t, err)
	}
	got, err := s.AlertsOfKind("ap-1", "fw-crash", now.Add(-24*time.Hour), 10)
	must(t, err)
	if len(got) != 2 || got[0].Key != "radio0" || got[1].Key != "radio1" {
		t.Fatalf("since a day: %+v", got)
	}
	if got, err = s.AlertsOfKind("ap-1", "fw-crash", now.Add(-72*time.Hour), 2); err != nil || len(got) != 2 || !got[0].Began.Equal(now.Add(-2*time.Hour)) {
		t.Fatalf("the newest two: %+v %v", got, err)
	}
	if got, err = s.AlertsOfKind("ap-3", "fw-crash", now.Add(-72*time.Hour), 10); err != nil || len(got) != 0 {
		t.Fatalf("an AP with none: %+v %v", got, err)
	}
}

// Where a radio's minutes are missing (0396): between its first and its
// last, each run with its first minute and how many.
func TestRadioSpans(t *testing.T) {
	s, clock := open(t)
	start := clock.Truncate(time.Minute).Add(-3 * time.Hour)
	var rows []RadioMinute
	add := func(ap, radio, band string, minutes ...int) {
		for _, m := range minutes {
			rows = append(rows, RadioMinute{AP: hierarchy.NodeID(ap), At: start.Add(time.Duration(m) * time.Minute), Radio: radio, Band: band})
		}
	}
	// radio0: 0..9 whole. radio1: misses 3, and 6 and 7. radio2: one minute.
	add("ap-1", "radio0", "5g", 0, 1, 2, 3, 4, 5, 6, 7, 8, 9)
	add("ap-1", "radio1", "2g", 0, 1, 2, 4, 5, 8, 9)
	add("ap-1", "radio2", "6g", 4)
	add("ap-2", "radio0", "5g", 0, 5)
	must(t, s.RecordMinutes(rows, nil))

	got, err := s.RadioSpans("ap-1", start)
	must(t, err)
	if len(got) != 3 {
		t.Fatalf("spans: %+v", got)
	}
	if r := got[0]; r.Radio != "radio0" || r.Band != "5g" || r.Minutes != 10 || !r.First.Equal(start) || !r.Last.Equal(start.Add(9*time.Minute)) || len(r.Gaps) != 0 {
		t.Errorf("radio0: %+v", r)
	}
	if r := got[1]; r.Minutes != 7 || len(r.Gaps) != 2 ||
		!r.Gaps[0].At.Equal(start.Add(3*time.Minute)) || r.Gaps[0].Minutes != 1 ||
		!r.Gaps[1].At.Equal(start.Add(6*time.Minute)) || r.Gaps[1].Minutes != 2 {
		t.Errorf("radio1: %+v", r)
	}
	if r := got[2]; r.Minutes != 1 || len(r.Gaps) != 0 || !r.First.Equal(r.Last) {
		t.Errorf("radio2: %+v", r)
	}
	// From a later time, what was before it is not looked at: no gap
	// reaches back over it.
	got, err = s.RadioSpans("ap-1", start.Add(4*time.Minute))
	must(t, err)
	if r := got[1]; r.Radio != "radio1" || r.Minutes != 4 || !r.First.Equal(start.Add(4*time.Minute)) || len(r.Gaps) != 1 || r.Gaps[0].Minutes != 2 {
		t.Errorf("radio1 from its fifth minute: %+v", r)
	}
	if got, err = s.RadioSpans("ap-2", start); err != nil || len(got) != 1 || len(got[0].Gaps) != 1 || got[0].Gaps[0].Minutes != 4 {
		t.Errorf("ap-2: %+v %v", got, err)
	}
	if got, err = s.RadioSpans("ap-3", start); err != nil || len(got) != 0 {
		t.Errorf("an AP with none: %+v %v", got, err)
	}
}
