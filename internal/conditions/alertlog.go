package conditions

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The alert log (0109): each alert that lasted, when it began and when it
// ended, so what happened while nobody looked can be read after. The
// alerts themselves are worked out on each look (0099); this keeps their
// history.
const alertLogTable = `
CREATE TABLE alert_log (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	ap       TEXT NOT NULL,
	key      TEXT NOT NULL,
	kind     TEXT NOT NULL,
	severity TEXT NOT NULL,
	message  TEXT NOT NULL,
	began    TEXT NOT NULL,
	ended    TEXT
);
CREATE INDEX alert_log_began ON alert_log (began);
CREATE INDEX alert_log_ended ON alert_log (ended);`

// alertLogShort keeps each alert's few words (0330), as lists say it.
const alertLogShort = `ALTER TABLE alert_log ADD COLUMN short TEXT NOT NULL DEFAULT ''`

// alertLogAck keeps who acknowledged an alert, when, and their note (0369).
const alertLogAck = `
ALTER TABLE alert_log ADD COLUMN acked_by TEXT NOT NULL DEFAULT '';
ALTER TABLE alert_log ADD COLUMN acked_at TEXT;
ALTER TABLE alert_log ADD COLUMN ack_note TEXT NOT NULL DEFAULT '';`

// LoggedAlert is one alert in the log: Ended is nil while it lasts.
type LoggedAlert struct {
	ID       int64            `json:"id"`
	AP       hierarchy.NodeID `json:"ap"`
	Key      string           `json:"key"`
	Kind     string           `json:"kind"`
	Severity string           `json:"severity"`
	Short    string           `json:"short,omitempty"`
	Message  string           `json:"message"`
	Began    time.Time        `json:"began"`
	Ended    *time.Time       `json:"ended,omitempty"`
	// Who acknowledged it, when, and their note (0369): AckedAt is nil
	// where no one did.
	AckedBy string     `json:"acked_by,omitempty"`
	AckedAt *time.Time `json:"acked_at,omitempty"`
	AckNote string     `json:"ack_note,omitempty"`
}

// alertLogCols are a logged alert's columns, in the order loggedAlerts
// reads them.
const alertLogCols = `id, ap, key, kind, severity, short, message, began, ended, acked_by, acked_at, ack_note`

// ErrNoAlert is an alert that is not in the log, or has ended.
var ErrNoAlert = errors.New("no such alert lasts")

// AckAlert records that by acknowledged the alert on ap of key that lasts,
// at at, with a note: its row in the log keeps it, so the trail stays once
// the alert has ended. One acknowledged already is acknowledged anew.
func (s *Store) AckAlert(ap hierarchy.NodeID, key, by, note string, at time.Time) error {
	res, err := s.db.Exec(`UPDATE alert_log SET acked_by = ?, acked_at = ?, ack_note = ? WHERE ap = ? AND key = ? AND ended IS NULL`,
		by, stamp(at), note, string(ap), key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoAlert
	}
	return nil
}

// UnackAlert takes an acknowledgement back from the alert on ap of key
// that lasts.
func (s *Store) UnackAlert(ap hierarchy.NodeID, key string) error {
	res, err := s.db.Exec(`UPDATE alert_log SET acked_by = '', acked_at = NULL, ack_note = '' WHERE ap = ? AND key = ? AND ended IS NULL AND acked_at IS NOT NULL`, string(ap), key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoAlert
	}
	return nil
}

// BeginAlert logs an alert that began, and returns its ID.
func (s *Store) BeginAlert(a LoggedAlert) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO alert_log (ap, key, kind, severity, short, message, began) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		string(a.AP), a.Key, a.Kind, a.Severity, a.Short, a.Message, stamp(a.Began))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EndAlert logs that an alert ended at at.
func (s *Store) EndAlert(id int64, at time.Time) error {
	_, err := s.db.Exec(`UPDATE alert_log SET ended = ? WHERE id = ? AND ended IS NULL`, stamp(at), id)
	return err
}

// ReopenAlert takes up again the latest row of an alert on ap by key that
// began at began and has ended (0306): the same episode come back, as an
// alert whose cause flickered says by its unchanged beginning. It returns
// the row's ID, and false where there is none.
func (s *Store) ReopenAlert(ap hierarchy.NodeID, key string, began time.Time) (int64, bool, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM alert_log WHERE ap = ? AND key = ? AND began = ? AND ended IS NOT NULL ORDER BY id DESC LIMIT 1`,
		string(ap), key, stamp(began)).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if _, err := s.db.Exec(`UPDATE alert_log SET ended = NULL WHERE id = ?`, id); err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// OpenAlerts is every alert in the log that has not ended.
func (s *Store) OpenAlerts() ([]LoggedAlert, error) {
	return s.loggedAlerts(`SELECT ` + alertLogCols + ` FROM alert_log WHERE ended IS NULL ORDER BY id`)
}

// AlertLog is every alert on one of aps that lasted at some time since
// since, newest first, at most limit. The APs are picked in the query, so
// others' alerts never take up the limit.
func (s *Store) AlertLog(since time.Time, aps []hierarchy.NodeID, limit int) ([]LoggedAlert, error) {
	ids, err := json.Marshal(aps)
	if err != nil {
		return nil, err
	}
	return s.loggedAlerts(`SELECT `+alertLogCols+` FROM alert_log
		WHERE (ended IS NULL OR ended >= ?) AND ap IN (SELECT value FROM json_each(?)) ORDER BY began DESC, id DESC LIMIT ?`, stamp(since), string(ids), limit)
}

// loggedAlerts reads logged alerts by a query that selects alertLogCols.
func (s *Store) loggedAlerts(q string, args ...any) ([]LoggedAlert, error) {
	rows, err := s.db.Query(q, args...)
	return collect(rows, err, func(rows *sql.Rows) (LoggedAlert, error) {
		var a LoggedAlert
		if err := rows.Scan(&a.ID, &a.AP, &a.Key, &a.Kind, &a.Severity, &a.Short, &a.Message, stampOf(&a.Began), stampOrNil(&a.Ended),
			&a.AckedBy, stampOrNil(&a.AckedAt), &a.AckNote); err != nil {
			return a, err
		}
		return a, nil
	})
}
