package conditions

import (
	"testing"
	"time"
)

// The switches' ports' minutes are kept each once (0357), read back by port
// and time since a time, of one port or of all, at most a number of them,
// and pruned.
func TestSwitchMinutes(t *testing.T) {
	s, clock := open(t)
	at := clock.Truncate(time.Minute)
	f := func(v float64) *float64 { return &v }
	speed, full := 10000, true
	m := func(port string, ago time.Duration, rx float64) SwitchMinute {
		return SwitchMinute{Device: "sw1.example.com", At: at.Add(-ago), Port: port, Up: true, Speed: &speed, Full: &full, Secs: 60,
			Rx: f(rx), Tx: f(rx / 2), RxBytes: int64(rx * 7500000), TxBytes: 1, Errors: 1, RxDrops: 2, TxDrops: 3, Changes: 0}
	}
	must(t, s.RecordSwitchMinutes([]SwitchMinute{m("Ethernet10", 2*time.Minute, 100), m("Ethernet10", time.Minute, 200), m("Ethernet2", time.Minute, 50)}))
	// Kept again, a minute is kept once; another switch's is its own.
	must(t, s.RecordSwitchMinutes([]SwitchMinute{m("Ethernet10", time.Minute, 999)}))
	other := m("Ethernet10", time.Minute, 5)
	other.Device = "sw2.example.com"
	must(t, s.RecordSwitchMinutes([]SwitchMinute{other}))
	must(t, s.RecordSwitchMinutes(nil))

	got, err := s.SwitchMinutes("sw1.example.com", "", at.Add(-time.Hour), 100)
	must(t, err)
	if len(got) != 3 || got[0].Port != "Ethernet10" || *got[0].Rx != 100 || *got[1].Rx != 200 || got[2].Port != "Ethernet2" || !got[1].At.Equal(at.Add(-time.Minute)) ||
		*got[1].Speed != 10000 || !*got[1].Full || got[1].RxBytes != 1500000000 || got[1].Errors != 1 || got[1].RxDrops != 2 || got[1].TxDrops != 3 {
		t.Fatalf("sw1's minutes: %+v", got)
	}
	if got, err := s.SwitchMinutes("sw1.example.com", "Ethernet2", at.Add(-time.Hour), 100); err != nil || len(got) != 1 || *got[0].Rx != 50 {
		t.Errorf("one port's: %+v %v", got, err)
	}
	if got, err := s.SwitchMinutes("sw1.example.com", "", at.Add(-90*time.Second), 100); err != nil || len(got) != 2 {
		t.Errorf("since 90 s ago: %+v %v", got, err)
	}
	if got, err := s.SwitchMinutes("sw1.example.com", "", at.Add(-time.Hour), 1); err != nil || len(got) != 1 {
		t.Errorf("at most one: %+v %v", got, err)
	}
	// As an AP's uplink port's minute is kept, for what reads either.
	if u := got[1].Uplink(); u.Port != "Ethernet10" || *u.Rx != 200 || u.RxMax != nil || u.Errors != 1 || *u.Speed != 10000 {
		t.Errorf("as an uplink's: %+v", u)
	}
	if n, err := s.PruneSwitchMinutes(at.Add(-90 * time.Second)); err != nil || n != 1 {
		t.Errorf("pruned %d %v", n, err)
	}
	if got, err := s.SwitchMinutes("sw2.example.com", "", at.Add(-time.Hour), 100); err != nil || len(got) != 1 || *got[0].Rx != 5 {
		t.Errorf("sw2's: %+v %v", got, err)
	}
}
