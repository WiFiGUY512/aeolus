package conditions

import (
	"database/sql"
	"time"
)

// What each minute came to on the switches' ports (0357), as the manager
// reads them: a row an Ethernet port that has a link, or lost one. device
// is the switch as the manager asks it, system.switches' address.
const switchMinutesTable = `
CREATE TABLE switch_minutes (
	device   TEXT NOT NULL,
	at       TEXT NOT NULL,
	port     TEXT NOT NULL,
	up       INTEGER NOT NULL,
	speed    INTEGER,
	full     INTEGER,
	secs     INTEGER NOT NULL,
	rx       REAL,
	tx       REAL,
	rx_bytes INTEGER NOT NULL,
	tx_bytes INTEGER NOT NULL,
	errors   INTEGER NOT NULL,
	rx_drops INTEGER NOT NULL,
	tx_drops INTEGER NOT NULL,
	changes  INTEGER NOT NULL,
	PRIMARY KEY (device, at, port)
) WITHOUT ROWID;
CREATE INDEX switch_minutes_at ON switch_minutes (at);`

// SwitchMinute is what a minute came to on one of a switch's ports (0357):
// whether it had a link at its end, its speed in Mbit/s and its duplex;
// over how many seconds it was counted; its Mbit/s each way on average, rx
// being what came in to the switch; its bytes each way; its errors each
// way together; what it discarded of what came in, and of what was to go
// out, which is what a port that cannot keep up does; and how often its
// link came or went.
type SwitchMinute struct {
	Device  string    `json:"device"`
	At      time.Time `json:"at"`
	Port    string    `json:"port"`
	Up      bool      `json:"up"`
	Speed   *int      `json:"speed"`
	Full    *bool     `json:"full"`
	Secs    int       `json:"secs"`
	Rx      *float64  `json:"rx"`
	Tx      *float64  `json:"tx"`
	RxBytes int64     `json:"rx_bytes"`
	TxBytes int64     `json:"tx_bytes"`
	Errors  int64     `json:"errors"`
	RxDrops int64     `json:"rx_drops"`
	TxDrops int64     `json:"tx_drops"`
	Changes int64     `json:"changes"`
}

// Uplink is the minute as an AP's uplink port's is kept (0351), for what
// reads either: its busiest five seconds are not known, a switch being
// asked once a minute.
func (m SwitchMinute) Uplink() UplinkMinute {
	return UplinkMinute{At: m.At, Port: m.Port, Up: m.Up, Speed: m.Speed, Full: m.Full, Secs: m.Secs, Rx: m.Rx, Tx: m.Tx,
		RxBytes: m.RxBytes, TxBytes: m.TxBytes, Errors: m.Errors, Changes: m.Changes}
}

// RecordSwitchMinutes keeps what the switches' ports' minutes came to, each
// once.
func (s *Store) RecordSwitchMinutes(ms []SwitchMinute) error {
	if len(ms) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, m := range ms {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO switch_minutes (device, at, port, up, speed, full, secs, rx, tx,
			rx_bytes, tx_bytes, errors, rx_drops, tx_drops, changes) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.Device, stamp(m.At), m.Port, m.Up, m.Speed, m.Full, m.Secs, m.Rx, m.Tx,
			m.RxBytes, m.TxBytes, m.Errors, m.RxDrops, m.TxDrops, m.Changes); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SwitchMinutes is a switch's ports' minutes since since, by port and time,
// the oldest first, at most limit: of one port, or of all where port is "".
func (s *Store) SwitchMinutes(device, port string, since time.Time, limit int) ([]SwitchMinute, error) {
	rows, err := s.db.Query(`SELECT device, at, port, up, speed, full, secs, rx, tx, rx_bytes, tx_bytes, errors, rx_drops, tx_drops, changes
		FROM switch_minutes WHERE device = ? AND at >= ? AND (? = '' OR port = ?) ORDER BY port, at LIMIT ?`, device, stamp(since), port, port, limit)
	return collect(rows, err, func(rows *sql.Rows) (SwitchMinute, error) {
		var m SwitchMinute
		err := rows.Scan(&m.Device, stampOf(&m.At), &m.Port, &m.Up, &m.Speed, &m.Full, &m.Secs, &m.Rx, &m.Tx,
			&m.RxBytes, &m.TxBytes, &m.Errors, &m.RxDrops, &m.TxDrops, &m.Changes)
		return m, err
	})
}

// SwitchLastRead is when a switch was last read, by the latest minute kept
// of its ports (0357): nil where none is kept, as of one not read in all the
// time they are kept, or never.
func (s *Store) SwitchLastRead(device string) (*time.Time, error) {
	var at *time.Time
	err := s.db.QueryRow(`SELECT MAX(at) FROM switch_minutes WHERE device = ?`, device).Scan(stampOrNil(&at))
	return at, err
}

// PruneSwitchMinutes forgets the switches' minutes before before: how many.
func (s *Store) PruneSwitchMinutes(before time.Time) (int64, error) {
	return s.forgetOne(before, agedSwitchMinutes)
}
