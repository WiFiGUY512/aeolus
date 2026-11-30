package conditions

import (
	"database/sql"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A portal's vouchers (0372): codes a person makes for a network, each
// good for so many minutes from its first use, on so many devices, and not
// at all once its own time to be first used has run out. The APs check a
// code themselves; the manager keeps the vouchers, counts each one's
// devices across the APs, and is where one is revoked.
const portalVouchersTable = `
CREATE TABLE portal_vouchers (
	id         TEXT PRIMARY KEY,
	folder     TEXT NOT NULL,
	network    TEXT NOT NULL,
	code       TEXT NOT NULL,
	minutes    INTEGER NOT NULL,
	devices    INTEGER NOT NULL,
	expires    INTEGER NOT NULL,
	note       TEXT NOT NULL DEFAULT '',
	made_by    TEXT NOT NULL,
	made_at    INTEGER NOT NULL,
	started    INTEGER,
	revoked_by TEXT NOT NULL DEFAULT '',
	revoked_at INTEGER
);
CREATE UNIQUE INDEX portal_vouchers_code ON portal_vouchers (folder, network, code);
ALTER TABLE portal_sessions ADD COLUMN voucher TEXT NOT NULL DEFAULT '';`

// PortalVoucher is one voucher: its code; the minutes it is good for, from
// its first use; how many devices may use it; when it stops being usable
// if it was never used; a person's note; who made it and when; when it was
// first used; the MACs that used it; and, where a person revoked it, who
// and when.
type PortalVoucher struct {
	ID        string           `json:"id"`
	Folder    hierarchy.NodeID `json:"folder"`
	Network   string           `json:"network"`
	Code      string           `json:"code"`
	Minutes   int              `json:"minutes"`
	Devices   int              `json:"devices"`
	Expires   time.Time        `json:"expires"`
	Note      string           `json:"note,omitempty"`
	MadeBy    string           `json:"made_by"`
	MadeAt    time.Time        `json:"made_at"`
	Started   *time.Time       `json:"started,omitempty"`
	Used      []string         `json:"used"`
	RevokedBy string           `json:"revoked_by,omitempty"`
	RevokedAt *time.Time       `json:"revoked_at,omitempty"`
}

// Ends is when the voucher lets no one on any longer, as it stands: the end
// of its minutes once it was used, the end of its time to be first used
// until then, and when it was revoked, if it was.
func (v PortalVoucher) Ends() time.Time {
	end := v.Expires
	if v.Started != nil {
		end = v.Started.Add(time.Duration(v.Minutes) * time.Minute)
	}
	if v.RevokedAt != nil && v.RevokedAt.Before(end) {
		end = *v.RevokedAt
	}
	return end
}

// AddVouchers keeps new vouchers, all or none.
func (s *Store) AddVouchers(vs []PortalVoucher) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, v := range vs {
		if _, err := tx.Exec(`INSERT INTO portal_vouchers (id, folder, network, code, minutes, devices, expires, note, made_by, made_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			v.ID, string(v.Folder), v.Network, v.Code, v.Minutes, v.Devices, v.Expires.Unix(), v.Note, v.MadeBy, v.MadeAt.Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PortalVouchers is a network's vouchers, the latest made first, each with
// the MACs that used it.
func (s *Store) PortalVouchers(folder hierarchy.NodeID, network string) ([]PortalVoucher, error) {
	rows, err := s.db.Query(`SELECT id, code, minutes, devices, expires, note, made_by, made_at, started, revoked_by, revoked_at FROM portal_vouchers
		WHERE folder = ? AND network = ? ORDER BY made_at DESC, id`, string(folder), network)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PortalVoucher{}
	at := map[string]int{}
	for rows.Next() {
		v := PortalVoucher{Folder: folder, Network: network, Used: []string{}}
		var expires, made int64
		var started, revoked sql.NullInt64
		if err := rows.Scan(&v.ID, &v.Code, &v.Minutes, &v.Devices, &expires, &v.Note, &v.MadeBy, &made, &started, &v.RevokedBy, &revoked); err != nil {
			return nil, err
		}
		v.Expires, v.MadeAt = time.Unix(expires, 0).UTC(), time.Unix(made, 0).UTC()
		if started.Valid {
			t := time.Unix(started.Int64, 0).UTC()
			v.Started = &t
		}
		if revoked.Valid {
			t := time.Unix(revoked.Int64, 0).UTC()
			v.RevokedAt = &t
		}
		at[v.ID] = len(out)
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	used, err := s.db.Query(`SELECT voucher, mac FROM portal_sessions WHERE folder = ? AND network = ? AND voucher != '' ORDER BY at, mac`, string(folder), network)
	if err != nil {
		return nil, err
	}
	defer used.Close()
	for used.Next() {
		var id, mac string
		if err := used.Scan(&id, &mac); err != nil {
			return nil, err
		}
		if i, ok := at[id]; ok {
			out[i].Used = append(out[i].Used, mac)
		}
	}
	return out, used.Err()
}

// LetOnByVoucher keeps that an AP let a client on by a voucher (0372),
// which the AP checked itself: the manager checks it again, across the
// APs. refused says the voucher lets this client on no longer, or never
// did: it is not the network's, was revoked, ran out, or has its devices
// already, of which this is not one. A first use starts the voucher's
// minutes, and no client of it is on past their end.
func (s *Store) LetOnByVoucher(p PortalSession) (changed, refused bool, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback()
	var minutes, devices int
	var expires int64
	var started, revoked sql.NullInt64
	err = tx.QueryRow(`SELECT minutes, devices, expires, started, revoked_at FROM portal_vouchers WHERE id = ? AND folder = ? AND network = ?`,
		p.Voucher, string(p.Folder), p.Network).Scan(&minutes, &devices, &expires, &started, &revoked)
	if err == sql.ErrNoRows || (err == nil && revoked.Valid) {
		return false, true, nil
	}
	if err != nil {
		return false, false, err
	}
	begun := p.At.Unix()
	if started.Valid {
		begun = started.Int64
	} else if p.At.Unix() >= expires {
		return false, true, nil
	}
	end := begun + int64(minutes)*60
	if p.At.Unix() >= end {
		return false, true, nil
	}
	var others int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM portal_sessions WHERE folder = ? AND network = ? AND voucher = ? AND mac != ?`,
		string(p.Folder), p.Network, p.Voucher, p.MAC).Scan(&others); err != nil {
		return false, false, err
	}
	if others >= devices {
		return false, true, nil
	}
	if p.Until.Unix() > end {
		p.Until = time.Unix(end, 0)
	}
	changed, err = portalLetOn(tx, p)
	if err != nil {
		return false, false, err
	}
	if !started.Valid {
		if _, err := tx.Exec(`UPDATE portal_vouchers SET started = ? WHERE id = ?`, begun, p.Voucher); err != nil {
			return false, false, err
		}
		changed = true
	}
	if !changed {
		return false, false, nil
	}
	return true, false, tx.Commit()
}

// RevokeVoucher revokes a voucher now, by a person: it lets no one on any
// longer, and those it let on are off. It says whether there was one to
// revoke.
func (s *Store) RevokeVoucher(folder hierarchy.NodeID, network, id, by string, now time.Time) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE portal_vouchers SET revoked_by = ?, revoked_at = ? WHERE id = ? AND folder = ? AND network = ? AND revoked_at IS NULL`,
		by, now.Unix(), id, string(folder), network)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE portal_sessions SET ended_by = ?, ended_at = ? WHERE folder = ? AND network = ? AND voucher = ? AND until > ? AND ended_at IS NULL`,
		by, now.Unix(), string(folder), network, id, now.Unix()); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// PrunePortalVouchers drops the vouchers that let no one on since before a
// time: used up, never used in their time, or revoked.
func (s *Store) PrunePortalVouchers(before time.Time) (int64, error) {
	b := before.Unix()
	res, err := s.db.Exec(`DELETE FROM portal_vouchers WHERE (revoked_at IS NOT NULL AND revoked_at < ?)
		OR (started IS NOT NULL AND started + minutes * 60 < ?) OR (started IS NULL AND expires < ?)`, b, b, b)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
