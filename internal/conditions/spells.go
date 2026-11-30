package conditions

import (
	"database/sql"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// When each AP was in maintenance (0218), or in a test window (0344), as
// the manager saw it begin and end (0398). Its folders say only whether it
// is in one now, and a window that ends itself puts their fields back as
// they were; an alert that stands on what happened while it was on is told
// from one of now by this.

// Spell is one such stretch of an AP's: when the manager first saw it in
// maintenance and when it first saw it out again, nil while it lasts;
// whether it held still, a test window; and what its folders said it was
// for.
type Spell struct {
	AP    hierarchy.NodeID
	Began time.Time
	Ended *time.Time
	Held  bool
	Why   string
}

const spellsTable = `
CREATE TABLE maintenance_spells (
	ap    TEXT NOT NULL,
	began TEXT NOT NULL,
	ended TEXT,
	held  INTEGER NOT NULL DEFAULT 0,
	why   TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (ap, began)
) WITHOUT ROWID;
`

// SpellsSince is an AP's spells of maintenance that went on at some time
// since a time: those open, and those that ended since (0414).
func (s *Store) SpellsSince(ap hierarchy.NodeID, since time.Time) ([]Spell, error) {
	rows, err := s.db.Query(`SELECT ap, began, ended, held, why FROM maintenance_spells WHERE ap = ? AND (ended IS NULL OR ended >= ?) ORDER BY began`,
		string(ap), stamp(since))
	return collect(rows, err, scanSpell)
}

// BeginSpell keeps that an AP's maintenance began, once.
func (s *Store) BeginSpell(sp Spell) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO maintenance_spells (ap, began, held, why) VALUES (?, ?, ?, ?)`,
		string(sp.AP), stamp(sp.Began), sp.Held, sp.Why)
	return err
}

// EndSpell keeps that the maintenance of ap that began at began ended at at.
func (s *Store) EndSpell(ap hierarchy.NodeID, began, at time.Time) error {
	_, err := s.db.Exec(`UPDATE maintenance_spells SET ended = ? WHERE ap = ? AND began = ? AND ended IS NULL`, stamp(at), string(ap), stamp(began))
	return err
}

// OpenSpells is every spell that has not ended, an AP's latest where it
// has more than one.
func (s *Store) OpenSpells() ([]Spell, error) {
	rows, err := s.db.Query(`SELECT ap, began, ended, held, why FROM maintenance_spells WHERE ended IS NULL ORDER BY ap, began`)
	return collect(rows, err, scanSpell)
}

// SpellAt is the spell of ap that at falls in, with slack either side: the
// manager sees one begin and end at its next look, a minute apart. False
// where at is in none.
func (s *Store) SpellAt(ap hierarchy.NodeID, at time.Time, slack time.Duration) (Spell, bool, error) {
	rows, err := s.db.Query(`SELECT ap, began, ended, held, why FROM maintenance_spells WHERE ap = ? AND began <= ? ORDER BY began DESC LIMIT 1`,
		string(ap), stamp(at.Add(slack)))
	got, err := collect(rows, err, scanSpell)
	if err != nil || len(got) == 0 {
		return Spell{}, false, err
	}
	sp := got[0]
	if sp.Ended != nil && at.After(sp.Ended.Add(slack)) {
		return Spell{}, false, nil
	}
	return sp, true, nil
}

func scanSpell(rows *sql.Rows) (Spell, error) {
	var sp Spell
	err := rows.Scan(&sp.AP, stampOf(&sp.Began), stampOrNil(&sp.Ended), &sp.Held, &sp.Why)
	return sp, err
}
