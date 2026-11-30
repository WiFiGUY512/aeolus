package api

import (
	"regexp"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
)

// What a state report says of the AP's radios: each one's state and beacons
// (0221), the networks it has of its own, and its firmware's crashes (0310).

type radioState struct {
	Radio   string `json:"radio"`
	Band    string `json:"band"`
	Channel int    `json:"channel,omitempty"`
	Width   int    `json:"width,omitempty"`
	Clients int    `json:"clients"`
	// Whether it is up, and the power it sends at in dBm, as it runs them,
	// set by Aeolus or not. An older agent leaves them out.
	Up      *bool `json:"up,omitempty"`
	TxPower *int  `json:"txpower,omitempty"`
	// How many of its networks are on the air, of those it has but those
	// taken off the air on purpose (0201); for how long, in seconds, it has
	// had fewer on the air, and the SSIDs not on it (0216). An older agent
	// leaves them out.
	BSS      *int     `json:"bss,omitempty"`
	BSSWant  *int     `json:"bss_want,omitempty"`
	ShortFor *int     `json:"short_for,omitempty"`
	Missing  []string `json:"missing,omitempty"`
	// The beacons its networks sent and failed to send since the agent's
	// last report, over seconds (0221): where its driver says, ath11k's.
	Beacons *radioBeacons `json:"beacons,omitempty"`
}

// radioBeacons is a radio's beacons over a time (0221): those its networks
// sent, all of them together, and those that did not go out.
type radioBeacons struct {
	Sent   int64 `json:"sent"`
	Failed int64 `json:"failed"`
	Over   int   `json:"over"`
}

// beacons is what each of its radios that counts them says of its beacons
// since the agent's last report (0221, 0339).
func (st *stateReport) beacons() []conditions.RadioBeacons {
	var out []conditions.RadioBeacons
	for _, rd := range st.Radios {
		if b := rd.Beacons; b != nil {
			out = append(out, conditions.RadioBeacons{Radio: rd.Radio, Band: rd.Band, Sent: b.Sent, Failed: b.Failed, Over: b.Over})
		}
	}
	return out
}

// otherNetwork is a Wi-Fi network an AP has of its own, set on the AP and
// not by Aeolus, on one of its radios (0137): the section of its config it
// is, by which it is asked for; its SSID; its security, as OpenWrt names
// the encryption; the VLAN it is on, where its config says; whether it is
// hidden, off, offers fast transition, or carries another AP's uplink (WDS);
// and how many clients are on it.
// Nothing of its key.
type otherNetwork struct {
	Section  string `json:"section"`
	Radio    string `json:"radio"`
	Band     string `json:"band"`
	SSID     string `json:"ssid"`
	Security string `json:"security"`
	VLAN     int    `json:"vlan,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
	Off      bool   `json:"off,omitempty"`
	FT       bool   `json:"ft,omitempty"`
	// WDS says another AP may hang off it, as its uplink.
	WDS     bool `json:"wds,omitempty"`
	Clients int  `json:"clients"`
}

// otherSectionRE is a section of an AP's config, by its name, or the name
// uci gives one that has none.
var otherSectionRE = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// ok says whether one is as an agent says it. One that is not is left out
// of its AP's report, and the report kept: what someone typed on an AP
// should not cost the AP its report.
func (o otherNetwork) ok() bool {
	return otherSectionRE.MatchString(o.Section) && radioRE.MatchString(o.Radio) && (o.Band == "" || bands[o.Band]) &&
		len(o.SSID) <= 32 && len(o.Security) >= 1 && len(o.Security) <= 32 && printable(o.Security) &&
		o.VLAN >= 0 && o.VLAN <= 4094 && o.Clients >= 0 && o.Clients <= 100000
}

// check is one radio of a state report, as check has it of each.
func (rd radioState) check() error {
	if !bands[rd.Band] {
		return badRequest("radio band %q: want 2g, 5g or 6g", rd.Band)
	}
	if err := plainText("radio", rd.Radio, 32); err != nil {
		return err
	}
	if rd.Channel < 0 || rd.Width < 0 || rd.Clients < 0 {
		return badRequest("radio numbers cannot be negative")
	}
	if rd.TxPower != nil && (*rd.TxPower < 0 || *rd.TxPower > 40) {
		return badRequest("a radio's power is 0 to 40 dBm")
	}
	if (rd.BSS == nil) != (rd.BSSWant == nil) || rd.BSS != nil && (*rd.BSS < 0 || *rd.BSSWant > 64 || *rd.BSS > *rd.BSSWant) {
		return badRequest("a radio's networks on the air are 0 to the 64 it may have, with how many it has")
	}
	if rd.ShortFor != nil && (*rd.ShortFor < 0 || rd.BSS == nil || *rd.BSS == *rd.BSSWant) {
		return badRequest("a radio is short of networks on the air only where it has fewer on the air than it has")
	}
	// At most 64 networks each sending ten beacons a second.
	if b := rd.Beacons; b != nil && (b.Over < 1 || b.Over > 86400 || b.Sent < 0 || b.Failed < 0 || b.Sent+b.Failed > int64(b.Over)*640) {
		return badRequest("a radio's beacons are counts from 0 over 1 to 86400 seconds, at most 640 a second")
	}
	if len(rd.Missing) > 16 {
		return badRequest("at most 16 networks missing from a radio")
	}
	for _, s := range rd.Missing {
		if len(s) == 0 || len(s) > 32 {
			return badRequest("an SSID is 1 to 32 bytes")
		}
	}
	return nil
}

// bssidCheck is one of a state report's own BSSIDs, as check has it.
func bssidCheck(b string) error {
	if !macRE.MatchString(b) {
		return badRequest("bssids: each a MAC, such as 02:11:22:33:44:55")
	}
	return nil
}

// fwCrash is one of an AP's radios whose firmware crashed (0310), as its
// kernel's log says: how long ago, by the kernel's clock; the driver and
// its device; why, where the driver says; whether the radio came back, as
// the AP sees it now, and whether mac80211 said it lost it; the
// radios of the device, with their bands, where the AP knows them; and
// whether it is the AP's scan radio (0126).
type fwCrash struct {
	Ago       *int     `json:"ago"`
	Driver    string   `json:"driver"`
	Device    string   `json:"device"`
	Why       *string  `json:"why"`
	Recovered bool     `json:"recovered"`
	Lost      bool     `json:"lost,omitempty"`
	Radios    []string `json:"radios"`
	Bands     []string `json:"bands"`
	Scan      bool     `json:"scan,omitempty"`
}

// fwCrashesMost is the most crashes a report says.
const fwCrashesMost = 8

var fwDeviceRE = regexp.MustCompile(`^[A-Za-z0-9_.:+-]{1,64}$`)

// check refuses a firmware crash that is not well formed: how long ago, a
// driver and a device plainly named, a short why, and at most eight radios,
// plainly named, and eight bands.
func (c fwCrash) check() error {
	bad := c.Ago == nil || *c.Ago < 0 || !fwDeviceRE.MatchString(c.Driver) || len(c.Driver) > 32 || !fwDeviceRE.MatchString(c.Device) ||
		(c.Why != nil && len(*c.Why) > 60) || len(c.Radios) > 8 || len(c.Bands) > 8
	for _, r := range c.Radios {
		bad = bad || !fwDeviceRE.MatchString(r) || len(r) > 32
	}
	for _, b := range c.Bands {
		bad = bad || (b != "2g" && b != "5g" && b != "6g" && b != "60g")
	}
	if bad {
		return badRequest("fw_crashes: not a crash as the agent writes it")
	}
	return nil
}
