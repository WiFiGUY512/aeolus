package conditions

import (
	"database/sql"
	"errors"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// What is read to say how an AP has held up on the firmware it runs
// (0396): the report it sent last before a time, its logged alerts of one
// kind, and where its radios' minutes are missing.

// StateBefore is the last state report an AP sent before before, or nil.
// It is found by the reports' times, all the APs' together: the last few
// before a time are looked at, and not every report the AP ever sent.
func (s *Store) StateBefore(ap hierarchy.NodeID, before time.Time) (*State, error) {
	var st State
	var report string
	err := s.db.QueryRow(`SELECT at, version, report FROM states INDEXED BY states_at WHERE at < ? AND ap = ? ORDER BY at DESC LIMIT 1`,
		stamp(before), string(ap)).Scan(stampOf(&st.At), &st.Version, &report)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	st.Report = []byte(report)
	return &st, nil
}

// AlertsOfKind is an AP's logged alerts of one kind that began at since or
// after it, the newest first, at most limit.
func (s *Store) AlertsOfKind(ap hierarchy.NodeID, kind string, since time.Time, limit int) ([]LoggedAlert, error) {
	return s.loggedAlerts(`SELECT `+alertLogCols+` FROM alert_log
		WHERE ap = ? AND kind = ? AND began >= ? ORDER BY began DESC, id DESC LIMIT ?`, string(ap), kind, stamp(since), limit)
}

// RadioSpan is what is kept of one radio's minutes since a time: how many,
// the first and the last, and where minutes are missing between them, the
// oldest first.
type RadioSpan struct {
	Radio   string
	Band    string
	Minutes int
	First   time.Time
	Last    time.Time
	Gaps    []MinuteGap
}

// MinuteGap is a run of minutes a radio has no row of: the first of them,
// and how many.
type MinuteGap struct {
	At      time.Time
	Minutes int
}

// RadioSpans is, of each of an AP's radios, what is kept of its minutes
// since since, by radio. The minutes before a radio's first and after its
// last are no gap: what they mean is the caller's to say.
//
// Every minute of the AP's since then is read, twice, which is what it
// costs: half a second for a month of three radios. A caller that asks
// often keeps what it got.
func (s *Store) RadioSpans(ap hierarchy.NodeID, since time.Time) ([]RadioSpan, error) {
	rows, err := s.db.Query(`SELECT radio, max(band), count(*), min(at), max(at) FROM radio_minutes
		WHERE ap = ? AND at >= ? GROUP BY radio ORDER BY radio`, string(ap), stamp(since))
	spans, err := collect(rows, err, func(rows *sql.Rows) (RadioSpan, error) {
		var r RadioSpan
		err := rows.Scan(&r.Radio, &r.Band, &r.Minutes, stampOf(&r.First), stampOf(&r.Last))
		return r, err
	})
	if err != nil || len(spans) == 0 {
		return spans, err
	}
	at := map[string]int{}
	for i, r := range spans {
		at[r.Radio] = i
	}
	// A minute's time is its start, to the second: two that follow one
	// another are sixty seconds apart, and more is minutes missing.
	rows, err = s.db.Query(`SELECT radio, prev, at FROM (
			SELECT radio, at, lag(at) OVER (PARTITION BY radio ORDER BY at) AS prev FROM radio_minutes WHERE ap = ? AND at >= ?)
		WHERE prev IS NOT NULL AND unixepoch(substr(at, 1, 19)) - unixepoch(substr(prev, 1, 19)) > 60 ORDER BY radio, at`, string(ap), stamp(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var radio string
		var prev, next time.Time
		if err := rows.Scan(&radio, stampOf(&prev), stampOf(&next)); err != nil {
			return nil, err
		}
		i, ok := at[radio]
		if n := int(next.Sub(prev)/time.Minute) - 1; ok && n > 0 {
			spans[i].Gaps = append(spans[i].Gaps, MinuteGap{At: prev.Add(time.Minute), Minutes: n})
		}
	}
	return spans, rows.Err()
}
