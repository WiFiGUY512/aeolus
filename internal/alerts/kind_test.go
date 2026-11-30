package alerts

import "testing"

// What a heard network is (0362), where more than one thing is true of
// it: one of the APs' own is theirs whatever else; a known one is known
// though it is on our wire; one on our wire is a rogue though it sends one
// of Aeolus's SSIDs; and what the folders know of a network that is
// neither is nothing to the pages.
func TestKind(t *testing.T) {
	f := &Fleet{BSSIDs: map[string]bool{"02:11:22:33:44:55": true}, SSIDs: map[string]bool{"Aeolus Lab": true}, Addrs: map[string]bool{"11:22:33:44": true}}
	for _, c := range []struct {
		why, bssid, ssid string
		wired, known     bool
		want             string
	}{
		{"one an AP names", "02:11:22:33:44:55", "Aeolus Lab", false, false, Aeolus},
		{"one an AP names, on our wire", "02:11:22:33:44:55", "Aeolus Lab", true, false, Aeolus},
		{"one made from an AP's address, on our wire and known", "06:11:22:33:44:5a", "Other", true, true, Aeolus},
		{"known, on our wire", "a8:42:a1:00:00:07", "Free WiFi", true, true, Known},
		{"known, our SSID", "a8:42:a1:00:00:07", "Aeolus Lab", false, true, Known},
		{"on our wire, another name", "a8:42:a1:00:00:07", "Free WiFi", true, false, Rogue},
		{"on our wire, our SSID", "a8:42:a1:00:00:07", "Aeolus Lab", true, false, Rogue},
		{"our SSID alone", "a8:42:a1:00:00:07", "Aeolus Lab", false, false, Suspect},
		{"another name, off our wire", "a8:42:a1:00:00:07", "Free WiFi", false, false, Other},
		{"another name, off our wire, though known", "a8:42:a1:00:00:07", "Free WiFi", false, true, Other},
		{"hidden, off our wire", "a8:42:a1:00:00:07", "", false, false, Other},
	} {
		if got := f.Kind(c.bssid, c.ssid, c.wired, c.known); got != c.want {
			t.Errorf("%s: %s, want %s", c.why, got, c.want)
		}
	}
}
