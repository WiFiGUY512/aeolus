package alerts

import (
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// What the clients' tries to join that failed look like an attack of
// (0377). The APs record every try, and why it stopped (0118, 0133): from
// those alone, with nothing new asked of an AP, two things show.
//
//   - A passphrase guessed at: tries that stop at the keys with a wrong
//     passphrase, many from one device, or many between several.
//   - A flood of joins: many devices that begin to join one AP and none of
//     which finishes, as made-up devices do to fill a radio's list.

const (
	// AttackWindow is how far back the tries are looked at.
	AttackWindow = 10 * time.Minute
	// GuessFewest is how many wrong passphrases from one device in the
	// window make it one that guesses: a person who mistypes gives up, or
	// gets it right, long before.
	GuessFewest = 10
	// GuessDevices and GuessTries are how many devices, none of them
	// reaching GuessFewest, and how many wrong passphrases between them,
	// make a network one that is guessed at under changing addresses.
	GuessDevices = 5
	GuessTries   = 20
	// FloodDevices is how many devices that began to join one AP's
	// network in the window, and never got as far as its keys, make a flood.
	FloodDevices = 30
)

// The kinds of attack.
const (
	Guessing  = "passphrase-guessing"
	JoinFlood = "join-flood"
)

// Attack is what the failed tries at one AP's network look like an attack
// of: a passphrase guessed at by one device (MAC) or by several (Devices),
// or a flood of joins; with how many tries, and when.
type Attack struct {
	Kind          string
	Network, SSID string
	MAC           string
	Devices       int
	Tries         int
	First, Last   time.Time
}

// wrongPassphrase says whether a try stopped on a wrong passphrase: at the
// keys of WPA2, or at WPA3's confirm (0133).
func wrongPassphrase(f conditions.FailedJoin) bool {
	return strings.Contains(f.Reason, "wrong passphrase")
}

// Attacks is what the failed tries of AttackWindow look like, an AP at a
// time. skip names the devices left out, as the APs' own test clients,
// which try wrong passphrases on purpose.
func Attacks(rows []conditions.FailedJoin, skip func(mac string) bool) map[hierarchy.NodeID][]Attack {
	type place struct {
		ap      hierarchy.NodeID
		network string
	}
	type tally struct {
		ssid        string
		tries       map[string]int // wrong passphrases, a device
		begun       map[string]int // tries that stopped before the keys, a device
		first, last time.Time
	}
	by := map[place]*tally{}
	var order []place
	for _, f := range rows {
		mac := strings.ToLower(f.MAC)
		if f.Count <= 0 || (skip != nil && skip(mac)) {
			continue
		}
		k := place{f.AP, f.Network}
		t := by[k]
		if t == nil {
			t = &tally{ssid: f.SSID, tries: map[string]int{}, begun: map[string]int{}}
			by[k] = t
			order = append(order, k)
		}
		switch {
		case wrongPassphrase(f):
			t.tries[mac] += f.Count
		case f.Stage == "auth" || f.Stage == "assoc":
			t.begun[mac] += f.Count
		default:
			continue
		}
		if t.first.IsZero() || f.First.Before(t.first) {
			t.first = f.First
		}
		if f.Last.After(t.last) {
			t.last = f.Last
		}
	}
	out := map[hierarchy.NodeID][]Attack{}
	for _, k := range order {
		t := by[k]
		// One device that guesses, each on its own; then the rest together.
		macs := make([]string, 0, len(t.tries))
		for mac := range t.tries {
			macs = append(macs, mac)
		}
		sort.Strings(macs)
		devices, tries := 0, 0
		for _, mac := range macs {
			if n := t.tries[mac]; n >= GuessFewest {
				out[k.ap] = append(out[k.ap], Attack{Kind: Guessing, Network: k.network, SSID: t.ssid, MAC: mac, Devices: 1, Tries: n, First: t.first, Last: t.last})
				continue
			}
			devices++
			tries += t.tries[mac]
		}
		if devices >= GuessDevices && tries >= GuessTries {
			out[k.ap] = append(out[k.ap], Attack{Kind: Guessing, Network: k.network, SSID: t.ssid, Devices: devices, Tries: tries, First: t.first, Last: t.last})
		}
		if len(t.begun) >= FloodDevices {
			n := 0
			for _, c := range t.begun {
				n += c
			}
			out[k.ap] = append(out[k.ap], Attack{Kind: JoinFlood, Network: k.network, SSID: t.ssid, Devices: len(t.begun), Tries: n, First: t.first, Last: t.last})
		}
	}
	return out
}
