package conditions

import "time"

// aging is a table whose rows are forgotten once they are old enough: the
// column that says when a row is from, and how the store keeps a time
// there. That way is part of the rule, and a test holds it to the column's
// type, because a cut of the wrong kind forgets everything or nothing: in
// SQLite every number sorts before every text.
type aging struct {
	table, column string
	kept          timeKept
}

// timeKept is how a column keeps a time: one of the store's three ways.
type timeKept int

const (
	asStamp   timeKept = iota // RFC 3339 text, as stamp writes it
	asMillis                  // milliseconds since 1970
	asSeconds                 // seconds since 1970
)

// of is a time as a column of this kind keeps it.
func (k timeKept) of(t time.Time) any {
	switch k {
	case asMillis:
		return t.UnixMilli()
	case asSeconds:
		return t.Unix()
	}
	return stamp(t)
}

// What ages out together, each list forgotten by the function named: the
// last of a list is the one its function counts.
var (
	// TrimStates: the state reports, what was worked out from them (0108,
	// 0119, 0339, 0490), the alerts that ended (0109), and the maintenance that
	// did (0398). The states come last: theirs is the count said.
	agedStates = []aging{
		{"health", "at", asMillis}, {"beacons", "at", asMillis}, {"radar_looks", "at", asSeconds}, {"usage", "at", asStamp}, {"client_usage", "at", asStamp},
		{"alert_log", "ended", asStamp}, {"maintenance_spells", "ended", asStamp}, {"states", "at", asStamp},
	}
	// TrimConnections: the clients' attempts, and what is kept as long: what
	// steering asked (0139), what happened to the APs (0119), the captures
	// (0135), what the Bluetooth radios heard (0158), the clients heard on
	// rogues (0160), what happened to clients at the APs (0255), the hosts
	// on the APs' own ports (0378), and the clients heard asking (0413).
	agedConnections = []aging{
		{"steer_events", "at", asMillis}, {"ap_events", "at", asMillis}, {"captures", "at", asMillis},
		{"ble_seen", "slot", asSeconds}, {"ble_rotating", "slot", asSeconds}, {"ble_devices", "last_at", asSeconds},
		{"rogue_clients", "last_at", asMillis}, {"client_events", "at", asMillis}, {"wired_hosts", "last_seen", asMillis},
		{"heard_clients", "last", asMillis}, {"connections", "at", asMillis},
	}
	// TrimTrends: the hours and days (0140, 0141).
	agedTrends = []aging{
		{"usage_hours", "hour", asSeconds}, {"client_usage_days", "day", asSeconds}, {"health_hours", "hour", asSeconds}, {"step_hours", "hour", asSeconds},
	}
	agedAPC           = aging{"apc_events", "at", asStamp}         // PruneAPCEvents (0206)
	agedRadioMinutes  = aging{"radio_minutes", "at", asStamp}      // PruneMinutes (0207)
	agedClientMinutes = aging{"client_minutes", "at", asStamp}     // PruneMinutes
	agedUplinkMinutes = aging{"uplink_minutes", "at", asStamp}     // PruneUplinkMinutes (0351)
	agedSwitchMinutes = aging{"switch_minutes", "at", asStamp}     // PruneSwitchMinutes (0357)
	agedRecordings    = aging{"recordings", "at", asStamp}         // PruneRecordings (0207)
	agedRelayClients  = aging{"relay_clients", "last_at", asStamp} // TrimRelayClients (0068)
)

// forget deletes the rows of each table that are from before cut, and says
// how many of each: of those before one that failed, where one does.
func (s *Store) forget(cut time.Time, tables ...aging) ([]int64, error) {
	counts := make([]int64, 0, len(tables))
	for _, a := range tables {
		res, err := s.db.Exec(`DELETE FROM `+a.table+` WHERE `+a.column+` < ?`, a.kept.of(cut))
		if err != nil {
			return counts, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return counts, err
		}
		counts = append(counts, n)
	}
	return counts, nil
}

// forgetOne is forget of one table.
func (s *Store) forgetOne(cut time.Time, table aging) (int64, error) {
	counts, err := s.forget(cut, table)
	if err != nil {
		return 0, err
	}
	return counts[0], nil
}
