package conditions

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// An AP's own health, and what happened to it (0119): how busy its
// processor was, its memory, storage and temperature at each state report,
// a row a report, so a day's chart reads a few hundred rows; and each thing
// that changed from one report to the next, such as a restart, a silence or
// a radio moving channel. Times are whole milliseconds since 1970.
const healthTables = `
CREATE TABLE health (
	ap            TEXT NOT NULL,
	at            INTEGER NOT NULL,
	uptime        INTEGER NOT NULL,
	clients       INTEGER NOT NULL,
	cpu           INTEGER,
	load          REAL,
	mem_total     INTEGER,
	mem_available INTEGER,
	storage_total INTEGER,
	storage_free  INTEGER,
	temp          REAL,
	procs         INTEGER
);
CREATE INDEX health_ap ON health (ap, at);
CREATE TABLE ap_events (
	id   INTEGER PRIMARY KEY AUTOINCREMENT,
	ap   TEXT NOT NULL,
	at   INTEGER NOT NULL,
	kind TEXT NOT NULL,
	text TEXT NOT NULL
);
CREATE INDEX ap_events_ap ON ap_events (ap, at);`

// HealthPoint is an AP's health at one state report. What an AP did not
// say is nil.
type HealthPoint struct {
	At           time.Time `json:"at"`
	Uptime       int64     `json:"uptime"`
	Clients      int       `json:"clients"`
	CPU          *int      `json:"cpu"`
	Load         *float64  `json:"load"`
	MemTotal     *int64    `json:"mem_total"`
	MemAvailable *int64    `json:"mem_available"`
	StorageTotal *int64    `json:"storage_total"`
	StorageFree  *int64    `json:"storage_free"`
	Temp         *float64  `json:"temp"`
	Procs        *int      `json:"procs"`
}

// APEvent is one thing that happened to an AP: when, its kind, and what,
// in words; and what more of it its Activity opens to (0338), where there
// is more. ID is its row's, once kept.
type APEvent struct {
	ID     int64           `json:"id,omitempty"`
	At     time.Time       `json:"at"`
	Kind   string          `json:"kind"`
	Text   string          `json:"text"`
	Detail json.RawMessage `json:"detail,omitempty"`
}

// apEventsDetail keeps what more there is of a thing that happened to an
// AP (0338): an RRM move's channels and reason, a neighbour's address, an
// hour's reports. And the client tests are found by the AP they were made
// of, as well as the AP that made them, for its Activity.
const apEventsDetail = `ALTER TABLE ap_events ADD COLUMN detail TEXT NOT NULL DEFAULT '';
CREATE INDEX actions_tests_on ON actions (` + testOn + `, at) WHERE kind = 'client-test';`

// testOn is the AP a client test was made of, as its index has it.
const testOn = `(CASE WHEN json_valid(params) THEN json_extract(params, '$.on') END)`

// RecordHealth keeps an AP's health at a state report, and what changed
// since its last, in one transaction; and counts it into the AP's hour
// (0140).
func (s *Store) RecordHealth(ap hierarchy.NodeID, p HealthPoint, events []APEvent) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now()
	if err := addHealth(tx, ap, now, p); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO health (ap, at, uptime, clients, cpu, load, mem_total, mem_available, storage_total, storage_free, temp, procs)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		string(ap), now.UnixMilli(), p.Uptime, p.Clients, p.CPU, p.Load, p.MemTotal, p.MemAvailable, p.StorageTotal, p.StorageFree, p.Temp, p.Procs); err != nil {
		return err
	}
	if err := addEvents(tx, ap, events); err != nil {
		return err
	}
	return tx.Commit()
}

// addEvents keeps an AP's events, in a transaction of the caller's.
func addEvents(tx *sql.Tx, ap hierarchy.NodeID, events []APEvent) error {
	for _, e := range events {
		if _, err := tx.Exec(`INSERT INTO ap_events (ap, at, kind, text, detail) VALUES (?, ?, ?, ?, ?)`, string(ap), e.At.UnixMilli(), e.Kind, e.Text, string(e.Detail)); err != nil {
			return err
		}
	}
	return nil
}

// AddEvents keeps things that happened to an AP that no report's health
// comes with, as its hour's (0338).
func (s *Store) AddEvents(ap hierarchy.NodeID, events []APEvent) error {
	if len(events) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := addEvents(tx, ap, events); err != nil {
		return err
	}
	return tx.Commit()
}

// Health is an AP's health at each report since since, oldest first.
func (s *Store) Health(ap hierarchy.NodeID, since time.Time) ([]HealthPoint, error) {
	rows, err := s.db.Query(`SELECT at, uptime, clients, cpu, load, mem_total, mem_available, storage_total, storage_free, temp, procs
		FROM health WHERE ap = ? AND at >= ? ORDER BY at`, string(ap), since.UnixMilli())
	return collect(rows, err, func(rows *sql.Rows) (HealthPoint, error) {
		// What a report did not say is NULL, and nil here.
		var p HealthPoint
		err := rows.Scan(msOf(&p.At), &p.Uptime, &p.Clients, &p.CPU, &p.Load, &p.MemTotal, &p.MemAvailable, &p.StorageTotal, &p.StorageFree, &p.Temp, &p.Procs)
		return p, err
	})
}

// AppliesSince is an AP's applies since since, newest first, at most
// limit. An apply is kept as recorded, so one from before stamp wrote every
// digit has its time in the form before: each is compared as stamped.
func (s *Store) AppliesSince(ap hierarchy.NodeID, since time.Time, limit int) ([]Apply, error) {
	rows, err := s.db.Query(`SELECT `+applyCols+` FROM applies WHERE ap = ? AND `+stamped("at")+` >= ? ORDER BY id DESC LIMIT ?`, string(ap), stamp(since), limit)
	return collect(rows, err, applyRow)
}
