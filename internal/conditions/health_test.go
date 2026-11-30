package conditions

import (
	"reflect"
	"testing"
	"time"
)

// A health point is read back as it was kept: what a report said, as it
// said it, and nil for what it did not say.
func TestHealthReadsBackWhatWasKept(t *testing.T) {
	s, clock := open(t)
	i, i64, f := func(v int) *int { return &v }, func(v int64) *int64 { return &v }, func(v float64) *float64 { return &v }
	said := []HealthPoint{
		// All of it; a whole number where a fraction may be, and a zero.
		{Uptime: 60, Clients: 3, CPU: i(0), Load: f(2), MemTotal: i64(8 << 30), MemAvailable: i64(5 << 30),
			StorageTotal: i64(1 << 20), StorageFree: i64(0), Temp: f(51.5), Procs: i(97)},
		// None of what a report may leave out.
		{Uptime: 120, Clients: 0},
		// Some of it.
		{Uptime: 180, Clients: 1, Load: f(0.25), MemAvailable: i64(1), Procs: i(1)},
	}
	start := *clock
	for n, p := range said {
		*clock = start.Add(time.Duration(n) * time.Minute)
		must(t, s.RecordHealth("ap-1", p, nil))
	}
	got, err := s.Health("ap-1", start)
	must(t, err)
	if len(got) != len(said) {
		t.Fatalf("%d points, want %d", len(got), len(said))
	}
	for n, p := range got {
		want := said[n]
		want.At = start.Add(time.Duration(n) * time.Minute).Truncate(time.Millisecond).UTC()
		if !p.At.Equal(want.At) {
			t.Errorf("point %d at %v, want %v", n, p.At, want.At)
		}
		p.At = want.At
		if !reflect.DeepEqual(p, want) {
			t.Errorf("point %d: %+v, want %+v", n, deref(p), deref(want))
		}
	}
}

// deref is a point's values as a test failure can print them.
func deref(p HealthPoint) map[string]any {
	out := map[string]any{"uptime": p.Uptime, "clients": p.Clients}
	v := reflect.ValueOf(p)
	for k := 0; k < v.NumField(); k++ {
		if f := v.Field(k); f.Kind() == reflect.Pointer && !f.IsNil() {
			out[v.Type().Field(k).Name] = f.Elem().Interface()
		}
	}
	return out
}
