// Package conditions records what APs say and do (0009, 0039): when each was
// last seen, every render check and apply, and their periodic state reports.
// It also keeps what the manager hears itself (0068): clients in relays'
// copies of DHCP requests, and knocks on the option 224 listener.
//
// It is a second SQLite database beside the change log, and not the system of
// record. Checks and applies are kept for good and cannot be changed, like
// the change log: they are what each AP was told and what it did. A check
// keeps the UCI the AP sent, with its secrets blanked (0041). State reports
// are trimmed after a retention period.
package conditions

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	_ "github.com/ncruces/go-sqlite3/driver"
)

const schemaVersion = 50

const schema = `
CREATE TABLE aps (
	ap         TEXT PRIMARY KEY,
	seen_at    TEXT NOT NULL,
	source     TEXT NOT NULL,
	running    INTEGER,
	running_at TEXT
);
CREATE TABLE checks (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	ap       TEXT NOT NULL,
	at       TEXT NOT NULL,
	version  INTEGER NOT NULL,
	hash     TEXT NOT NULL,
	result   TEXT NOT NULL,
	problems TEXT NOT NULL
);
CREATE INDEX checks_ap ON checks (ap, id);
CREATE TABLE applies (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	ap      TEXT NOT NULL,
	at      TEXT NOT NULL,
	version INTEGER NOT NULL,
	hash    TEXT NOT NULL,
	ok      INTEGER NOT NULL,
	error   TEXT NOT NULL,
	checked INTEGER NOT NULL
);
CREATE INDEX applies_ap ON applies (ap, id);
CREATE TABLE states (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	ap      TEXT NOT NULL,
	at      TEXT NOT NULL,
	version INTEGER NOT NULL,
	report  TEXT NOT NULL
);
CREATE INDEX states_ap ON states (ap, id);
CREATE INDEX states_at ON states (at);
CREATE TRIGGER checks_kept BEFORE UPDATE ON checks
BEGIN SELECT RAISE(ABORT, 'render checks are kept as recorded'); END;
CREATE TRIGGER checks_kept_del BEFORE DELETE ON checks
BEGIN SELECT RAISE(ABORT, 'render checks are kept as recorded'); END;
CREATE TRIGGER applies_kept BEFORE UPDATE ON applies
BEGIN SELECT RAISE(ABORT, 'applies are kept as recorded'); END;
CREATE TRIGGER applies_kept_del BEFORE DELETE ON applies
BEGIN SELECT RAISE(ABORT, 'applies are kept as recorded'); END;
`

// migrations bring an older store up to schemaVersion, one step each.
var migrations = map[int]string{
	// 0041: checks keep the UCI they checked, secrets blanked.
	1: `ALTER TABLE checks ADD COLUMN uci TEXT NOT NULL DEFAULT ''`,
	// 0068: what the manager's DHCP listeners hear.
	2: `
CREATE TABLE relay_clients (
	subnet       TEXT NOT NULL,
	mac          TEXT NOT NULL,
	relay        TEXT NOT NULL,
	first_at     TEXT NOT NULL,
	last_at      TEXT NOT NULL,
	requests     INTEGER NOT NULL,
	type         TEXT NOT NULL,
	host         TEXT NOT NULL,
	vendor_class TEXT NOT NULL,
	params       TEXT NOT NULL,
	address      TEXT NOT NULL,
	circuit      TEXT NOT NULL,
	remote       TEXT NOT NULL,
	PRIMARY KEY (subnet, mac)
);
CREATE INDEX relay_clients_last ON relay_clients (last_at);
CREATE TABLE knocks (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	first_at TEXT NOT NULL,
	last_at  TEXT NOT NULL,
	count    INTEGER NOT NULL,
	source   TEXT NOT NULL,
	sni      TEXT NOT NULL,
	versions TEXT NOT NULL,
	subject  TEXT NOT NULL
);
CREATE INDEX knocks_last ON knocks (last_at);`,
	// 0104: what people ask APs to do once.
	3: actionsTable,
	// 0104: one pending action of a kind for an AP, by the database's rule.
	4: actionsOnce,
	// 0104: one open, pending or running, so a read-back that raced the
	// AP taking it up finds it.
	5: actionsOpen,
	// 0107: an action's target, the client a disconnect is of.
	6: actionsTarget,
	// 0108: each AP's clients and traffic, a row a report.
	7: usageTable,
	// 0109: each alert that lasted, when it began and ended.
	8: alertLogTable,
	// 0110: what each client moved at each report.
	9: clientUsageTable,
	// 0110: a client's last host name on an AP, found by index.
	10: clientUsageByClient,
	// 0118: every client seen, and each attempt one made to come online.
	11: connectionsTables,
	// 0119: each AP's health at each report, and what happened to it.
	12: healthTables,
	// 0118: when an attempt began as the manager takes it, apart from when
	// its AP said, which stays what tells one attempt from another.
	13: connectionsAt,
	// 0121: what an action is asked and what it found, for a client test.
	14: actionsMore,
	// 0127: the attempts of a time, found by when they began.
	15: connectionsByTime,
	// 0135: the capture of an attempt that failed.
	16: capturesTables,
	// 0139: each asking an AP's steering made of a client.
	17: steerTable,
	// 0140: what the reports came to, an hour and a day at a time.
	18: trendTables,
	// 0141: how long each network's services took to answer, by the hour.
	19: stepTable,
	// 0153: the names people give clients.
	20: clientNamesTable,
	// 0158: what the APs' Bluetooth radios heard.
	21: bluetoothTables,
	// 0108, 0110, 0140: the times kept as text, in the form that sorts as
	// time.
	22: fixedTimes,
	// 0160: the clients heard on rogue APs.
	23: rogueClientsTable,
	// 0166: an AP's clients on each band, at each report and in its hours.
	24: usageBands,
	// 0205: the advisor's reviews and findings.
	25: adviceTables,
	// 0206: power control's steps.
	26: apcTable,
	// 0207: what each minute came to on the radios, and for their clients.
	27: minutesTables,
	// 0207: what each client said it hears of the AP (802.11k).
	28: minutesHeard,
	// 0207: the flight recorder's recordings.
	29: recordingsTables,
	// 0212: each review and finding is a folder's advisor's.
	30: adviceScope,
	// 0215: a finding resolved, and why; a review that answers a question.
	31: adviceAsked,
	// 0220: the names people give Bluetooth devices.
	32: bleNamesTable,
	// 0110: the rows in which a client gave a host name, by client.
	33: clientUsageNamed,
	// 0255: what happened to a client at an AP, as it said at once.
	34: clientEventsTable,
	35: actionsByKind,
	// 0289: why sticky asked a client to go, and the AP that heard it better.
	36: steerWhy,
	// 0323: what people ask Aeolus to do, kept, then sent on.
	37: suggestionsTable,
	// 0330: each alert's few words, kept with it.
	38: alertLogShort,
	// 0338: what more there is of a thing that happened to an AP.
	39: apEventsDetail,
	// 0339: each radio's beacons at each report, for the beacons alert's
	// half hour.
	40: beaconsTable,
	// 0351: what each minute came to on the APs' uplink ports.
	41: uplinkMinutesTable,
	// 0357: what each minute came to on the switches' ports.
	42: switchMinutesTable,
	// 0369: who acknowledged an alert, when, and their note.
	43: alertLogAck,
	// 0371: who each network's portal let on.
	44: portalSessionsTable,
	// 0372: a portal's vouchers, and which one let each client on.
	45: portalVouchersTable,
	// 0378: the hosts on the APs' own Ethernet ports.
	46: wiredHostsTable,
	// 0398: when each AP was in maintenance.
	47: spellsTable,
	// 0413: the clients the APs heard asking that were on none of their
	// networks.
	48: heardClientsTable,
	// 0490: what the radar survey heard.
	49: radarTable,
}

// fixedTimes rewrites the times kept before stamp wrote every digit, in a
// form that does not sort as time does, into the one it writes now: the
// rows of a store already in use then compare as new rows do, and no query
// has two forms to be right for. A time that has its nine digits is in that
// form already and is left, as nine in ten are from a clock that tells
// nanoseconds. Checks and applies are not rewritten: they are kept as
// recorded, and their triggers say so. Nothing compares a check's time, and
// AppliesSince reads an apply's through stamped. The list is this
// migration's, and is not added to: a table made after it has only times
// that stamp wrote in full.
var fixedTimes = func() string {
	var q strings.Builder
	for _, c := range [][2]string{
		{"aps", "seen_at"}, {"aps", "running_at"},
		{"states", "at"},
		{"usage", "at"},
		{"client_usage", "at"},
		{"client_usage_days", "host_at"},
		{"alert_log", "began"}, {"alert_log", "ended"},
		{"actions", "at"}, {"actions", "done_at"},
		{"relay_clients", "first_at"}, {"relay_clients", "last_at"},
		{"knocks", "first_at"}, {"knocks", "last_at"},
	} {
		fmt.Fprintf(&q, "UPDATE %s SET %s = %s WHERE length(%s) < %d;\n", c[0], c[1], stamped(c[1]), c[1], stampLen)
	}
	return q.String()
}()

// Results of a render check (0039).
const (
	OK      = "ok"
	Refused = "refused"
	Stale   = "stale"
)

// Seen is when an AP last called and from where, and the version it last
// said it runs.
type Seen struct {
	At        time.Time  `json:"at"`
	Source    string     `json:"source"`
	Running   *int64     `json:"running,omitempty"`
	RunningAt *time.Time `json:"running_at,omitempty"`
}

// Check is one render check. UCI is what the AP sent, secrets blanked; it is
// empty for a stale check, which will never run.
type Check struct {
	At       time.Time `json:"at"`
	Version  int64     `json:"version"`
	Hash     string    `json:"hash"`
	Result   string    `json:"result"`
	Problems []string  `json:"problems"`
	UCI      string    `json:"uci,omitempty"`
}

// Apply is one apply attempt. Checked says whether an ok render check covers
// the version and hash applied.
type Apply struct {
	At      time.Time `json:"at"`
	Version int64     `json:"version"`
	Hash    string    `json:"hash"`
	OK      bool      `json:"ok"`
	Error   string    `json:"error,omitempty"`
	Checked bool      `json:"checked"`
}

// State is one state report.
type State struct {
	At      time.Time       `json:"at"`
	Version int64           `json:"version"`
	Report  json.RawMessage `json:"report"`
}

// Latest is the newest of each record for one AP; nil where there is none.
type Latest struct {
	Seen  *Seen  `json:"seen"`
	Check *Check `json:"check"`
	Apply *Apply `json:"apply"`
	State *State `json:"state"`
}

// History is an AP's recent records, newest first.
type History struct {
	Checks  []Check `json:"checks"`
	Applies []Apply `json:"applies"`
	States  []State `json:"states"`
}

// Store is the conditions database. It is safe for concurrent use.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// Open opens or creates the store at path. now supplies record times; nil
// means time.Now.
func Open(path string, now func() time.Time) (*Store, error) {
	if now == nil {
		now = time.Now
	}
	p := (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()
	db, err := sql.Open("sqlite3", "file:"+p+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(wal)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, now: now}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// TooNew says whether the store at path was left by a newer manager than
// this one, which Open then refuses. Nothing is changed, and false where
// there is none.
func TooNew(path string) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	p := (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()
	db, err := sql.Open("sqlite3", "file:"+p+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return false, err
	}
	defer db.Close()
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return false, err
	}
	return v > schemaVersion, nil
}

// migrate brings the store's tables to this manager's schema, a version at
// a time in one transaction, and refuses a store newer than this manager
// knows: it could not read what it does not know of.
func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v > schemaVersion {
		return fmt.Errorf("conditions schema version %d is newer than this manager (%d)", v, schemaVersion)
	}
	if v == schemaVersion {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if v == 0 {
		if _, err := tx.Exec(schema); err != nil {
			return err
		}
		v = 1
	}
	for ; v < schemaVersion; v++ {
		if _, err := tx.Exec(migrations[v]); err != nil {
			return fmt.Errorf("conditions migration %d: %w", v, err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// CopyTo writes a whole copy of the store, as it stands at one moment, to
// a path there is nothing at, while the store goes on being used (0374).
// It reads all of it: of a store of gigabytes, that takes minutes.
func (s *Store) CopyTo(path string) error {
	_, err := s.db.Exec(`VACUUM INTO ?`, path)
	return err
}

// Now is the time by the store's clock, which what it records is stamped
// with.
func (s *Store) Now() time.Time { return s.now() }

// stampLayout is how a time is kept as text: in UTC, with all nine digits of
// its second's fraction, so every time is as long as every other and the
// text sorts as time does. SQLite compares these columns byte by byte.
// time.RFC3339Nano, which the store wrote before, drops the fraction's
// trailing zeros: 12:00:00Z sorted after 12:00:00.5Z, and .5Z after .51Z, so
// a look from a whole second left out the rows of that second (0108, 0110),
// and a trim to one took them. Either form reads with time.RFC3339Nano.
const stampLayout = "2006-01-02T15:04:05.000000000Z07:00"

// stampLen is how long every time so kept is.
const stampLen = len("2006-01-02T15:04:05.000000000Z")

// stamp is a time as the store keeps it: in UTC, by stampLayout.
func stamp(t time.Time) string { return t.UTC().Format(stampLayout) }

// stamped is SQL for the time kept in col, in the form stamp writes, of
// whichever form it was written in: for the migration that rewrites the
// form before, and for comparing the times of rows that may not be
// rewritten.
func stamped(col string) string {
	return "substr(" + col + ", 1, 19) || '.' || substr(rtrim(substr(" + col + ", 21), 'Z') || '000000000', 1, 9) || 'Z'"
}

// Seen records that an AP called, from source.
func (s *Store) Seen(ap hierarchy.NodeID, source string) error {
	_, err := s.db.Exec(`INSERT INTO aps (ap, seen_at, source) VALUES (?, ?, ?)
		ON CONFLICT (ap) DO UPDATE SET seen_at = excluded.seen_at, source = excluded.source`,
		string(ap), stamp(s.now()), source)
	return err
}

// Running records the version an AP says it runs.
func (s *Store) Running(ap hierarchy.NodeID, version int64) error {
	now := stamp(s.now())
	_, err := s.db.Exec(`INSERT INTO aps (ap, seen_at, source, running, running_at) VALUES (?, ?, '', ?, ?)
		ON CONFLICT (ap) DO UPDATE SET running = excluded.running, running_at = excluded.running_at`,
		string(ap), now, version, now)
	return err
}

// RecordCheck records a render check.
func (s *Store) RecordCheck(ap hierarchy.NodeID, c Check) error {
	if c.Problems == nil {
		c.Problems = []string{}
	}
	problems, err := json.Marshal(c.Problems)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO checks (ap, at, version, hash, result, problems, uci) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		string(ap), stamp(s.now()), c.Version, c.Hash, c.Result, string(problems), c.UCI)
	return err
}

// RecordApply records an apply attempt, working out whether an ok render
// check covers it, and returns what it recorded.
func (s *Store) RecordApply(ap hierarchy.NodeID, a Apply) (Apply, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM checks WHERE ap = ? AND version = ? AND hash = ? AND result = ?`,
		string(ap), a.Version, a.Hash, OK).Scan(&n)
	if err != nil {
		return Apply{}, err
	}
	a.Checked = n > 0
	a.At = s.now().UTC()
	_, err = s.db.Exec(`INSERT INTO applies (ap, at, version, hash, ok, error, checked) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		string(ap), stamp(a.At), a.Version, a.Hash, a.OK, a.Error, a.Checked)
	return a, err
}

// RecordState records a state report.
func (s *Store) RecordState(ap hierarchy.NodeID, version int64, report json.RawMessage) error {
	_, err := s.db.Exec(`INSERT INTO states (ap, at, version, report) VALUES (?, ?, ?, ?)`,
		string(ap), stamp(s.now()), version, string(report))
	return err
}

// StatesWith calls fn with every state report since since that holds text,
// oldest first, such as a client's MAC (0103): the reports are searched in
// the database, so only those are read.
func (s *Store) StatesWith(since time.Time, text string, fn func(ap hierarchy.NodeID, st State) error) error {
	rows, err := s.db.Query(`SELECT ap, at, version, report FROM states WHERE at >= ? AND instr(report, ?) > 0 ORDER BY at`, stamp(since), text)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ap, report string
		var st State
		if err := rows.Scan(&ap, stampOf(&st.At), &st.Version, &report); err != nil {
			return err
		}
		st.Report = json.RawMessage(report)
		if err := fn(hierarchy.NodeID(ap), st); err != nil {
			return err
		}
	}
	return rows.Err()
}

// TrimStates deletes state reports older than keep, what was worked out
// from them (0108, 0119, 0339), and alerts that ended before then (0109), and
// returns how many reports.
func (s *Store) TrimStates(keep time.Duration) (int64, error) {
	counts, err := s.forget(s.now().Add(-keep), agedStates...)
	if err != nil {
		return 0, err
	}
	return counts[len(counts)-1], nil
}

// Latest returns the newest record of each kind for an AP.
func (s *Store) Latest(ap hierarchy.NodeID) (Latest, error) {
	var out Latest
	seen, err := s.seen(ap)
	if err != nil {
		return out, err
	}
	out.Seen = seen
	h, err := s.History(ap, 1)
	if err != nil {
		return out, err
	}
	if len(h.Checks) > 0 {
		out.Check = &h.Checks[0]
	}
	if len(h.Applies) > 0 {
		out.Apply = &h.Applies[0]
	}
	if len(h.States) > 0 {
		out.State = &h.States[0]
	}
	return out, nil
}

// LatestState is an AP's newest state report, or nil if it has sent none.
func (s *Store) LatestState(ap hierarchy.NodeID) (*State, error) {
	var st State
	var report string
	err := s.db.QueryRow(`SELECT at, version, report FROM states WHERE ap = ? ORDER BY id DESC LIMIT 1`, string(ap)).Scan(stampOf(&st.At), &st.Version, &report)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	st.Report = json.RawMessage(report)
	return &st, nil
}

// LatestApply is an AP's newest apply report, or nil if it has sent none.
func (s *Store) LatestApply(ap hierarchy.NodeID) (*Apply, error) {
	var a Apply
	err := s.db.QueryRow(`SELECT at, version, hash, ok, error, checked FROM applies WHERE ap = ? ORDER BY id DESC LIMIT 1`, string(ap)).Scan(stampOf(&a.At), &a.Version, &a.Hash, &a.OK, &a.Error, &a.Checked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// seen is when an AP last called, from where, and the version it said it
// runs, with when: nil for one that never called.
func (s *Store) seen(ap hierarchy.NodeID) (*Seen, error) {
	var at, source string
	var running sql.NullInt64
	var runningAt sql.NullString
	err := s.db.QueryRow(`SELECT seen_at, source, running, running_at FROM aps WHERE ap = ?`, string(ap)).Scan(&at, &source, &running, &runningAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := &Seen{Source: source}
	if out.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
		return nil, err
	}
	if running.Valid {
		v := running.Int64
		out.Running = &v
	}
	if runningAt.Valid {
		t, err := time.Parse(time.RFC3339Nano, runningAt.String)
		if err != nil {
			return nil, err
		}
		out.RunningAt = &t
	}
	return out, nil
}

// applyCols and stateCols are the columns an apply and a state report are
// read by, in the order applyRow and stateRow scan them.
const (
	applyCols = `at, version, hash, ok, error, checked`
	stateCols = `at, version, report`
)

// applyRow reads one apply, selected by applyCols.
func applyRow(rows *sql.Rows) (Apply, error) {
	var a Apply
	err := rows.Scan(stampOf(&a.At), &a.Version, &a.Hash, &a.OK, &a.Error, &a.Checked)
	return a, err
}

// stateRow reads one state report, selected by stateCols.
func stateRow(rows *sql.Rows) (State, error) {
	var st State
	var report string
	err := rows.Scan(stampOf(&st.At), &st.Version, &report)
	st.Report = json.RawMessage(report)
	return st, err
}

// History returns an AP's newest records of each kind, up to limit each.
func (s *Store) History(ap hierarchy.NodeID, limit int) (History, error) {
	var h History
	rows, err := s.db.Query(`SELECT at, version, hash, result, problems, uci FROM checks WHERE ap = ? ORDER BY id DESC LIMIT ?`, string(ap), limit)
	h.Checks, err = collect(rows, err, func(rows *sql.Rows) (Check, error) {
		var c Check
		var problems string
		if err := rows.Scan(stampOf(&c.At), &c.Version, &c.Hash, &c.Result, &problems, &c.UCI); err != nil {
			return c, err
		}
		return c, json.Unmarshal([]byte(problems), &c.Problems)
	})
	if err != nil {
		return h, err
	}
	rows, err = s.db.Query(`SELECT `+applyCols+` FROM applies WHERE ap = ? ORDER BY id DESC LIMIT ?`, string(ap), limit)
	if h.Applies, err = collect(rows, err, applyRow); err != nil {
		return h, err
	}
	rows, err = s.db.Query(`SELECT `+stateCols+` FROM states WHERE ap = ? ORDER BY id DESC LIMIT ?`, string(ap), limit)
	h.States, err = collect(rows, err, stateRow)
	return h, err
}
