package conditions

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// Steering's history (0139): an AP says each asking in report after
// report, and it is kept once; the askings of a time are counted for each
// AP, network and way, with how many there were; the clients asked most
// are listed; and they go when the attempts of their time do.
func TestSteer(t *testing.T) {
	s, clock := open(t)
	now := *clock
	one := func(mac, network, method, asked, outcome string, ago time.Duration) SteerEvent {
		at := now.Add(-ago)
		return SteerEvent{At: at, Said: at.Unix(), MAC: mac, Network: network, Method: method, From: "2g", To: []string{"6g", "5g"}, Asked: asked, Outcome: outcome, TookMS: 2500}
	}
	const a, b, c, d, own = "aa:00:00:00:00:0a", "aa:00:00:00:00:0b", "aa:00:00:00:00:0c", "aa:00:00:00:00:0d", "aa:00:00:00:00:0f"
	first := []SteerEvent{
		one(a, "sweet", "suggest", "btm", "moved", 50*time.Minute),
		one(a, "sweet", "suggest", "none", "back", 48*time.Minute), // what became of the one before: no asking
		one(b, "sweet", "suggest", "btm", "refused", 40*time.Minute),
		one(b, "sweet", "suggest", "btm", "refused", 30*time.Minute),
		one(b, "sweet", "hold", "held", "joined", 29*time.Minute),
		one(c, "guest", "sticky", "kick", "back", 20*time.Minute), // a weak client's asking ended so
		one(own, "sweet", "suggest", "btm", "moved", 10*time.Minute),
		one(a, "sweet", "suggest", "btm", "moved", 30*time.Hour),
		one(d, "sweet", "hold", "none", "back", 45*time.Minute), // its asking was before the day: not asked in it
	}
	code, signal := 1, -71
	first[2].Answer, first[2].Code, first[2].Signal = "refused", &code, &signal
	n, err := s.AddSteer("ap-1", first)
	must(t, err)
	if n != len(first) {
		t.Fatalf("kept %d of %d", n, len(first))
	}
	// Said again, with one more, and by another AP: only what is new is kept.
	n, err = s.AddSteer("ap-1", append(first[3:], one(c, "sweet", "suggest", "btm", "stayed", 5*time.Minute)))
	must(t, err)
	if n != 1 {
		t.Errorf("said again with one more: kept %d, want 1", n)
	}
	n, err = s.AddSteer("ap-2", []SteerEvent{one(a, "sweet", "suggest", "btm", "moved", 50*time.Minute)})
	must(t, err)
	if n != 1 {
		t.Errorf("the same by another AP: kept %d, want 1", n)
	}
	n, err = s.AddSteer("ap-2", nil)
	must(t, err)
	if n != 0 {
		t.Errorf("none said: kept %d", n)
	}

	since, both, not := now.Add(-24*time.Hour), []hierarchy.NodeID{"ap-1", "ap-2"}, []string{own}
	list, err := s.SteerSince(since, both, not, 3)
	must(t, err)
	var got []string
	for _, e := range list {
		got = append(got, fmt.Sprintf("%s %s %s %s", e.AP, e.MAC[len(e.MAC)-2:], e.Method, e.Outcome))
	}
	if g, want := strings.Join(got, ", "), "ap-1 0c suggest stayed, ap-1 0c sticky back, ap-1 0b hold joined"; g != want {
		t.Errorf("the latest three:\n got %s\nwant %s", g, want)
	}
	all, err := s.SteerSince(since, both, nil, 100)
	must(t, err)
	if len(all) != 10 {
		t.Errorf("the day's, no client left out: %d, want 10", len(all))
	}
	for _, e := range all {
		if e.MAC == b && e.Outcome == "refused" && e.Code != nil {
			if e.Answer != "refused" || *e.Code != 1 || e.Signal == nil || *e.Signal != -71 || e.TookMS != 2500 || strings.Join(e.To, ",") != "6g,5g" || e.From != "2g" || !e.At.Equal(now.Add(-40*time.Minute)) || e.Said != now.Add(-40*time.Minute).Unix() {
				t.Errorf("an asking, as kept: %+v", e)
			}
		}
	}
	if none, err := s.SteerSince(since, nil, nil, 100); err != nil || len(none) != 0 {
		t.Errorf("no AP named: %v %v", none, err)
	}

	counts, err := s.SteerCounts(since, both, not)
	must(t, err)
	got = nil
	for _, k := range counts {
		got = append(got, fmt.Sprintf("%s %s %s %s %d", k.AP, k.Network, k.Method, k.Outcome, k.N))
	}
	want := []string{
		"ap-1 guest sticky back 1",
		"ap-1 sweet hold back 1", "ap-1 sweet hold joined 1",
		"ap-1 sweet suggest back 1", "ap-1 sweet suggest moved 1", "ap-1 sweet suggest refused 2", "ap-1 sweet suggest stayed 1",
		"ap-2 sweet suggest moved 1",
		// How many askings: a client moved up that came back down is one
		// asking; a weak client that came straight back is one too.
		"ap-1 guest sticky asked 1", "ap-1 sweet hold asked 1", "ap-1 sweet suggest asked 4", "ap-2 sweet suggest asked 1",
	}
	if g, w := strings.Join(got, "\n"), strings.Join(want, "\n"); g != w {
		t.Errorf("counts:\n got\n%s\nwant\n%s", g, w)
	}

	clients, err := s.SteerClients(since, both, not, 10)
	must(t, err)
	got = nil
	for _, k := range clients {
		got = append(got, fmt.Sprintf("%s asked %d moved %d refused %d back %d", k.MAC[len(k.MAC)-2:], k.Asked, k.Moved, k.Refused, k.Back))
	}
	// One that only came back in the day was not asked in it.
	if g, want := strings.Join(got, "; "), "0b asked 3 moved 0 refused 2 back 0; 0c asked 2 moved 0 refused 0 back 1; 0a asked 2 moved 2 refused 0 back 1"; g != want {
		t.Fatalf("those asked, the most first:\n got %s\nwant %s", g, want)
	}
	if !clients[0].Last.Equal(now.Add(-29 * time.Minute)) {
		t.Errorf("when the first was last asked: %v", clients[0].Last)
	}
	// Its coming back, two minutes after, is no time it was asked.
	if !clients[2].Last.Equal(now.Add(-50 * time.Minute)) {
		t.Errorf("when one that came back was last asked: %v", clients[2].Last)
	}
	if two, err := s.SteerClients(since, both, not, 2); err != nil || len(two) != 2 {
		t.Errorf("at most two: %v %v", two, err)
	}

	// The host names of those last seen on an AP named.
	must(t, s.SeeClients("ap-1", []ClientSeen{{MAC: a, Host: "phone"}, {MAC: b}}))
	must(t, s.SeeClients("ap-3", []ClientSeen{{MAC: c, Host: "elsewhere"}}))
	hosts, err := s.Hosts([]string{a, b, c}, both)
	must(t, err)
	if len(hosts) != 1 || hosts[a] != "phone" {
		t.Errorf("host names: %v", hosts)
	}

	// They go with the attempts of their time.
	*clock = now.Add(2 * time.Hour)
	_, err = s.TrimConnections(24 * time.Hour)
	must(t, err)
	left, err := s.SteerSince(time.Time{}, both, nil, 100)
	must(t, err)
	if len(left) != 10 {
		t.Errorf("kept after the trim: %d, want 10", len(left))
	}
}

// A clock not yet set says the same times again each time its AP starts:
// an asking said by one is told by the run of its AP as well, which is
// reckoned anew at each report and never quite the same.
func TestSteerRuns(t *testing.T) {
	s, clock := open(t)
	now := *clock
	started := now.Add(-time.Hour).Unix()
	said := func(run int64) []SteerEvent {
		return []SteerEvent{{At: now, Said: 1700000000, Run: run, MAC: "aa:00:00:00:00:0a", Network: "sweet", Method: "suggest", From: "2g", Asked: "btm", Outcome: "moved"}}
	}
	for _, c := range []struct {
		what string
		run  int64
		want int
	}{
		{"first said", started, 1},
		{"said again, the run reckoned the same", started, 0},
		{"said again, the run reckoned a little later", started + 20, 0},
		{"and a little earlier", started - 20, 0},
		{"said of the same time in a later run", started + 1800, 1},
		{"and again in that run", started + 1810, 0},
		{"said with a clock believed", 0, 0},
	} {
		n, err := s.AddSteer("ap-1", said(c.run))
		must(t, err)
		if n != c.want {
			t.Errorf("%s: kept %d, want %d", c.what, n, c.want)
		}
	}
	// One kept as its AP's word is the same one whatever run says it after.
	believed := said(0)
	believed[0].Said = 1700000060
	n, err := s.AddSteer("ap-1", believed)
	must(t, err)
	believed[0].Run = started
	m, err := s.AddSteer("ap-1", believed)
	must(t, err)
	if n != 1 || m != 0 {
		t.Errorf("believed, then said of a run: kept %d and %d, want 1 and 0", n, m)
	}
	all, err := s.SteerSince(time.Time{}, []hierarchy.NodeID{"ap-1"}, nil, 100)
	must(t, err)
	if len(all) != 3 || all[0].Run != 0 || all[1].Run != started+1800 || all[2].Run != started {
		t.Errorf("kept: %+v", all)
	}
}

// A store from before steering's history gets its table, and keeps what it
// had.
func TestMigratedStoreKeepsSteer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "conditions.db")
	s, err := Open(path, nil)
	must(t, err)
	must(t, s.SeeClients("ap-1", []ClientSeen{{MAC: "aa:00:00:00:00:0a", Host: "phone"}}))
	must(t, s.Close())
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(path))
	must(t, err)
	for _, q := range []string{`ALTER TABLE usage DROP COLUMN c2g`, `ALTER TABLE usage DROP COLUMN c5g`, `ALTER TABLE usage DROP COLUMN c6g`, `DROP TABLE steer_events`, `DROP TABLE usage_hours`, `DROP TABLE client_usage_days`, `DROP TABLE health_hours`, `DROP TABLE step_hours`, `DROP TABLE marks`, `DROP TABLE client_names`, `DROP TABLE ble_devices`, `DROP TABLE ble_seen`, `DROP TABLE ble_rotating`, `DROP TABLE rogue_clients`, `DROP TABLE advice_runs`, `DROP TABLE advice`, `DROP TABLE apc_events`, `DROP TABLE radio_minutes`, `DROP TABLE client_minutes`, `DROP TABLE recordings`, `DROP TABLE recording_points`, `DROP TABLE ble_names`, `DROP INDEX client_usage_named`, `DROP TABLE client_events`, `DROP INDEX actions_kind`, `DROP TABLE suggestions`, `ALTER TABLE alert_log DROP COLUMN short`, `DROP INDEX actions_tests_on`, `ALTER TABLE ap_events DROP COLUMN detail`, `DROP TABLE beacons`, `DROP TABLE uplink_minutes`, `DROP TABLE switch_minutes`, `ALTER TABLE alert_log DROP COLUMN acked_by`, `ALTER TABLE alert_log DROP COLUMN acked_at`, `ALTER TABLE alert_log DROP COLUMN ack_note`, `DROP TABLE portal_sessions`, `DROP TABLE portal_vouchers`, `DROP TABLE wired_hosts`, `DROP TABLE maintenance_spells`, `DROP TABLE heard_clients`, `DROP TABLE radar_looks`, `PRAGMA user_version = 17`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must(t, db.Close())
	s, err = Open(path, nil)
	must(t, err)
	defer s.Close()
	at := time.Now()
	n, err := s.AddSteer("ap-1", []SteerEvent{{At: at, Said: at.Unix(), MAC: "aa:00:00:00:00:0a", Network: "sweet", Method: "suggest", From: "2g", Asked: "btm", Outcome: "moved"}})
	must(t, err)
	if n != 1 {
		t.Errorf("kept %d after the migration", n)
	}
	if hosts, err := s.Hosts([]string{"aa:00:00:00:00:0a"}, []hierarchy.NodeID{"ap-1"}); err != nil || hosts["aa:00:00:00:00:0a"] != "phone" {
		t.Errorf("what it had: %v %v", hosts, err)
	}
}

// A sticky asking is kept with why it was made (0289), and, where another
// AP heard the client better, that AP and how strongly; one that says
// neither, as an older agent's, is kept with neither.
func TestSteerWhy(t *testing.T) {
	s, clock := open(t)
	now := *clock
	signal := -62
	n, err := s.AddSteer("ap-1", []SteerEvent{
		{At: now.Add(-3 * time.Minute), Said: now.Add(-3 * time.Minute).Unix(), MAC: "aa:00:00:00:00:0a", Network: "sweet", Method: "sticky", From: "5g", Asked: "kick", Outcome: "left", TookMS: 60000,
			Why: "better", Better: "ap-2", BetterS: &signal},
		{At: now.Add(-2 * time.Minute), Said: now.Add(-2 * time.Minute).Unix(), MAC: "aa:00:00:00:00:0b", Network: "sweet", Method: "sticky", From: "5g", Asked: "btm", Outcome: "moved", TookMS: 8000, Why: "weak"},
		{At: now.Add(-time.Minute), Said: now.Add(-time.Minute).Unix(), MAC: "aa:00:00:00:00:0c", Network: "sweet", Method: "sticky", From: "2g", Asked: "kick", Outcome: "back", TookMS: 5000},
	})
	must(t, err)
	if n != 3 {
		t.Fatalf("added %d", n)
	}
	got, err := s.SteerSince(now.Add(-time.Hour), []hierarchy.NodeID{"ap-1"}, nil, 10)
	must(t, err)
	var said []string
	for _, e := range got {
		x := fmt.Sprintf("%s %q %q", e.MAC[15:], e.Why, e.Better)
		if e.BetterS != nil {
			x += fmt.Sprintf(" %d", *e.BetterS)
		}
		said = append(said, x)
	}
	if got, want := strings.Join(said, ", "), `0c "" "", 0b "weak" "", 0a "better" "ap-2" -62`; got != want {
		t.Errorf("kept:\n got %s\nwant %s", got, want)
	}
}

// Where a client was let on next after an asking (0291): the first attempt
// after it, up to a time, at which it was let on, with the signal its
// record says it joined at, or else its first minute there; nothing where
// it was let on nowhere in that time.
func TestSteerAfter(t *testing.T) {
	s, clock := open(t)
	asked := clock.Add(-30 * time.Minute)
	const a, b, c, d = "aa:00:00:00:01:0a", "aa:00:00:00:01:0b", "aa:00:00:00:01:0c", "aa:00:00:00:01:0d"
	conn := func(mac, band, outcome, stage string, at time.Time, record string) Connection {
		return Connection{MAC: mac, Started: at, Network: "sweet", SSID: "Home Wi-Fi", Band: band, Outcome: outcome, Stage: stage, Record: json.RawMessage(record)}
	}
	_, err := s.RecordConnections("ap-north", []Connection{
		// a: refused at its keys 20 s on, then let on 40 s on at -62.
		conn(a, "5g", "failed", "key", asked.Add(20*time.Second), `{}`),
		conn(a, "5g", "online", "internet", asked.Add(40*time.Second), `{"signal": -62}`),
		// b: let on 50 s on, its record with no signal; its minute says -58.
		conn(b, "2g", "online", "internet", asked.Add(50*time.Second), `{}`),
		// c: let on only 9 minutes on, after the time asked of.
		conn(c, "5g", "online", "internet", asked.Add(9*time.Minute), `{"signal": -50}`),
		// d: let on before the asking, and never after.
		conn(d, "5g", "online", "internet", asked.Add(-3*time.Minute), `{"signal": -50}`),
	})
	must(t, err)
	minus58 := -58
	must(t, s.RecordMinutes(nil, []ClientMinute{{MAC: b, At: asked.Add(time.Minute), AP: "ap-north", Band: "2g", SSID: "Home Wi-Fi", Signal: &minus58, Secs: 60}}))
	to := asked.Add(6 * time.Minute)
	for _, w := range []struct {
		mac  string
		want string
	}{
		{a, "ap-north 5g 40s -62"},
		{b, "ap-north 2g 50s -58"},
		{c, "none"},
		{d, "none"},
	} {
		got := "none"
		x, ok, err := s.SteerAfter(w.mac, asked, to)
		must(t, err)
		if ok {
			sig := "?"
			if x.Signal != nil {
				sig = fmt.Sprint(*x.Signal)
			}
			got = fmt.Sprintf("%s %s %s %s", x.AP, x.Band, x.At.Sub(asked), sig)
		}
		if got != w.want {
			t.Errorf("%s: %s, want %s", w.mac, got, w.want)
		}
	}
}

// A sticky client put off whose asking ended as left, and that came back
// within ten minutes, says so in a record of its own that asks nothing
// (0289): counted as back, and not as a second asking.
func TestSteerLateBack(t *testing.T) {
	s, clock := open(t)
	now := *clock
	at := func(ago time.Duration) (time.Time, int64) { return now.Add(-ago), now.Add(-ago).Unix() }
	kicked, kickedSaid := at(10 * time.Minute)
	back, backSaid := at(5 * time.Minute)
	_, err := s.AddSteer("ap-1", []SteerEvent{
		{At: kicked, Said: kickedSaid, MAC: "aa:00:00:00:00:e5", Network: "iot", Method: "sticky", From: "2g", Asked: "kick", Outcome: "left", TookMS: 60000, Why: "weak"},
		{At: back, Said: backSaid, MAC: "aa:00:00:00:00:e5", Network: "iot", Method: "sticky", From: "2g", Asked: "none", Outcome: "back", TookMS: 330000, Why: "weak"},
	})
	must(t, err)
	counts, err := s.SteerCounts(now.Add(-time.Hour), []hierarchy.NodeID{"ap-1"}, nil)
	must(t, err)
	var got []string
	for _, c := range counts {
		got = append(got, fmt.Sprintf("%s %s %d", c.Method, c.Outcome, c.N))
	}
	if g, want := strings.Join(got, ", "), "sticky back 1, sticky left 1, sticky asked 1"; g != want {
		t.Errorf("counts:\n got %s\nwant %s", g, want)
	}
	clients, err := s.SteerClients(now.Add(-time.Hour), []hierarchy.NodeID{"ap-1"}, nil, 10)
	must(t, err)
	if len(clients) != 1 || clients[0].Asked != 1 || clients[0].Back != 1 || !clients[0].Last.Equal(kicked.Truncate(time.Millisecond)) {
		t.Errorf("clients: %+v", clients)
	}
}
