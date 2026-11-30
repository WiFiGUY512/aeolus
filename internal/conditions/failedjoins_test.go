package conditions

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// The tries to join that failed since a time (0377): a device, network,
// AP, stage and reason at a time, with how many and when; those that got
// on, and those from before, are no part of it.
func TestFailedJoins(t *testing.T) {
	s, clock := open(t)
	now := *clock
	try := func(mac string, ago time.Duration, outcome, stage, reason string) Connection {
		return Connection{MAC: mac, Started: now.Add(-ago), Network: "corp", SSID: "Corp", Band: "5g", Outcome: outcome, Stage: stage, Reason: reason, Record: json.RawMessage(`[]`)}
	}
	var list []Connection
	for i := 0; i < 12; i++ {
		list = append(list, try("aa:00:00:00:00:01", time.Duration(i+1)*20*time.Second, "failed", "key", "wrong passphrase"))
	}
	list = append(list,
		try("aa:00:00:00:00:02", time.Minute, "failed", "auth", "did not acknowledge the AP's answer"),
		try("aa:00:00:00:00:02", 2*time.Minute, "online", "internet", ""),
		try("aa:00:00:00:00:03", 30*time.Minute, "failed", "key", "wrong passphrase"))
	if _, err := s.RecordConnections("ap-1", list); err != nil {
		t.Fatal(err)
	}
	rows, err := s.FailedJoins(now.Add(-10 * time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, r := range rows {
		said = append(said, fmt.Sprintf("%s %s %s %s %q x%d", r.AP, r.Network, r.MAC, r.Stage, r.Reason, r.Count))
	}
	want := []string{`ap-1 corp aa:00:00:00:00:01 key "wrong passphrase" x12`, `ap-1 corp aa:00:00:00:00:02 auth "did not acknowledge the AP's answer" x1`}
	if len(said) != len(want) || said[0] != want[0] || said[1] != want[1] {
		t.Fatalf("%q", said)
	}
	if got := rows[0].Last.Sub(rows[0].First); got != 11*20*time.Second {
		t.Errorf("from the first to the last: %v", got)
	}
}
