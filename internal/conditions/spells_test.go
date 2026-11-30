package conditions

import (
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// When each AP was in maintenance (0398): a spell is kept once, found by a
// time in it or within the slack either side, open while it has not ended,
// and no other AP's; the time between two spells is in neither.
func TestSpells(t *testing.T) {
	s, _ := open(t)
	t0 := time.Date(2026, 11, 21, 13, 56, 0, 0, time.UTC)
	must(t, s.BeginSpell(Spell{AP: "ap-1", Began: t0, Held: true, Why: "a module tried"}))
	must(t, s.BeginSpell(Spell{AP: "ap-1", Began: t0, Why: "said again"}))
	must(t, s.BeginSpell(Spell{AP: "ap-2", Began: t0.Add(time.Hour)}))
	open, err := s.OpenSpells()
	must(t, err)
	if len(open) != 2 || open[0].AP != "ap-1" || !open[0].Held || open[0].Why != "a module tried" || !open[0].Began.Equal(t0) || open[0].Ended != nil || open[1].AP != "ap-2" {
		t.Fatalf("open: %+v", open)
	}
	const slack = 90 * time.Second
	if sp, ok, err := s.SpellAt("ap-1", t0.Add(10*time.Minute), slack); err != nil || !ok || sp.Ended != nil {
		t.Fatalf("while it lasts: %+v %v %v", sp, ok, err)
	}
	must(t, s.EndSpell("ap-1", t0, t0.Add(32*time.Minute)))
	must(t, s.EndSpell("ap-1", t0, t0.Add(40*time.Minute))) // ended once
	for _, c := range []struct {
		ap   string
		at   time.Duration
		want bool
	}{
		{"ap-1", -2 * time.Minute, false},
		{"ap-1", -time.Minute, true}, // within the slack before it
		{"ap-1", 0, true},
		{"ap-1", 10 * time.Minute, true},
		{"ap-1", 32 * time.Minute, true},
		{"ap-1", 33 * time.Minute, true}, // within the slack after it
		{"ap-1", 34 * time.Minute, false},
		{"ap-2", 30 * time.Minute, false}, // its own began later
		{"ap-2", 61 * time.Minute, true},
		{"ap-3", 10 * time.Minute, false},
	} {
		sp, ok, err := s.SpellAt(hierarchy.NodeID(c.ap), t0.Add(c.at), slack)
		must(t, err)
		if ok != c.want {
			t.Errorf("%s at %v: in a spell %v, want %v (%+v)", c.ap, c.at, ok, c.want, sp)
		}
		if ok && c.ap == "ap-1" && (sp.Ended == nil || !sp.Ended.Equal(t0.Add(32*time.Minute)) || !sp.Held || sp.Why != "a module tried") {
			t.Errorf("%s at %v: %+v", c.ap, c.at, sp)
		}
	}
	// A later spell of the same AP: a time between the two is in neither,
	// and one in the later is in that.
	must(t, s.BeginSpell(Spell{AP: "ap-1", Began: t0.Add(2 * time.Hour), Why: "moved"}))
	if _, ok, _ := s.SpellAt("ap-1", t0.Add(time.Hour), slack); ok {
		t.Error("between two spells: in one")
	}
	if sp, ok, _ := s.SpellAt("ap-1", t0.Add(125*time.Minute), slack); !ok || sp.Why != "moved" || sp.Ended != nil || sp.Held {
		t.Errorf("in the later: %+v %v", sp, ok)
	}
	if open, _ := s.OpenSpells(); len(open) != 2 || open[0].Why != "moved" {
		t.Errorf("open after: %+v", open)
	}
}
