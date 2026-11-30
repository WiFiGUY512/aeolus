package conditions

import (
	"fmt"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// The hosts on the APs' own ports (0378): each is kept by its AP, MAC and
// VLAN, with when it was first and last heard; those an AP lists no more
// are no longer there; a late word of an earlier time moves nothing back;
// and they are found, counted by port, and forgotten with the attempts.
func TestWiredHostsKept(t *testing.T) {
	s, clock := open(t)
	start := *clock
	see := func(ap hierarchy.NodeID, list ...WiredSeen) {
		t.Helper()
		if err := s.SeeWired(ap, list, nil); err != nil {
			t.Fatal(err)
		}
	}
	said := func(aps []hierarchy.NodeID, find string) []string {
		t.Helper()
		list, total, here, err := s.WiredHosts(aps, find, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{fmt.Sprintf("%d/%d", here, total)}
		for _, h := range list {
			out = append(out, fmt.Sprintf("%s %s %s/%d here=%v first=%v last=%v %s", h.AP, h.Port, h.MAC, h.VLAN, h.Here,
				start.Sub(h.FirstSeen).Round(time.Second), start.Sub(h.LastSeen).Round(time.Second), h.Name))
		}
		return out
	}
	same := func(what string, got []string, want ...string) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s:\n got %q\nwant %q", what, got, want)
		}
	}
	both := []hierarchy.NodeID{"ap-1", "ap-2"}
	const cam, desk = "02:00:00:00:00:01", "02:00:00:00:00:02"

	see("ap-1", WiredSeen{Port: "lan2", MAC: cam, VLAN: 30, Ago: 5 * time.Second}, WiredSeen{Port: "lan3", MAC: desk, VLAN: 1, Ago: time.Minute})
	see("ap-2", WiredSeen{Port: "lan1", MAC: cam, VLAN: 0})
	same("first seen", said(both, ""),
		"3/3",
		"ap-2 lan1 "+cam+"/0 here=true first=0s last=0s ",
		"ap-1 lan2 "+cam+"/30 here=true first=5s last=5s ",
		"ap-1 lan3 "+desk+"/1 here=true first=1m0s last=1m0s ")
	same("of one AP", said([]hierarchy.NodeID{"ap-2"}, ""), "1/1", "ap-2 lan1 "+cam+"/0 here=true first=0s last=0s ")

	// Five minutes on: the camera on another port, the desk gone; its first
	// seen stays, and the other AP's are untouched.
	*clock = start.Add(5 * time.Minute)
	see("ap-1", WiredSeen{Port: "lan3", MAC: cam, VLAN: 30, Ago: 2 * time.Second})
	same("moved and gone", said([]hierarchy.NodeID{"ap-1"}, ""),
		"1/2",
		"ap-1 lan3 "+cam+"/30 here=true first=5s last=-4m58s ",
		"ap-1 lan3 "+desk+"/1 here=false first=1m0s last=1m0s ")
	// A word of an earlier hearing, on the port it was on then, brings it
	// back as there and moves it nowhere.
	see("ap-1", WiredSeen{Port: "lan2", MAC: cam, VLAN: 30, Ago: 10 * time.Minute})
	same("a late word", said([]hierarchy.NodeID{"ap-1"}, cam),
		"1/1", "ap-1 lan3 "+cam+"/30 here=true first=5s last=-4m58s ")

	// Found by a name given, part of a MAC, and a port's whole name.
	if err := s.NameClient(desk, "Front desk", "someone"); err != nil {
		t.Fatal(err)
	}
	same("by name", said(both, "front"), "0/1", "ap-1 lan3 "+desk+"/1 here=false first=1m0s last=1m0s Front desk")
	same("by MAC", said(both, "00:02"), "0/1", "ap-1 lan3 "+desk+"/1 here=false first=1m0s last=1m0s Front desk")
	if got := said(both, "lan1"); got[0] != "1/1" {
		t.Errorf("by port: %q", got)
	}
	if got := said(both, "lan"); got[0] != "0/0" {
		t.Errorf("by part of a port's name: %q", got)
	}

	// Where a MAC has been, the latest first.
	aps, err := s.WiredAPs(cam)
	if err != nil || fmt.Sprint(aps) != "[ap-1 ap-2]" {
		t.Errorf("the camera's APs: %v %v", aps, err)
	}
	if aps, _ := s.WiredAPs("02:00:00:00:00:09"); len(aps) != 0 {
		t.Errorf("a MAC never seen: %v", aps)
	}

	// How many are there now, by AP and port.
	counts, err := s.WiredCounts(both)
	if err != nil || fmt.Sprint(counts) != "map[ap-1:map[lan3:1] ap-2:map[lan1:1]]" {
		t.Errorf("counts: %v %v", counts, err)
	}

	// None listed: none there, all kept.
	see("ap-1")
	if got := said([]hierarchy.NodeID{"ap-1"}, ""); got[0] != "0/2" {
		t.Errorf("after an empty list: %q", got)
	}

	// A port the AP no longer says it has takes what was kept of it: here a
	// device once taken for a port, with a host that is there and one that
	// is not. The ports it has keep theirs, and no ports said forgets none.
	must(t, s.SeeWired("ap-3", []WiredSeen{{Port: "tun9", MAC: cam, VLAN: 1}, {Port: "tun9", MAC: desk, VLAN: 1}, {Port: "lan2", MAC: desk, VLAN: 30}}, nil))
	must(t, s.SeeWired("ap-3", []WiredSeen{{Port: "tun9", MAC: cam, VLAN: 1}, {Port: "lan2", MAC: desk, VLAN: 30}}, nil))
	if got := said([]hierarchy.NodeID{"ap-3"}, ""); got[0] != "2/3" {
		t.Errorf("before its ports are said: %q", got)
	}
	must(t, s.SeeWired("ap-3", []WiredSeen{{Port: "lan2", MAC: desk, VLAN: 30}}, []string{"lan1", "lan2"}))
	same("a port gone", said([]hierarchy.NodeID{"ap-3"}, ""), "1/1", "ap-3 lan2 "+desk+"/30 here=true first=-5m0s last=-5m0s Front desk")
	if got := said(both, ""); got[0] != "1/3" {
		t.Errorf("the other APs' hosts after it: %q", got)
	}

	// Forgotten with the attempts: those last heard longer ago than is
	// kept, here half a minute before the start.
	if _, err := s.TrimConnections(5*time.Minute + 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := said(both, ""); got[0] != "1/2" {
		t.Errorf("after forgetting: %q", got)
	}
}
