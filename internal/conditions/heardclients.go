package conditions

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// heardClientsTable is the clients the APs heard asking that were on none of
// their networks (0413): a device that asks for one of their networks and
// never joins, one set up with a name none of them has, or one that only
// looks around. A row is one asking of one client as one AP heard it, by
// when it began (the AP's clock, in ms), as its reports say it: the last
// time it was heard, how many probe requests, the network of the AP's it
// named (empty for none), the other names it asked for (a JSON array), whether
// it asked for any network, and the band, channel and signal it was last
// heard on, and the best signal. It is kept as long as the clients'
// attempts are, from when it was last heard.
const heardClientsTable = `
CREATE TABLE heard_clients (
	ap      TEXT NOT NULL,
	mac     TEXT NOT NULL,
	first   INTEGER NOT NULL,
	last    INTEGER NOT NULL,
	count   INTEGER NOT NULL,
	network TEXT NOT NULL,
	ssids   TEXT NOT NULL,
	any     INTEGER NOT NULL,
	band    TEXT NOT NULL,
	channel INTEGER,
	signal  INTEGER,
	best    INTEGER,
	PRIMARY KEY (ap, mac, first)
);
CREATE INDEX heard_clients_last ON heard_clients (last);
CREATE INDEX heard_clients_mac ON heard_clients (mac);`

// HeardSeen is one client an AP's report says it heard asking (0413), as
// that report says it.
type HeardSeen struct {
	MAC     string    `json:"mac"`
	Network string    `json:"network,omitempty"`
	SSIDs   []string  `json:"ssids"`
	Any     bool      `json:"any,omitempty"`
	Band    string    `json:"band"`
	Channel *int      `json:"channel,omitempty"`
	Signal  *int      `json:"signal,omitempty"`
	Best    *int      `json:"best,omitempty"`
	Count   int       `json:"count"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
}

// HeardRow is one asking of one client as one AP heard it, as it is kept.
type HeardRow struct {
	AP hierarchy.NodeID `json:"ap"`
	HeardSeen
}

const seeHeard = `
INSERT INTO heard_clients (ap, mac, first, last, count, network, ssids, any, band, channel, signal, best)
VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12)
ON CONFLICT (ap, mac, first) DO UPDATE SET
	last = max(last, excluded.last),
	count = max(count, excluded.count),
	network = CASE WHEN excluded.network != '' THEN excluded.network ELSE network END,
	ssids = CASE WHEN excluded.last >= last THEN excluded.ssids ELSE ssids END,
	any = max(any, excluded.any),
	band = CASE WHEN excluded.last >= last THEN excluded.band ELSE band END,
	channel = CASE WHEN excluded.last >= last THEN excluded.channel ELSE channel END,
	signal = CASE WHEN excluded.last >= last THEN excluded.signal ELSE signal END,
	best = CASE WHEN best IS NULL OR (excluded.best IS NOT NULL AND excluded.best > best) THEN excluded.best ELSE best END`

// SeeHeard takes in the clients an AP's report says it heard asking: each
// asking a row, made new or brought up to what the report says of it.
func (s *Store) SeeHeard(ap hierarchy.NodeID, list []HeardSeen) error {
	if len(list) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, h := range list {
		ssids := h.SSIDs
		if ssids == nil {
			ssids = []string{}
		}
		names, err := json.Marshal(ssids)
		if err != nil {
			return err
		}
		any := 0
		if h.Any {
			any = 1
		}
		if _, err := tx.Exec(seeHeard, string(ap), h.MAC, h.First.UnixMilli(), h.Last.UnixMilli(), h.Count, h.Network, string(names), any, h.Band,
			nullInt(h.Channel), nullInt(h.Signal), nullInt(h.Best)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// nullInt is an int that may not be known, as the store takes it.
func nullInt(v *int) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*v), Valid: true}
}

// heardSince reads what aps heard since a time by heard_clients_last. The
// +ap keeps SQLite from the primary key (ap, mac, first): by that it reads
// every row an AP has kept, a week of them, to keep the last day's. On the
// lab's manager that was 4.5 s a call, where by time it is 8 ms (2026-12-10).
const heardSince = `SELECT ap, mac, first, last, count, network, ssids, any, band, channel, signal, best FROM heard_clients
		WHERE +ap IN (SELECT value FROM json_each(?1)) AND last >= ?2 ORDER BY last DESC, mac, ap LIMIT ?3`

// HeardClients is what aps heard of clients asking (0413) since a time, the
// latest heard first, at most limit.
func (s *Store) HeardClients(aps []hierarchy.NodeID, since time.Time, limit int) ([]HeardRow, error) {
	ids, err := json.Marshal(aps)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(heardSince, string(ids), since.UnixMilli(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HeardRow{}
	for rows.Next() {
		var h HeardRow
		var names string
		var any int
		var channel, signal, best sql.NullInt64
		if err := rows.Scan(&h.AP, &h.MAC, msOf(&h.First), msOf(&h.Last), &h.Count, &h.Network, &names, &any, &h.Band, &channel, &signal, &best); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(names), &h.SSIDs) != nil || h.SSIDs == nil {
			h.SSIDs = []string{}
		}
		h.Any = any == 1
		h.Channel, h.Signal, h.Best = intOf(channel), intOf(signal), intOf(best)
		out = append(out, h)
	}
	return out, rows.Err()
}

// intOf is a kept int that may be null.
func intOf(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}
