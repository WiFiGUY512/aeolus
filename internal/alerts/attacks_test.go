package alerts

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// rogues.known names a BSSID whole, or by its first bytes (0377).
func TestKnownByItsBeginning(t *testing.T) {
	k := KnownSet{"80:b1:e1:d6:84:f0": true, "20:97:27": true, "aa:bb:cc:dd:ee": true, "11:22:33:44": true}
	for bssid, want := range map[string]bool{
		"80:b1:e1:d6:84:f0": true, "80:b1:e1:d6:84:f1": false,
		"20:97:27:c9:41:b8": true, "20:97:28:c9:41:b8": false,
		"aa:bb:cc:dd:ee:01": true, "aa:bb:cc:dd:ef:01": false,
		"11:22:33:44:55:66": true, "11:22:33:45:55:66": false,
		"": false, "20:97:27": true,
	} {
		if got := k.Has(bssid); got != want {
			t.Errorf("%q: %v", bssid, got)
		}
	}
	if (KnownSet(nil)).Has("20:97:27:c9:41:b8") {
		t.Error("an empty set knows one")
	}
}

// An SSID that reads as one of Aeolus's, from a BSSID not the APs', is a
// suspect as one of that very name is (0377).
func TestLookalike(t *testing.T) {
	f := &Fleet{BSSIDs: map[string]bool{"02:00:00:00:00:01": true}, SSIDs: map[string]bool{"Home Wi-Fi": true, "Home_Wi-Fi_IoT": true, "Lab": true}, Addrs: map[string]bool{}}
	for ssid, want := range map[string]string{
		"Home Wi-Fi": "", "home wi-fi": "Home Wi-Fi", "HOME-WI-F1": "Home Wi-Fi", "Home  Wi-Fi": "Home Wi-Fi", "H0me W1-Fi": "Home Wi-Fi",
		"HomeWi-FiIoT": "Home_Wi-Fi_IoT", "Home Wi-Fi 2": "", "Sweet": "", "Neighbour": "",
		// Too short to be more than chance.
		"LAB": "", "lab": "", "": "",
	} {
		if got := f.Lookalike(ssid); got != want {
			t.Errorf("%q reads as %q, want %q", ssid, got, want)
		}
	}
	const stranger = "66:00:00:00:00:09"
	for _, c := range []struct {
		bssid, ssid  string
		wired, known bool
		want         string
	}{
		{stranger, "HOME-WI-F1", false, false, Suspect},
		{stranger, "HOME-WI-F1", false, true, Known},
		{stranger, "HOME-WI-F1", true, false, Rogue},
		{stranger, "Neighbour", false, false, Other},
		{"02:00:00:00:00:01", "HOME-WI-F1", false, false, Aeolus},
	} {
		if got := f.Kind(c.bssid, c.ssid, c.wired, c.known); got != c.want {
			t.Errorf("%s %q wired %v known %v: %s, want %s", c.bssid, c.ssid, c.wired, c.known, got, c.want)
		}
	}
}

// What the failed tries to join look like an attack of (0377).
func TestAttacks(t *testing.T) {
	at := now.Add(-5 * time.Minute)
	row := func(ap, mac, stage, reason string, n int) conditions.FailedJoin {
		return conditions.FailedJoin{AP: hierarchy.NodeID("ap-" + ap), Network: "corp", SSID: "Corp", MAC: mac, Stage: stage, Reason: reason, Count: n, First: at, Last: at.Add(time.Minute)}
	}
	var rows []conditions.FailedJoin
	// One device that guesses, at ap-a.
	rows = append(rows, row("a", "AA:00:00:00:00:01", "key", "wrong passphrase", 12))
	// One that mistyped a few times: nothing.
	rows = append(rows, row("a", "aa:00:00:00:00:02", "key", "wrong passphrase", 3))
	// Six devices with four wrong tries each, at ap-b: guessing under
	// changing addresses. WPA3's wrong passphrase stops at auth.
	for i := 0; i < 6; i++ {
		rows = append(rows, row("b", fmt.Sprintf("bb:00:00:00:00:%02x", i), "auth", "its WPA3 confirm did not check out: a wrong passphrase", 4))
	}
	// Thirty devices that began and never finished, at ap-c: a flood.
	for i := 0; i < 30; i++ {
		rows = append(rows, row("c", fmt.Sprintf("cc:00:00:00:00:%02x", i), "auth", "did not acknowledge the AP's answer", 2))
	}
	// Twenty-nine at ap-d: not one; and failures after the keys are no
	// part of either.
	for i := 0; i < 29; i++ {
		rows = append(rows, row("d", fmt.Sprintf("dd:00:00:00:00:%02x", i), "assoc", "it was never let on", 1))
	}
	rows = append(rows, row("d", "dd:00:00:00:00:ff", "dhcp", "no answer to its DHCP requests", 40))
	// The APs' own test client tries wrong passphrases on purpose.
	rows = append(rows, row("e", "ee:00:00:00:00:01", "key", "wrong passphrase", 50))
	got := Attacks(rows, func(mac string) bool { return mac == "ee:00:00:00:00:01" })
	said := func(ap string) string {
		var out []string
		for _, a := range got[hierarchy.NodeID("ap-"+ap)] {
			out = append(out, fmt.Sprintf("%s mac=%s devices=%d tries=%d", a.Kind, a.MAC, a.Devices, a.Tries))
		}
		return strings.Join(out, "; ")
	}
	for ap, want := range map[string]string{
		"a": "passphrase-guessing mac=aa:00:00:00:00:01 devices=1 tries=12",
		"b": "passphrase-guessing mac= devices=6 tries=24",
		"c": "join-flood mac= devices=30 tries=60",
		"d": "", "e": "",
	} {
		if s := said(ap); s != want {
			t.Errorf("ap-%s: %q, want %q", ap, s, want)
		}
	}

	// And as alerts on the AP.
	in := Input{AP: "ap-a", Name: "Hall", Now: now, Poll: time.Minute, Version: 7, Attacks: append(got["ap-a"], got["ap-c"]...)}
	in.Latest.Seen = seen(10*time.Second, 7)
	raw, _ := json.Marshal(map[string]any{"time": map[string]any{"synced": true}})
	in.Latest.State = &conditions.State{At: now.Add(-time.Minute), Version: 7, Report: raw}
	alerts := For(in)
	if k := kinds(alerts); k != "warning:passphrase-guessing warning:join-flood" {
		t.Fatalf("alerts: %q", k)
	}
	for _, a := range alerts {
		switch a.Kind {
		case Guessing:
			if a.Key != "passphrase-guessing:corp:aa:00:00:00:00:01" || !strings.Contains(a.Message, "tried 12 wrong passphrases") {
				t.Errorf("%+v", a)
			}
		case JoinFlood:
			if a.Key != "join-flood:corp" || !strings.Contains(a.Message, "30 devices began to join") {
				t.Errorf("%+v", a)
			}
		}
	}
}
