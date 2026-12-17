package api

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/eapi"
)

// The switches' ports are read for the APs they are set for, each switch
// once, and what the minute between two readings came to on each port is
// kept (0357).
func TestSwitchPortsWatched(t *testing.T) {
	const pass = "Read-Only.Pass1"
	f := newFixture(t)
	f.adopted()
	ctx := context.Background()
	// The switches are asked at once, each from its own goroutine.
	var mu sync.Mutex
	var asked []string
	t0 := time.Now().Add(-10 * time.Minute).Truncate(time.Minute)
	at := t0
	port := func(name string, up bool, speed int, in, out, errs, drops, changes int64) eapi.Port {
		return eapi.Port{Name: name, Up: up, Speed: speed, Full: true, InBytes: in, OutBytes: out, InErrors: errs, OutDiscards: drops, Changes: changes}
	}
	ports := []eapi.Port{port("Ethernet1", true, 1000, 1000, 2000, 0, 0, 1), port("Ethernet2", false, 0, 0, 0, 0, 0, 0),
		port("Ethernet3", true, 1000, 900000, 900000, 5, 0, 1), port("Ethernet4", true, 2500, 10, 10, 0, 0, 1), port("Ethernet5", true, 100, 0, 0, 0, 0, 1)}
	sw1Down := false
	f.api.switches.read = func(_ context.Context, host string, how switchHow) (*eapi.Switch, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, host+" "+how.user+" "+how.password)
		if host == "sw2.example.com" || sw1Down && host == "sw1.example.com" {
			return nil, errors.New("sw2.example.com refuses the user or password")
		}
		return &eapi.Switch{Address: host, Hostname: "sw1", At: at, Ports: append([]eapi.Port{}, ports...)}, nil
	}

	// None set: none asked.
	f.api.readSwitchPorts(ctx)
	if len(asked) != 0 {
		t.Fatalf("asked with none set: %v", asked)
	}
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "values": map[string]any{
		"system.switches.addresses": []any{"sw1.example.com", "sw2.example.com"}, "system.switches.user": "aeolus", "system.switches.password": pass}}); code != 200 {
		t.Fatalf("set: %d %v", code, b)
	}
	// The first reading: each switch asked once, with what is set; no minute
	// yet.
	f.api.readSwitchPorts(ctx)
	if got := strings.Join(asked, "; "); !strings.Contains(got, "sw1.example.com aeolus "+pass) || !strings.Contains(got, "sw2.example.com aeolus "+pass) || len(asked) != 2 {
		t.Fatalf("asked: %v", asked)
	}
	if ms, err := f.conds.SwitchMinutes("sw1.example.com", "", t0.Add(-time.Hour), 100); err != nil || len(ms) != 0 {
		t.Fatalf("minutes after one reading: %v %v", ms, err)
	}
	f.api.switches.Lock()
	one, two := f.api.switches.seen["sw1.example.com"], f.api.switches.seen["sw2.example.com"]
	if one == nil || one.sw == nil || one.err != "" || !one.failing.IsZero() || one.node != "office" ||
		two == nil || two.sw != nil || !strings.Contains(two.err, "refuses") || two.failing.IsZero() {
		t.Fatalf("as seen: %+v %+v", one, two)
	}
	f.api.switches.Unlock()

	// A minute on. Ethernet1 carried 7.5 MB in and 15 MB out, and dropped
	// 40 of what was to go out; Ethernet2 has no link still; Ethernet3's
	// counters were cleared; Ethernet4 lost its link; Ethernet5's bytes are
	// more than 100 Mbit/s carries.
	at = t0.Add(time.Minute)
	ports = []eapi.Port{port("Ethernet1", true, 1000, 1000+7500000, 2000+15000000, 3, 40, 1), port("Ethernet2", false, 0, 0, 0, 0, 0, 0),
		port("Ethernet3", true, 1000, 10, 10, 0, 0, 1), port("Ethernet4", false, 0, 10, 10, 0, 0, 2), port("Ethernet5", true, 100, 900000000, 0, 0, 0, 1)}
	f.api.readSwitchPorts(ctx)
	ms, err := f.conds.SwitchMinutes("sw1.example.com", "", t0.Add(-time.Hour), 100)
	if err != nil || len(ms) != 3 {
		t.Fatalf("minutes: %+v %v", ms, err)
	}
	if m := ms[0]; m.Port != "Ethernet1" || !m.At.Equal(t0.Add(time.Minute)) || !m.Up || *m.Speed != 1000 || !*m.Full || m.Secs != 60 || *m.Rx != 1 || *m.Tx != 2 ||
		m.RxBytes != 7500000 || m.TxBytes != 15000000 || m.Errors != 3 || m.TxDrops != 40 || m.RxDrops != 0 || m.Changes != 0 {
		t.Errorf("Ethernet1's minute: %+v", m)
	}
	// Its link lost, said at the speed it had.
	if m := ms[1]; m.Port != "Ethernet4" || m.Up || *m.Speed != 2500 || m.Changes != 1 || *m.Rx != 0 {
		t.Errorf("Ethernet4's minute: %+v", m)
	}
	// Bytes past what the link carries are left out, the rest kept.
	if m := ms[2]; m.Port != "Ethernet5" || m.Rx != nil || m.Tx != nil || m.RxBytes != 0 || !m.Up {
		t.Errorf("Ethernet5's minute: %+v", m)
	}

	// Half an hour on, as after the manager was away: no minute.
	at = t0.Add(31 * time.Minute)
	f.api.readSwitchPorts(ctx)
	if ms, _ := f.conds.SwitchMinutes("sw1.example.com", "", t0.Add(-time.Hour), 100); len(ms) != 3 {
		t.Errorf("minutes after half an hour away: %+v", ms)
	}
	// And a minute after that, one again.
	at = t0.Add(32 * time.Minute)
	ports[0].InBytes += 750000
	f.api.readSwitchPorts(ctx)
	if ms, _ := f.conds.SwitchMinutes("sw1.example.com", "Ethernet1", t0.Add(-time.Hour), 100); len(ms) != 2 || *ms[1].Rx != 0.1 {
		t.Errorf("Ethernet1's minutes: %+v", ms)
	}

	// The manager starts again, and sw1 now refuses it: it failed since it
	// was last read, as its minutes kept say, not since the manager started;
	// sw2, never read, has failed since the manager first asked it.
	f.api.switches.Lock()
	f.api.switches.seen = nil
	f.api.switches.Unlock()
	mu.Lock()
	sw1Down = true
	mu.Unlock()
	before := time.Now()
	f.api.readSwitchPorts(ctx)
	f.api.switches.Lock()
	one, two = f.api.switches.seen["sw1.example.com"], f.api.switches.seen["sw2.example.com"]
	if !one.read.Equal(t0.Add(32*time.Minute)) || !one.failing.Equal(one.read) || one.err == "" ||
		!two.read.IsZero() || two.failing.Before(before) {
		t.Errorf("after a start again: %+v %+v", one, two)
	}
	f.api.switches.Unlock()
	mu.Lock()
	sw1Down = false
	mu.Unlock()

	// One no longer set is no longer asked, and is forgotten.
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "office", "path": "system.switches.addresses", "value": []any{"sw1.example.com"}}); code != 200 {
		t.Fatalf("set: %d %v", code, b)
	}
	asked = nil
	f.api.readSwitchPorts(ctx)
	f.api.switches.Lock()
	defer f.api.switches.Unlock()
	if len(asked) != 1 || f.api.switches.seen["sw2.example.com"] != nil || f.api.switches.seen["sw1.example.com"] == nil {
		t.Errorf("after one was taken away: asked %v, seen %v", asked, f.api.switches.seen)
	}
}
