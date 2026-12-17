package conditions

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// ClientDetails is just what the on-now list needs from the client book
// and the attempts in the requested window. Attempts are scoped by the
// AP of each attempt, never the client's all-time counters.
type ClientDetails struct {
	Name, Host          string
	FirstSeen, LastSeen time.Time
	Attempts, Failed    int
}

// RadioWindow lets Overview reduce one band's recent samples in the
// same snapshot as the reports. The samples are streamed in time order
// per radio, without the packet counters or any clients' minute history.
type RadioWindow struct {
	Band        string
	From, Until time.Time
	Visit       func(RadioMinute)
}

// ClientSnapshot reads the latest reports and the details of the MACs
// visit selects in one read transaction (0445). The indexed lookup by
// (ap,id) avoids walking report history. A missing report, a bad timestamp
// and a good report listing nobody are three different answers.
func (s *Store) ClientSnapshot(ctx context.Context, aps []hierarchy.NodeID, since, until time.Time,
	visit func(hierarchy.NodeID, Latest, bool) []string, radios *RadioWindow) (map[string]ClientDetails, error) {
	ids, err := json.Marshal(aps)
	if err != nil {
		return nil, err
	}
	// The store normally begins IMMEDIATE. A read-only snapshot lets
	// incoming reports keep writing while the fleet is read.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT a.value, coalesce(p.seen_at,''), p.running, coalesce(s.at,''), coalesce(s.report,'')
		FROM json_each(?) a
		LEFT JOIN aps p ON p.ap=a.value
		LEFT JOIN states s ON s.id=(SELECT id FROM states WHERE ap=a.value ORDER BY id DESC LIMIT 1)`, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var macs []string
	for rows.Next() {
		var ap hierarchy.NodeID
		var seen, at string
		var report []byte
		var running *int64
		if err := rows.Scan(&ap, &seen, &running, &at, &report); err != nil {
			return nil, err
		}
		var l Latest
		var bad bool
		if seen != "" {
			t, e := time.Parse(time.RFC3339Nano, seen)
			bad = e != nil
			l.Seen = &Seen{At: t, Running: running}
		}
		if at != "" {
			t, e := time.Parse(time.RFC3339Nano, at)
			bad = bad || e != nil
			l.State = &State{At: t, Report: report}
		}
		macs = append(macs, visit(ap, l, bad)...)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[string]ClientDetails{}
	if radios != nil && radios.Band != "" {
		samples, err := tx.QueryContext(ctx, `SELECT ap,radio,at,channel,busy,busy_max,noise FROM radio_minutes
			WHERE ap IN (SELECT value FROM json_each(?)) AND band=? AND at>=? AND at<=?
			ORDER BY ap,radio,at`, string(ids), radios.Band, stamp(radios.From), stamp(radios.Until))
		if err != nil {
			return nil, err
		}
		defer samples.Close()
		for samples.Next() {
			m := RadioMinute{Band: radios.Band}
			if err := samples.Scan(&m.AP, &m.Radio, stampOf(&m.At), &m.Channel, &m.Busy, &m.BusyMax, &m.Noise); err != nil {
				return nil, err
			}
			radios.Visit(m)
		}
		if err := samples.Err(); err != nil {
			return nil, err
		}
	}
	if len(macs) == 0 {
		return out, nil
	}
	keys, err := json.Marshal(macs)
	if err != nil {
		return nil, err
	}
	// Only the names of clients last seen in scope may be used, including
	// in the search and sort. No global 500-client page is involved.
	details, err := tx.QueryContext(ctx, `WITH scope AS (SELECT value FROM json_each(?1)),
		wanted AS (SELECT DISTINCT value AS mac FROM json_each(?2)),
		recent AS (SELECT mac,count(*) AS attempts,sum(outcome='failed') AS failed FROM connections
			WHERE at>=?3 AND at<?4 AND ap IN scope AND mac IN (SELECT mac FROM wanted) GROUP BY mac)
		SELECT w.mac,coalesce(n.name,''),coalesce(c.host,''),coalesce(c.first_seen,0),coalesce(c.last_seen,0),
			coalesce(r.attempts,0),coalesce(r.failed,0)
		FROM wanted w LEFT JOIN clients c ON c.mac=w.mac AND c.ap IN scope
		LEFT JOIN client_names n ON n.mac=c.mac LEFT JOIN recent r ON r.mac=w.mac`,
		string(ids), string(keys), since.UnixMilli(), until.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer details.Close()
	for details.Next() {
		var mac string
		var d ClientDetails
		var first, last int64
		if err := details.Scan(&mac, &d.Name, &d.Host, &first, &last, &d.Attempts, &d.Failed); err != nil {
			return nil, err
		}
		if first > 0 {
			d.FirstSeen = time.UnixMilli(first).UTC()
			d.LastSeen = time.UnixMilli(last).UTC()
		}
		out[mac] = d
	}
	return out, details.Err()
}
