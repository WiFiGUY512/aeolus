package conditions

import (
	"encoding/json"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// wiredHostsTable is the hosts on the APs' own Ethernet ports (0378): a
// device plugged into an AP's spare port, as the bridge the port is in
// learned it. A host is one MAC on one VLAN at one AP (a VLAN of 0 is a
// bridge without them); port is where it was last heard there, here whether
// the AP's latest report lists it. It is kept as long as the clients'
// attempts are, from when it was last heard.
const wiredHostsTable = `
CREATE TABLE wired_hosts (
	ap         TEXT NOT NULL,
	mac        TEXT NOT NULL,
	vlan       INTEGER NOT NULL,
	port       TEXT NOT NULL,
	first_seen INTEGER NOT NULL,
	last_seen  INTEGER NOT NULL,
	here       INTEGER NOT NULL,
	PRIMARY KEY (ap, mac, vlan)
);
CREATE INDEX wired_hosts_mac ON wired_hosts (mac);
CREATE INDEX wired_hosts_last ON wired_hosts (last_seen);`

// WiredSeen is one host an AP's report lists on one of its ports: Ago is
// how long before the report it was last heard.
type WiredSeen struct {
	Port string
	MAC  string
	VLAN int
	Ago  time.Duration
}

// WiredHost is a host on an AP's port as it is kept, with what else the
// store knows of its MAC: the name a person gave it (0153), and, where it
// was ever a Wi-Fi client, the name it gave of itself, its address, and
// when and where it was last one.
type WiredHost struct {
	AP        hierarchy.NodeID `json:"ap"`
	MAC       string           `json:"mac"`
	VLAN      int              `json:"vlan"`
	Port      string           `json:"port"`
	FirstSeen time.Time        `json:"first_seen"`
	LastSeen  time.Time        `json:"last_seen"`
	Here      bool             `json:"here"`
	Name      string           `json:"name,omitempty"`
	Host      string           `json:"host,omitempty"`
	Address   string           `json:"address,omitempty"`
	WiFiAP    hierarchy.NodeID `json:"wifi_ap,omitempty"`
	WiFiSeen  time.Time        `json:"wifi_seen,omitzero"`
}

const seeWired = `
INSERT INTO wired_hosts (ap, mac, vlan, port, first_seen, last_seen, here) VALUES (?1, ?2, ?3, ?4, ?5, ?5, 1)
ON CONFLICT (ap, mac, vlan) DO UPDATE SET
	port = CASE WHEN excluded.last_seen >= last_seen THEN excluded.port ELSE port END,
	last_seen = max(last_seen, excluded.last_seen),
	here = 1`

// SeeWired takes in the hosts an AP's report lists on its ports: each is
// one more seen, or seen again, and those the AP listed before and does not
// now are no longer there. An empty list says none is. ports is the ports
// the report says the AP has: the hosts kept of a port that is none of
// them go with it, as those of a device the AP once took for a port. No
// ports said forgets none.
func (s *Store) SeeWired(ap hierarchy.NodeID, list []WiredSeen, ports []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE wired_hosts SET here = 0 WHERE ap = ? AND here = 1`, string(ap)); err != nil {
		return err
	}
	if len(ports) > 0 {
		names, err := json.Marshal(ports)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM wired_hosts WHERE ap = ?1 AND port NOT IN (SELECT value FROM json_each(?2))`, string(ap), string(names)); err != nil {
			return err
		}
	}
	now := s.now()
	for _, h := range list {
		if _, err := tx.Exec(seeWired, string(ap), h.MAC, h.VLAN, h.Port, now.Add(-h.Ago).UnixMilli()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// WiredHosts lists the hosts on the ports of aps, those there now first and
// then the latest heard, that match find where it is not empty: part of a
// MAC, the name a person gave it, the name or address it had as a Wi-Fi
// client, or a port's whole name. It returns at most limit from offset, and
// how many there are in all, and how many of those are there now.
func (s *Store) WiredHosts(aps []hierarchy.NodeID, find string, limit, offset int) ([]WiredHost, int, int, error) {
	ids, err := json.Marshal(aps)
	if err != nil {
		return nil, 0, 0, err
	}
	const where = ` FROM wired_hosts w LEFT JOIN client_names n ON n.mac = w.mac LEFT JOIN clients c ON c.mac = w.mac
		WHERE w.ap IN (SELECT value FROM json_each(?1))
		AND (?2 = '' OR instr(w.mac, ?2) > 0 OR instr(n.folded, ?2) > 0 OR instr(lower(c.host), ?2) > 0 OR instr(c.address, ?2) > 0 OR w.port = ?2)`
	var total, here int
	if err := s.db.QueryRow(`SELECT count(*), coalesce(sum(w.here), 0)`+where, string(ids), find).Scan(&total, &here); err != nil {
		return nil, 0, 0, err
	}
	rows, err := s.db.Query(`SELECT w.ap, w.mac, w.vlan, w.port, w.first_seen, w.last_seen, w.here,
		coalesce(n.name, ''), coalesce(c.host, ''), coalesce(c.address, ''), coalesce(c.ap, ''), coalesce(c.last_seen, 0)`+where+
		` ORDER BY w.here DESC, w.last_seen DESC, w.mac, w.vlan LIMIT ?3 OFFSET ?4`, string(ids), find, limit, offset)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	out := []WiredHost{}
	for rows.Next() {
		var h WiredHost
		var wifi int64
		if err := rows.Scan(&h.AP, &h.MAC, &h.VLAN, &h.Port, msOf(&h.FirstSeen), msOf(&h.LastSeen), &h.Here, &h.Name, &h.Host, &h.Address, &h.WiFiAP, &wifi); err != nil {
			return nil, 0, 0, err
		}
		if wifi > 0 {
			h.WiFiSeen = time.UnixMilli(wifi).UTC()
		}
		out = append(out, h)
	}
	return out, total, here, rows.Err()
}

// WiredAPs is the APs a MAC has been a host on a port of, the latest heard
// first.
func (s *Store) WiredAPs(mac string) ([]hierarchy.NodeID, error) {
	rows, err := s.db.Query(`SELECT ap FROM wired_hosts WHERE mac = ? GROUP BY ap ORDER BY max(last_seen) DESC, ap`, mac)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []hierarchy.NodeID
	for rows.Next() {
		var ap hierarchy.NodeID
		if err := rows.Scan(&ap); err != nil {
			return nil, err
		}
		out = append(out, ap)
	}
	return out, rows.Err()
}

// WiredCounts is how many hosts each of aps lists on each of its ports
// now, by AP and port.
func (s *Store) WiredCounts(aps []hierarchy.NodeID) (map[hierarchy.NodeID]map[string]int, error) {
	ids, err := json.Marshal(aps)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT ap, port, count(*) FROM wired_hosts WHERE here = 1 AND ap IN (SELECT value FROM json_each(?1)) GROUP BY ap, port`, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[hierarchy.NodeID]map[string]int{}
	for rows.Next() {
		var ap hierarchy.NodeID
		var port string
		var n int
		if err := rows.Scan(&ap, &port, &n); err != nil {
			return nil, err
		}
		if out[ap] == nil {
			out[ap] = map[string]int{}
		}
		out[ap][port] = n
	}
	return out, rows.Err()
}
