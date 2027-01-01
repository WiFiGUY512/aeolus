package alerts

import (
	"slices"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/journey"
)

// What the manager knows of one AP, which its alerts are worked out from,
// and the bounds they are judged by.

// Input is what the manager knows of one AP.
type Input struct {
	AP         hierarchy.NodeID
	Name       string
	Now        time.Time
	Poll       time.Duration // between its config polls; 60 s unless set
	Unassigned bool          // waiting in Landing Zone
	Version    int64         // the config version it should run
	Since      time.Time     // when that version was made; zero if unknown
	WantsAgent string        // the agent bundle it should run (0079); empty if unknown
	Problems   []string      // why the manager holds its config, if it does
	Latest     conditions.Latest
	Fleet      *Fleet         // what is the fleet's own, to tell a stranger's network (0105)
	Known      KnownSet       // BSSIDs its folders' rogues.known say are no rogues (0106)
	Attacks    []Attack       // what its clients' failed joins look like an attack of (0377)
	Tests      []FailingTest  // its networks that fail their client tests here (0123)
	Joins      []FailingJoins // its networks clients cannot get on (0127)
	Rejoins    []Rejoining    // its clients that come online again and again (0190)
	Stuck      []Stuck        // clients that ask for their network and never try to join (0410)
	Struggles  []Struggling   // named clients that struggle on it (0233)
	PinsMoved  []PinMoved     // clients pinned to it heard far weaker than their usual here (0340)
	SlowRadios []SlowRadio    // its radios whose last client tests ran under a third of the usual (0242)
	OnRogue    []OnRogue      // clients of the APs' its scan radio heard on a rogue (0160)
	BLESilent  []BLESilent    // Bluetooth devices people named, this AP heard last, that no AP has heard for a day (0220)
	// DHCPServers is, by network, the DHCP servers its config says it has,
	// by address or MAC in lower case (0160): only another is an alert.
	DHCPServers map[string][]string
	// Connections is what its internet connections are called, by ID, where
	// it is the gateway (0470).
	Connections map[string]string
	// Testers says whether a MAC, in lower case, is one of Aeolus's own
	// test clients (0393): an AP's scan radio, joined to a network as a
	// client for a test (0121). What it asks a DHCP server is no client's
	// request, and its test says how it went.
	Testers func(mac string) bool
	// NoCountry says that no folder of its sets system.country (0487).
	NoCountry bool
	// OneNetwork is the SSIDs of its networks and their VLAN, where they are
	// all one private network (0487); none where they are not.
	OneNetwork     []string
	OneNetworkVLAN int
	// Again is where it enrolled again from, its token lost, where it waits
	// for a person to let it back in (0223).
	Again string
	// Zone is the time zone its config sets, system.tz, "" where none is
	// (0262). OnClock is what its config has the AP run by its own clock's
	// hours, and ByZone what the manager runs for it by Zone's: each as
	// "RRM's planned moves (02:00-05:00)".
	Zone            string
	OnClock, ByZone []string
	// Reports is what the manager could not take of its state reports in
	// the last ReportTroubleFor (0290); nil where it took them all.
	Reports *ReportTrouble
	// Minutes is when the newest minute the manager keeps of its radios
	// began (0311); nil where it was not looked up.
	Minutes *Minutes
	// Beacons is what each of its radios' beacons came to over the reports
	// of the last BeaconsWindow (0339); nil where none counts them, or they
	// were not looked up.
	Beacons []conditions.RadioBeacons
	// Firmware is how it stands in its folders' rollout, where that is not
	// as it should be (0367); nil otherwise.
	Firmware *Firmware
	// Uplink is what its uplink ports' minutes came to over the last
	// UplinkLossWindow (0351), the oldest first; nil where it was not looked
	// up, or none came.
	Uplink []conditions.UplinkMinute
	// Own is when Aeolus restarted its network itself in that time (0487),
	// looked up only where its uplink lost its link.
	Own []OwnRestart
	// Air is what its Wi-Fi clients were sent and sent, all its radios
	// together, a minute at a time over the last UplinkBusyWindow (0404):
	// worked out only where its uplink ran full, to say whose traffic that
	// was.
	Air []AirMinute
	// RadioMinutes is what its radios' minutes came to over the last
	// RadioMinutesWindow (0408), by radio, the oldest first; nil where they
	// were not looked up, or none came.
	RadioMinutes []conditions.RadioMinute
	// Shared is its radios on a channel another of the Org's APs in reach is
	// on, with nothing to move them apart (0483).
	Shared []SharedChannel
}

// AirMinute is what an AP's Wi-Fi clients were sent (In) and sent (Out)
// over one minute, all its radios together, in bytes (0404).
type AirMinute struct {
	At      time.Time
	In, Out int64
}

// Firmware is how an AP stands in its folders' firmware rollout, where a
// person has something to do (0367): its own checks turned the image down
// (refused), it came back on another release or never restarted
// (not-taken), it has not been heard from since it said it flashes
// (not-back), or none of the releases has an image for its board
// (no-image).
type Firmware struct {
	State   string
	Release string     // the release it should run; the releases named, where none has an image for it
	Runs    string     // the release it runs, where it says
	Why     string     // what it or the manager says of it
	Since   *time.Time // when its flash was asked
	Waiting int        // how many other APs wait behind it
}

// MinutesQuiet is how long an AP that calls, and has been up, may serve
// networks on a radio whose minutes do not come before that is an alert
// (0311): twice the 5 minutes after which its agent starts the sampler
// again (0307).
const MinutesQuiet = 10 * time.Minute

// Minutes is when the newest minute the manager keeps of an AP's radios
// began (0311): of each radio, over the last MinutesLooked; and of any
// radio, of all it keeps, zero where it keeps none.
type Minutes struct {
	Radios map[string]time.Time
	Last   time.Time
}

// MinutesLooked is how far back the newest minute of each radio is looked
// for (0311).
const MinutesLooked = 24 * time.Hour

// ReportTroubleFor is how long a state report the manager refused, or took
// with elements left out, is said in an alert (0290).
const ReportTroubleFor = 15 * time.Minute

// ReportTrouble is what the manager could not take of an AP's state reports
// in the last ReportTroubleFor (0290): how many it sent, how many of them
// were refused whole, why the latest was, and since when they have been;
// and each list of them that had elements left out.
type ReportTrouble struct {
	Reports, Refused int
	Why              string
	Since            time.Time
	Trimmed          []ListTrimmed
}

// ListTrimmed is one list of an AP's state reports, as clients or
// rrm.neighbours, that held elements the manager could not read, or that
// did not pass, and took without them (0290): in how many reports; in the
// latest, how many of how many, or that it was no list at all and left out
// whole; why; and since when. Part says it is no list but one object of a
// report, taken whole or left out whole (0379).
type ListTrimmed struct {
	Field       string
	Reports     int
	Dropped, Of int
	Whole       bool
	Part        bool
	Why         string
	Since       time.Time
}

// OnRogue is a client the APs serve that this AP's scan radio heard sending
// to an AP that is not one of them, nor known (0160): as an evil twin of
// one of the networks would have it, or a network it was given by hand.
// Who is how it is called; Since, when it was first heard there, and Last,
// when it was last (0401).
type OnRogue struct {
	MAC, Who, BSSID, SSID string
	Since, Last           *time.Time
}

// DHCPKnown says whether a DHCP server, by its address and MAC, is one of
// those a network says it has (0160), by either, in any case.
func DHCPKnown(known []string, id, mac string) bool {
	for _, k := range known {
		if strings.EqualFold(k, id) || strings.EqualFold(k, mac) {
			return true
		}
	}
	return false
}

// dhcpHeard is a DHCP server an AP heard answer: the address it gave as its
// own, and its MAC.
type dhcpHeard struct {
	ID  string `json:"id"`
	MAC string `json:"mac"`
}

// DHCPNoAddress says whether a DHCP server's id, as an AP heard it, is no
// address of its own: what an answer gives that names none, as some
// servers' NAKs and broadcast answers do (2026-10-25: the tower switch's
// came as 0.0.0.0 and 255.255.255.255 beside its 192.168.1.254).
func DHCPNoAddress(id string) bool {
	return id == "" || id == "0.0.0.0" || id == "255.255.255.255"
}

// FoldDHCP folds each DHCP server heard with no address of its own into
// one of the same MAC, the one that gave an address where there is one:
// one server, not two. merge adds what the folded one says into the one it
// is folded into. Two of one MAC that each gave an address, as servers
// behind one relay, stay two.
func FoldDHCP[S any](servers []S, id, mac func(S) string, merge func(into *S, from S)) []S {
	out := make([]S, 0, len(servers))
	for _, s := range servers {
		if !DHCPNoAddress(id(s)) {
			out = append(out, s)
		}
	}
	for _, s := range servers {
		if !DHCPNoAddress(id(s)) {
			continue
		}
		same := func(o S) bool { return strings.EqualFold(mac(o), mac(s)) }
		i := slices.IndexFunc(out, func(o S) bool { return same(o) && !DHCPNoAddress(id(o)) })
		if i < 0 {
			i = slices.IndexFunc(out, same)
		}
		if i < 0 {
			out = append(out, s)
		} else if merge != nil {
			merge(&out[i], s)
		}
	}
	return out
}

// BLESilent is a Bluetooth device a person named that this AP heard last,
// and that no AP has heard since LastAt (0220).
type BLESilent struct {
	MAC, Name string
	LastAt    time.Time
}

// BLESilentAfter is how long a named Bluetooth device may go unheard before
// it is an alert: a sensor that says something every few minutes has gone
// quiet, its battery run down, or it was taken away. BLESilentFor is how
// long it stays one: past it, it is gone, and no news.
const (
	BLESilentAfter = 24 * time.Hour
	BLESilentFor   = 30 * 24 * time.Hour
)

// OnRogueFor is how recently a client must have been heard on a rogue for
// it to be an alert: it ends once the client is heard there no more.
const OnRogueFor = 15 * time.Minute

// Struggling is a client a person named that struggles on this AP (0233):
// who, by its name and MAC; how, a reason each; and since when.
type Struggling struct {
	MAC, Who string
	Why      []string
	Since    *time.Time
	// Last is when the last of what it struggles by happened (0401): its
	// last move between the bands, or its last busy minute.
	Last *time.Time
	// Better is where it did better lately (0309), where it did.
	Better *BetterPlace
}

// PinMoved is a client pinned to this AP (0319) that it has heard far
// weaker of late than it usually does (0340): moved, it may be pinned to an
// AP that is no longer its best. Its signal here over the last
// PinMovedRecent, at its middle, and its usual here, before that; since
// when it was weak; and where it did better lately, where it did.
type PinMoved struct {
	MAC, Who   string
	Band       string
	Now, Usual int
	Since      *time.Time
	// Last is its last minute here heard that weakly (0401).
	Last   *time.Time
	Better *BetterPlace
}

// A pinned client has moved (0340) where, over the last PinMovedRecent,
// PinMovedMinutes of its minutes or more heard it here at PinMovedWeak dBm
// or weaker at their middle, and PinMovedDB or more weaker than its usual
// here, the middle of its minutes over the PinMovedUsual before the last
// PinMovedGap, of PinMovedUsualMinutes at least: a client heard at -55 for
// a week and at -84 for half an hour was carried off.
const (
	PinMovedRecent       = 30 * time.Minute
	PinMovedMinutes      = 20
	PinMovedWeak         = -78
	PinMovedDB           = 10
	PinMovedUsual        = 7 * 24 * time.Hour
	PinMovedGap          = time.Hour
	PinMovedUsualMinutes = 60
)

// BetterPlace is an AP and band where a struggling client did well in the
// last two days (0309): its name, the band, the middle signal it was heard
// at there and the share of what was sent to it that was sent again, over
// how many busy minutes.
type BetterPlace struct {
	AP      string
	Band    string
	Signal  int
	Resent  float64
	Minutes int
}

// SlowRadio is a radio of this AP whose last client tests each ran under a
// third of what their testers usually get from it (0242): its band; the
// tests, the newest first; and since when, the oldest of them.
type SlowRadio struct {
	Band  string
	Tests []SlowTest
	Since *time.Time
	// Last is when the newest of them ran (0398).
	Last *time.Time
}

// SlowTest is one of them: which AP tested; what it got each way, in
// Mbit/s; what that tester usually gets from this radio; and which way
// it was slow.
type SlowTest struct {
	Tester             string
	Down, Up           *float64
	UsualDown, UsualUp *float64
	SlowDown, SlowUp   bool
}

// Rejoining is a client that came online at this AP again and again in the
// last hour (0190): it got on each time, and dropped its connection itself
// a minute or so in. Who it is, by the name it has and its MAC; how many
// times; about how long each time lasted; and since when. Same and Stays
// are the other APs it came online at in that hour, by name (0200): where
// it did the same, and where it stayed.
type Rejoining struct {
	MAC   string
	Who   string
	Times int
	Every time.Duration
	Since *time.Time
	// Last is when it last came online here (0398).
	Last        *time.Time
	Same, Stays []string
	// Heard is how strongly this AP, and the others, heard it as it came
	// (0312).
	Heard journey.Signals
}

// Stuck is a client that has asked for its network by name for a while,
// and never tried to join (0410): a device that keeps to the channel it was
// set up on, where no AP serves its network well any more. It is this AP's
// where the client was last on here, or this AP heard it best. Who it is;
// the network's SSID; since when it asks; the band and the channel it is
// heard asking on most; the APs that heard it, the most first; and the AP
// it was last on, when, and that AP's channel on the band now.
type Stuck struct {
	MAC, Who, SSID string
	Since          *time.Time
	Band           string
	Channel        int
	Heard          []StuckHeard
	LastOn         string
	LastSeen       *time.Time
	LastOnChannel  int
	// Last is when it was last heard asking.
	Last *time.Time
}

// StuckHeard is an AP that heard a stuck client asking: by name, on which
// channel, how strongly at best, and how many times.
type StuckHeard struct {
	AP      string
	Channel int
	Best    *int
	Count   int
}

// FailingJoins is a network clients cannot get on at this AP (0127): of
// those let on to it here in the last hour, how many got no further; where
// most of them stopped and why, as the AP put it; and since when.
type FailingJoins struct {
	Network string
	SSID    string
	LetOn   int
	Failed  int
	Stage   string
	Reason  string
	Since   *time.Time
	// Last is when the latest of those clients last got no further (0401).
	Last *time.Time
}

// FailingTest is a network that failed its last two client tests on this AP
// (0121, 0123): which, on which band, the AP whose scan radio tried it, by
// name, this AP itself where Itself; where the latest test stopped and
// why; and since when.
type FailingTest struct {
	Network string
	SSID    string
	Band    string
	Tester  string
	Itself  bool
	// How strongly the tester had the AP, in dBm, where its latest test
	// says: a failure from far off may be the distance's.
	Signal *float64
	Stage  string
	Reason string
	Since  *time.Time
	// Last is when its latest test ran (0398).
	Last *time.Time
}

// Fleet is what the APs together call their own (0105): every BSSID an AP
// reported as its own; every SSID of Aeolus's networks, as Heard makes
// them; and the middle four bytes of every address an AP calls its own
// (0160). A radio makes its BSSIDs from its address by changing the first
// and last bytes, and a C-360 hands them out anew when a radio starts
// again, so one an AP no longer names is still its own.
type Fleet struct {
	BSSIDs map[string]bool
	SSIDs  map[string]bool
	Addrs  map[string]bool
}

// Middle is the four bytes of a MAC between its first and last, as Fleet's
// Addrs keeps them, or "" for what is no MAC.
func Middle(mac string) string {
	if len(mac) != 17 {
		return ""
	}
	return strings.ToLower(mac[3:14])
}

// Own says whether a BSSID is one of the APs': one an AP names, or one made
// from an AP's address (0160).
func (f *Fleet) Own(bssid string) bool {
	if f.BSSIDs[bssid] {
		return true
	}
	m := Middle(bssid)
	return m != "" && f.Addrs[m]
}

// What a network an AP hears is to it (0362), most pressing first. The
// pages and the alerts all ask Kind, so each word means one thing.
const (
	Rogue   = "rogue"   // not one of the APs', and on our wire: in the network for certain
	Suspect = "suspect" // one of Aeolus's SSIDs from an AP not theirs, not seen on our wire
	Known   = "known"   // either, where the AP's folders' rogues.known name it
	Aeolus  = "aeolus"  // one of the APs' own
	Other   = "other"   // another network, off our wire
)

// Kinds is what a heard network can be, most pressing first.
var Kinds = []string{Rogue, Suspect, Known, Aeolus, Other}

// KnownSet is the BSSIDs an AP's folders say are no rogues (0106), in lower
// case: each whole, or the first three, four or five bytes of those it is
// to cover (0377), as a maker's prefix, or a radio's whose last byte
// changes with each network it sends.
type KnownSet map[string]bool

// Has says whether the set names a BSSID, whole or by its beginning.
func (k KnownSet) Has(bssid string) bool {
	if k[bssid] {
		return true
	}
	for _, n := range []int{14, 11, 8} {
		if len(bssid) > n && k[bssid[:n]] {
			return true
		}
	}
	return false
}

// fold is an SSID as it reads at a glance (0377): without its case, its
// spaces and its joining marks, and with the digits and signs that stand
// in for letters read as those letters.
func fold(ssid string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(ssid) {
		switch c {
		case ' ', '_', '-', '.':
			continue
		case '0':
			c = 'o'
		case '1', 'i', '|', '!':
			c = 'l'
		case '3':
			c = 'e'
		case '4', '@':
			c = 'a'
		case '5', '$':
			c = 's'
		case '7':
			c = 't'
		}
		b.WriteRune(c)
	}
	return b.String()
}

// likeFewest is how many letters an SSID must read as to be taken for
// another's look-alike: shorter names are alike by chance.
const likeFewest = 5

// Lookalike is the one of Aeolus's SSIDs another reads as at a glance
// (0377), where it is not that SSID itself: "Home W1-Fi" beside
// "Home Wi-Fi". "" where it is one of Aeolus's own, or reads as none.
func (f *Fleet) Lookalike(ssid string) string {
	if f.SSIDs[ssid] {
		return ""
	}
	as := fold(ssid)
	if len(as) < likeFewest {
		return ""
	}
	like := ""
	for own := range f.SSIDs {
		if fold(own) == as && (like == "" || own < like) {
			like = own
		}
	}
	return like
}

// Kind says what a network one AP hears is to it (0362), by its BSSID and
// SSID, whether a scan radio found it on our wire, and whether the AP's
// folders know it. An SSID that reads as one of Aeolus's (0377) is taken
// as one of them is: from a BSSID not the APs', it is a suspect.
func (f *Fleet) Kind(bssid, ssid string, wired, known bool) string {
	switch {
	case f.Own(bssid):
		return Aeolus
	case !wired && !f.SSIDs[ssid] && f.Lookalike(ssid) == "":
		return Other
	case known:
		return Known
	case wired:
		return Rogue
	}
	return Suspect
}

// Heard is an SSID as an AP reports one it hears: its first 32 bytes,
// each not printable ASCII a ?, so Café is heard as Caf??.
func Heard(ssid string) string {
	b := []byte(ssid)
	if len(b) > 32 {
		b = b[:32]
	}
	for i, c := range b {
		if c < ' ' || c > '~' {
			b[i] = '?'
		}
	}
	return string(b)
}

// minUnanswered is how many of its clients' DHCP requests a network must
// leave unanswered in ten minutes, with none answered, to be silent.
const minUnanswered = 2

// RadioShortAfter is how long a radio must have had fewer of its networks
// on the air than it has before it is an alert (0216): past a config
// applied, a restart of the Wi-Fi, a driver loaded again; the AP does not
// count the minute a DFS channel listens for radar before it may send.
const RadioShortAfter = 4 * time.Minute

// A radio is at no power (0408) where it said it sent at RadioNoPower dBm
// or less in each of its newest RadioNoPowerMinutes minutes, of the last
// RadioMinutesWindow. A radio that starts may say 0 dBm for a moment, and
// a minute; one whose firmware came up wrong says it until it is started
// again. In the lab no radio that was well said it two minutes running in
// four days, and power control goes no lower than 8 dBm (0077).
const (
	RadioNoPower        = 0
	RadioNoPowerMinutes = 3
	RadioMinutesWindow  = 15 * time.Minute
)

// IoTRadioStartsIn is how long an AP has been up before a daemon of its
// Thread and Zigbee radio that does not run is an alert (0384): they start
// one after the other, each once what it needs is there.
const IoTRadioStartsIn = 5 * time.Minute

// IoTRadioResetFor is how long after its Thread and Zigbee radio reset
// itself an AP has an alert for it (0391).
const IoTRadioResetFor = 6 * time.Hour

// A radio's beacons that did not go out (0221) are an alert at one in
// fifty, BeaconsFailingPct, over the reports of the last BeaconsWindow
// (0339), once they cover BeaconsSpan of it; and at least BeaconsFewest of
// them, so the few of a short time say nothing. Before they cover
// BeaconsSpan, as an AP starts, only one in ten, BeaconsStuckPct, is.
//
// A healthy radio misses well under one in a hundred: the five ath11k APs
// missed 0.19 to 0.35% on 2.4 GHz, 0.04 to 0.15% on 5 GHz and 0.02 to
// 0.03% on 6 GHz over a day (B169). They miss in bursts, of up to 5% over a
// minute, every hour or so on each AP, and the bursts of one AP are not
// another's: no harm to its clients, who leave only after a run of
// beacons missed. Judged a report at a time, one in fifty was an alert 63
// times in a week; over half an hour, the worst of two days was 1.65%.
const (
	BeaconsFailingPct = 2
	BeaconsStuckPct   = 10
	BeaconsFewest     = 30
	BeaconsWindow     = 30 * time.Minute
	BeaconsSpan       = 15 * time.Minute
)

// BeaconsJudged is the share of its beacons, in percent, at which a
// radio's over the last BeaconsWindow are an alert, and whether these are
// (0221, 0339): BeaconsFailingPct once they cover BeaconsSpan,
// BeaconsStuckPct before, and at least BeaconsFewest failed. The Radios
// page judges the half hours it shows by it too (0350).
func BeaconsJudged(b conditions.RadioBeacons) (pct int64, alert bool) {
	pct = BeaconsFailingPct
	if time.Duration(b.Over)*time.Second < BeaconsSpan {
		pct = BeaconsStuckPct
	}
	return pct, b.Failed >= BeaconsFewest && b.Failed*100 >= pct*(b.Sent+b.Failed)
}

// The wire as a choke point (0351). A minute of an uplink port is full where
// its busiest five seconds ran at UplinkFullPct of its link or more, either
// way, or its average did at UplinkAvgPct: UplinkFullMinutes of them in the
// last UplinkBusyWindow are an alert, as its clients were held back there by
// the wire and not the Wi-Fi. UplinkErrorsFewest errors in the last
// UplinkBusyWindow are one, and so is a link lost UplinkLossesFewest times
// in the last UplinkLossWindow. A healthy uplink in the lab had no errors and
// no link lost in days (2026-11-11).
const (
	// A core is pinned (0405) where it was this busy, in percent of itself,
	// over the time since the AP's last report; and it was handling packets
	// where that much of it went on softirqs.
	CorePinned        = 90
	CoreSoftirq       = 50
	UplinkFullPct     = 90
	UplinkAvgPct      = 70
	UplinkFullMinutes = 3
	// A full uplink's traffic is its Wi-Fi clients' where they moved this
	// share of it or more, the way it was full, in its full minutes (0404).
	UplinkAirShare     = 0.5
	UplinkBusyWindow   = 15 * time.Minute
	UplinkErrorsFewest = 10
	UplinkLossesFewest = 2
	UplinkLossWindow   = time.Hour
)

// Aeolus's own restarts of an AP's network (0487): OwnLosses links lost are
// put down to each, from OwnSlack before the AP enrolled to OwnJoin after,
// and from OwnApply before it said how an apply went to OwnSlack after. An
// apply waits up to 90 seconds for the manager and 150 for the Wi-Fi before
// it says so. OwnSlack is for a clock that is not the manager's.
const (
	OwnLosses = 2
	OwnJoin   = time.Minute
	OwnApply  = 5 * time.Minute
	OwnSlack  = time.Minute
)

// StateEvery is how often an AP reports its state (0040); a report older
// than three of these is too old to speak for the AP now.
const StateEvery = 5 * time.Minute

// Offline is how long an AP may be silent before it is called offline:
// three of its polls and half a minute, and never under five minutes, so a
// restart or a slow poll is not an alert.
func Offline(poll time.Duration) time.Duration {
	if poll <= 0 {
		poll = time.Minute
	}
	return max(3*poll+30*time.Second, 5*time.Minute)
}
