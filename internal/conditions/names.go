package conditions

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// clientNamesTable is the names people give clients (0153): a client that
// says no name of its own, or one that tells nobody what it is, is called
// what a person calls it, by its MAC. folded is the name in lower case,
// which a search is made in.
const clientNamesTable = `
CREATE TABLE client_names (
	mac    TEXT PRIMARY KEY,
	name   TEXT NOT NULL,
	folded TEXT NOT NULL,
	by     TEXT NOT NULL,
	at     INTEGER NOT NULL
);`

// ClientName is the name a person gave a client, who gave it and when.
type ClientName struct {
	MAC  string    `json:"mac"`
	Name string    `json:"name"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

// NameClient gives a client a name, in place of any it had; an empty name
// takes the name away.
func (s *Store) NameClient(mac, name, by string) error {
	if name == "" {
		_, err := s.db.Exec(`DELETE FROM client_names WHERE mac = ?`, mac)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO client_names (mac, name, folded, by, at) VALUES (?1, ?2, ?3, ?4, ?5)
		ON CONFLICT (mac) DO UPDATE SET name = excluded.name, folded = excluded.folded, by = excluded.by, at = excluded.at`,
		mac, name, strings.ToLower(name), by, s.now().UnixMilli())
	return err
}

// ClientNamed is the name a client was given, and whether it has one.
func (s *Store) ClientNamed(mac string) (ClientName, bool, error) {
	n := ClientName{MAC: mac}
	err := s.db.QueryRow(`SELECT name, by, at FROM client_names WHERE mac = ?`, mac).Scan(&n.Name, &n.By, msOf(&n.At))
	if err == sql.ErrNoRows {
		return ClientName{}, false, nil
	}
	if err != nil {
		return ClientName{}, false, err
	}
	return n, true, nil
}

// ClientHosts is the name each client last gave of itself, by MAC, of the
// clients last seen on one of aps since a time: kept from when it said it,
// where its AP's report no longer does (0153).
func (s *Store) ClientHosts(aps []hierarchy.NodeID, since time.Time) (map[string]string, error) {
	ids, err := json.Marshal(aps)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT mac, host FROM clients WHERE host != '' AND last_seen >= ?2
		AND ap IN (SELECT value FROM json_each(?1))`, string(ids), since.UnixMilli())
	return pairs(rows, err)
}

// ClientNames is the names given to the clients last seen on one of aps,
// and to the hosts on a port of one of them (0378), by MAC.
func (s *Store) ClientNames(aps []hierarchy.NodeID) (map[string]string, error) {
	ids, err := json.Marshal(aps)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT n.mac, n.name FROM client_names n
		WHERE EXISTS (SELECT 1 FROM clients c WHERE c.mac = n.mac AND c.ap IN (SELECT value FROM json_each(?1)))
			OR EXISTS (SELECT 1 FROM wired_hosts w WHERE w.mac = n.mac AND w.ap IN (SELECT value FROM json_each(?1)))`, string(ids))
	return pairs(rows, err)
}
