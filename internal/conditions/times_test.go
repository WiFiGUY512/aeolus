package conditions

import (
	"testing"
	"time"
)

// The store's times, read as the driver gives them: a stamp, an absent
// stamp both ways, and milliseconds, each in UTC; and what is no time
// refused, not read as the zero time.
func TestTimesScanned(t *testing.T) {
	s, _ := open(t)
	when := time.Date(2026, 11, 13, 18, 4, 5, 123456789, time.UTC)
	var at, ms time.Time
	var none, empty, some *time.Time
	some = &time.Time{}
	err := s.db.QueryRow(`SELECT ?, NULL, '', ?, ?`, stamp(when), stamp(when), when.UnixMilli()).
		Scan(stampOf(&at), stampOrNil(&none), stampOrNil(&empty), stampOrNil(&some), msOf(&ms))
	if err != nil {
		t.Fatal(err)
	}
	if !at.Equal(when) || at.Location() != time.UTC || none != nil || empty != nil || some == nil || !some.Equal(when) {
		t.Errorf("stamps: %v %v %v %v", at, none, empty, some)
	}
	if want := when.Truncate(time.Millisecond); !ms.Equal(want) || ms.Location() != time.UTC {
		t.Errorf("milliseconds: %v, want %v", ms, want)
	}
	// A column declared TEXT comes as text; MIN of it, which has no declared
	// type, as a time.Time: both read alike.
	if _, err := s.db.Exec(`CREATE TABLE scanned (at TEXT, ended TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO scanned VALUES (?, NULL)`, stamp(when)); err != nil {
		t.Fatal(err)
	}
	var col, least time.Time
	if err := s.db.QueryRow(`SELECT at, ended, (SELECT MIN(at) FROM scanned) FROM scanned`).Scan(stampOf(&col), stampOrNil(&none), stampOf(&least)); err != nil {
		t.Fatal(err)
	}
	if !col.Equal(when) || !least.Equal(when) || col.Location() != time.UTC || least.Location() != time.UTC || none != nil {
		t.Errorf("a column %v, its least %v, an absent one %v", col, least, none)
	}
	for _, q := range []string{`SELECT NULL`, `SELECT ''`, `SELECT 'yesterday'`, `SELECT 5`} {
		if err := s.db.QueryRow(q).Scan(stampOf(&at)); err == nil {
			t.Errorf("%s read as a stamp", q)
		}
	}
	for _, q := range []string{`SELECT NULL`, `SELECT 'x'`} {
		if err := s.db.QueryRow(q).Scan(msOf(&ms)); err == nil {
			t.Errorf("%s read as milliseconds", q)
		}
	}
	if err := s.db.QueryRow(`SELECT 'soon'`).Scan(stampOrNil(&none)); err == nil {
		t.Error("'soon' read as an absent stamp")
	}
}
