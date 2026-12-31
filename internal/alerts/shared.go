package alerts

import (
	"fmt"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/radio"
)

// The Org's own APs on one channel, with nothing keeping them apart (0483).

// Why two APs that hear each other are left on one channel: AP coordination
// is off, or the clock of one is too far off for the other to take its
// messages.
const (
	SharedOff   = "off"
	SharedClock = "clock"
)

// SharedChannel is a radio of this AP on a channel that other APs of the
// Org, which it hears or which hear it, are on too: its band and channel,
// why nothing moves them apart, and those others, the strongest first.
type SharedChannel struct {
	Band    string
	Channel int
	Why     string
	// Skew is, by clock, how far this AP's clock is ahead of the others',
	// or behind where negative: the furthest of them.
	Skew time.Duration
	With []SharedWith
}

// SharedWith is another AP on the channel: its name, its own channel, which
// may be another of the same block, how strongly the better hearer of the
// two hears the other, and whether AP coordination is off there too.
type SharedWith struct {
	Name    string
	Channel int
	Signal  float64
	Off     bool
}

// SharedLeast is how strongly one of two APs must hear the other, in dBm,
// for them to share a channel's airtime: where a radio holds back for
// another's frames. Heard more weakly, they mostly send over each other.
const SharedLeast = -82

// HelloSkew is how far apart two APs' clocks may be before each refuses the
// other's messages (0073): SKEW in the agent's rrm.uc.
const HelloSkew = 60 * time.Second

// sharedAlerts is a warning for each of the AP's radios that shares its
// channel so, with the cause and what mends it.
func sharedAlerts(in Input) []Alert {
	var out []Alert
	for _, s := range in.Shared {
		if len(s.With) == 0 {
			continue
		}
		var names, off []string
		for _, w := range s.With {
			said := fmt.Sprintf("%s (%.0f dBm", w.Name, w.Signal)
			if w.Channel != s.Channel {
				said += fmt.Sprintf(", channel %d", w.Channel)
			}
			names = append(names, said+")")
			if w.Off {
				off = append(off, w.Name)
			}
		}
		band := radio.BandName(s.Band)
		msg := fmt.Sprintf("its %s radio is on channel %d and shares its airtime with %s. ", band, s.Channel, andList(names))
		switch s.Why {
		case SharedOff:
			also := ""
			if len(off) > 0 {
				also = ", and for " + andList(off)
			}
			msg += fmt.Sprintf("AP coordination is off for it%s, so nothing moves them apart. Turn on AP coordination under Radios (rrm.enabled)", also)
		case SharedClock:
			way, by := "ahead of", s.Skew
			if by < 0 {
				way, by = "behind", -by
			}
			msg += fmt.Sprintf("AP coordination is on, but its clock is %s %s theirs, and APs refuse each other's messages past %d seconds. Check that it reaches a time server",
				ago(by), way, int(HelloSkew.Seconds()))
		default:
			continue
		}
		out = append(out, Alert{AP: in.AP, Name: in.Name, Severity: Warning, Kind: "channel-shared", Key: "channel-shared:" + s.Band,
			Short: fmt.Sprintf("shares %s channel %d", band, s.Channel), Message: msg})
	}
	return out
}
