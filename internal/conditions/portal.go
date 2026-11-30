package conditions

import (
	"database/sql"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A network's guest portal (0371): who its APs let on. A network is its ID
// and the Services folder it is defined in; a client is its MAC there. An
// AP says whom it let on, and until when; the manager keeps it for the
// network's other APs, so a client let on at one is let on at all, and for
// a person to see and to end.
const portalSessionsTable = `
CREATE TABLE portal_sessions (
	folder   TEXT NOT NULL,
	network  TEXT NOT NULL,
	mac      TEXT NOT NULL,
	ap       TEXT NOT NULL,
	at       INTEGER NOT NULL,
	until    INTEGER NOT NULL,
	ended_by TEXT NOT NULL DEFAULT '',
	ended_at INTEGER,
	PRIMARY KEY (folder, network, mac)
);
CREATE INDEX portal_sessions_until ON portal_sessions (until);`

// PortalSession is one client let on to a network by its portal: by which
// AP, when, and until when; and, where a person ended it sooner, who and
// when.
type PortalSession struct {
	Folder  hierarchy.NodeID `json:"folder"`
	Network string           `json:"network"`
	MAC     string           `json:"mac"`
	AP      hierarchy.NodeID `json:"ap"`
	At      time.Time        `json:"at"`
	Until   time.Time        `json:"until"`
	EndedBy string           `json:"ended_by,omitempty"`
	EndedAt *time.Time       `json:"ended_at,omitempty"`
	// Voucher is the voucher that let it on, by its ID, on a network
	// whose portal takes them (0372).
	Voucher string `json:"voucher,omitempty"`
}

// LetOn keeps that an AP let a client on, and says whether that changed
// who is let on. A client let on already is let on until the later of the
// two times. One a person ended stays ended, whatever an AP still holds of
// it, until the client agrees again after that.
func (s *Store) LetOn(p PortalSession) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	changed, err := portalLetOn(tx, p)
	if err != nil || !changed {
		return false, err
	}
	return true, tx.Commit()
}

// portalLetOn is LetOn within a transaction, which its caller ends.
func portalLetOn(tx *sql.Tx, p PortalSession) (bool, error) {
	var until int64
	var ended sql.NullInt64
	err := tx.QueryRow(`SELECT until, ended_at FROM portal_sessions WHERE folder = ? AND network = ? AND mac = ?`,
		string(p.Folder), p.Network, p.MAC).Scan(&until, &ended)
	switch {
	case err == sql.ErrNoRows:
		_, err = tx.Exec(`INSERT INTO portal_sessions (folder, network, mac, ap, at, until, voucher) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			string(p.Folder), p.Network, p.MAC, string(p.AP), p.At.Unix(), p.Until.Unix(), p.Voucher)
	case err != nil:
		return false, err
	case ended.Valid && p.At.Unix() <= ended.Int64:
		return false, nil
	case !ended.Valid && p.Until.Unix() <= until:
		return false, nil
	default:
		_, err = tx.Exec(`UPDATE portal_sessions SET ap = ?, at = ?, until = ?, voucher = ?, ended_by = '', ended_at = NULL WHERE folder = ? AND network = ? AND mac = ?`,
			string(p.AP), p.At.Unix(), p.Until.Unix(), p.Voucher, string(p.Folder), p.Network, p.MAC)
	}
	return err == nil, err
}

// PortalLive is who is let on to a network at now, by MAC.
func (s *Store) PortalLive(folder hierarchy.NodeID, network string, now time.Time) ([]PortalSession, error) {
	return s.portalSessions(`folder = ? AND network = ? AND until > ? AND ended_at IS NULL`, string(folder), network, now.Unix())
}

// PortalSessions is every client let on to a network since a time, by MAC:
// those still let on, and those whose time ran out or a person ended.
func (s *Store) PortalSessions(folder hierarchy.NodeID, network string, since time.Time) ([]PortalSession, error) {
	return s.portalSessions(`folder = ? AND network = ? AND until > ?`, string(folder), network, since.Unix())
}

// portalSessions reads the portal sessions a condition names.
func (s *Store) portalSessions(where string, args ...any) ([]PortalSession, error) {
	rows, err := s.db.Query(`SELECT folder, network, mac, ap, at, until, ended_by, ended_at, voucher FROM portal_sessions WHERE `+where+` ORDER BY mac`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PortalSession{}
	for rows.Next() {
		var p PortalSession
		var folder, ap string
		var at, until int64
		var ended sql.NullInt64
		if err := rows.Scan(&folder, &p.Network, &p.MAC, &ap, &at, &until, &p.EndedBy, &ended, &p.Voucher); err != nil {
			return nil, err
		}
		p.Folder, p.AP, p.At, p.Until = hierarchy.NodeID(folder), hierarchy.NodeID(ap), time.Unix(at, 0).UTC(), time.Unix(until, 0).UTC()
		if ended.Valid {
			t := time.Unix(ended.Int64, 0).UTC()
			p.EndedAt = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// EndPortalSession ends a client's time on a network now, by a person, and
// says whether there was one to end.
func (s *Store) EndPortalSession(folder hierarchy.NodeID, network, mac, by string, now time.Time) (bool, error) {
	res, err := s.db.Exec(`UPDATE portal_sessions SET ended_by = ?, ended_at = ? WHERE folder = ? AND network = ? AND mac = ? AND until > ? AND ended_at IS NULL`,
		by, now.Unix(), string(folder), network, mac, now.Unix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// PrunePortalSessions drops those whose time ran out before a time.
func (s *Store) PrunePortalSessions(before time.Time) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM portal_sessions WHERE until < ?`, before.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
