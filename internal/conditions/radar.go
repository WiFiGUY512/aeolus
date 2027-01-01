package conditions

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The radar survey's looks (0490): each time an AP's scan radio listened for
// radar on a block of DFS channels no radio of the AP used, when it began,
// the block's lowest and highest channel, for how many seconds, and whether
// it found radar. An AP says its latest looks in each report, so each comes
// many times and is kept once. Kept as long as the reports are. Times are
// seconds since 1970, by the AP's clock.
const radarTable = `
CREATE TABLE radar_looks (
	ap      TEXT NOT NULL,
	at      INTEGER NOT NULL,
	low     INTEGER NOT NULL,
	high    INTEGER NOT NULL,
	seconds INTEGER NOT NULL,
	hit     INTEGER NOT NULL,
	PRIMARY KEY (ap, at, low)
) WITHOUT ROWID;
CREATE INDEX radar_looks_at ON radar_looks (at);`

// RadarLook is one of them.
type RadarLook struct {
	At      int64 `json:"at"`
	Low     int   `json:"low"`
	High    int   `json:"high"`
	Seconds int   `json:"seconds"`
	Hit     bool  `json:"hit"`
}

// RecordRadar keeps an AP's looks, those not kept already.
func (s *Store) RecordRadar(ap hierarchy.NodeID, looks []RadarLook) error {
	if len(looks) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, l := range looks {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO radar_looks (ap, at, low, high, seconds, hit) VALUES (?, ?, ?, ?, ?, ?)`,
			string(ap), l.At, l.Low, l.High, l.Seconds, l.Hit); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RadarBlock is what the looks at one block came to on one AP: how many,
// how long they listened, how many found radar, and when the last of those
// was, 0 with none.
type RadarBlock struct {
	AP      hierarchy.NodeID
	Low     int
	High    int
	Looks   int
	Seconds int64
	Hits    int
	LastHit int64
}

// RadarSince is what the APs' looks since since came to, by AP and block.
func (s *Store) RadarSince(aps []hierarchy.NodeID, since time.Time) ([]RadarBlock, error) {
	ids, err := json.Marshal(aps)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT ap, low, high, count(*), sum(seconds), sum(hit), max(CASE WHEN hit THEN at ELSE 0 END) FROM radar_looks
		WHERE ap IN (SELECT value FROM json_each(?)) AND at >= ? GROUP BY ap, low, high ORDER BY ap, low, high`, string(ids), since.Unix())
	return collect(rows, err, func(rows *sql.Rows) (RadarBlock, error) {
		var b RadarBlock
		err := rows.Scan(&b.AP, &b.Low, &b.High, &b.Looks, &b.Seconds, &b.Hits, &b.LastHit)
		return b, err
	})
}
