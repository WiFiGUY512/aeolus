package alerts

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/oui"
)

// The alerts an AP's own state report gives: the parts of a report alerts
// read, and what each says is wrong.

// fromReport is the alerts an AP's latest state report gives: each thing
// the report itself says is wrong, since when the report says it began.
func fromReport(in Input, st *conditions.State) []Alert {
	var r report
	if json.Unmarshal(st.Report, &r) != nil {
		return nil
	}
	var out []Alert
	// Since is when the report says the cause began, where it says, by how
	// long before it was made; else when the report was made.
	var ago *int
	add := func(sev, kind, subject, short, msg string) {
		key := kind
		if subject != "" {
			key += ":" + subject
		}
		since := st.At
		if ago != nil && *ago >= 0 {
			since = st.At.Add(-time.Duration(*ago) * time.Second)
		}
		ago = nil
		out = append(out, Alert{AP: in.AP, Name: in.Name, Severity: sev, Kind: kind, Key: key, Short: short, Message: msg, Since: &since})
	}
	// past says the alert just added stands on what happened when it says
	// it began, and not on what is so now (0398): a thing that is over, said
	// for a while after.
	past := func() {
		a := &out[len(out)-1]
		a.Last = a.Since
	}
	if r.WirelessMissing {
		add(Critical, "wireless-missing", "", "netifd lost the radios", "netifd lost its network.wireless object: the radios run, but nothing sees them or their clients until the network restarts")
	}
	// A radio with networks it has not on the air, past a restart or an
	// apply (0216): none of them, and its clients have no service on that
	// band here; some, and theirs have none.
	for _, rd := range r.Radios {
		if rd.BSS == nil || rd.BSSWant == nil || rd.ShortFor == nil || *rd.BSSWant == 0 || time.Duration(*rd.ShortFor)*time.Second < RadioShortAfter {
			continue
		}
		ago = rd.ShortFor
		if *rd.BSS == 0 {
			add(Critical, "radio-down", rd.Band, bandName(rd.Band)+" off the air", fmt.Sprintf("its %s radio (%s) has none of its %d networks on the air: their clients have no %s service here",
				bandName(rd.Band), rd.Radio, *rd.BSSWant, bandName(rd.Band)))
			continue
		}
		which := ""
		if len(rd.Missing) > 0 {
			which = " (" + strings.Join(rd.Missing, ", ") + ")"
		}
		add(Warning, "radio-short", rd.Band, fmt.Sprintf("%d %s networks off the air", *rd.BSSWant-*rd.BSS, bandName(rd.Band)), fmt.Sprintf("%d of its %d networks on %s are not on the air%s: their clients have no %s service here",
			*rd.BSSWant-*rd.BSS, *rd.BSSWant, bandName(rd.Band), which, bandName(rd.Band)))
	}
	// No country (0487): OpenWrt's own is 00, which hostapd takes for the
	// world's rules on 2.4 and 5 GHz, and refuses on 6 GHz.
	if in.NoCountry && len(r.Radios) > 0 {
		what := "its radios keep to what every country allows, with fewer channels and less power"
		for _, rd := range r.Radios {
			if rd.Band == "6g" {
				what = "6 GHz may not start, and its other radios keep to what every country allows"
			}
		}
		add(Warning, "no-country", "", "no country set", "no country is set for it: unless one was set on the AP itself, "+what+". Set Country in its site's Settings, under More settings")
	}
	// A radio with networks on the air that says it sends at no power,
	// minute after minute (0408): they are there, and reach a fraction of
	// how far they should. Not one the report says has none on the air now,
	// which is radio-down's.
	for _, p := range noPower(in.RadioMinutes, in.Now) {
		down := false
		for _, rd := range r.Radios {
			if rd.Radio == p.Radio && rd.BSS != nil && *rd.BSS == 0 {
				down = true
			}
		}
		if down {
			continue
		}
		since := int(st.At.Sub(p.Since) / time.Second)
		ago = &since
		add(Warning, "radio-no-power", p.Band, bandName(p.Band)+" at no power", fmt.Sprintf("its %s radio (%s) has its networks on the air and says it sends at %d dBm: they reach a fraction of how far they should, and clients a little way off lose them. A radio's firmware can come up so after a restart; starting the AP again puts it right",
			bandName(p.Band), p.Radio, p.Power))
	}
	// A radio whose beacons do not go out (0221): its clients count the
	// beacons they miss, and leave an AP after a few in a row. Over the
	// last half hour (0339), not a report's minutes.
	for _, b := range in.Beacons {
		if _, on := BeaconsJudged(b); !on {
			continue
		}
		over := fmt.Sprintf("%d seconds", b.Over)
		if b.Over >= 120 {
			over = fmt.Sprintf("%d minutes", (b.Over+30)/60)
		}
		ago = nil
		add(Warning, "beacons", b.Band, bandName(b.Band)+" beacons not going out", fmt.Sprintf("%.1f%% of its beacons on %s did not go out over the last %s (%d of %d): its clients may lose it. The channel is too busy to send on, or the radio is stuck",
			100*float64(b.Failed)/float64(b.Sent+b.Failed), bandName(b.Band), over, b.Failed, b.Sent+b.Failed))
	}
	// The wire as a choke point (0351): a port that links slower than both
	// ends offer, or at half duplex; and an uplink port that ran full, had
	// errors, or lost its link, by its minutes.
	for _, p := range r.Ports {
		m := linkSpeedRE.FindStringSubmatch(p.Speed)
		if !p.Up || m == nil {
			continue
		}
		speed, _ := strconv.Atoi(m[1])
		if m[2] == "H" {
			add(Warning, "link-half", p.Name, p.Name+" at half duplex", fmt.Sprintf("%s runs at half duplex, at %s: it and the switch disagree on how to talk, and their frames collide. Have both ends negotiate", p.Name, linkRate(speed)))
		}
		if p.Max != nil && p.PartnerMax != nil && speed > 0 && speed < min(*p.Max, *p.PartnerMax) {
			best := min(*p.Max, *p.PartnerMax)
			add(Warning, "link-slow", p.Name, fmt.Sprintf("%s at %s, not %s", p.Name, linkRate(speed), linkRate(best)), fmt.Sprintf("%s links at %s, though it and the switch both offer %s: a cable, a connector or the switch port holds it back", p.Name, linkRate(speed), linkRate(best)))
		}
	}
	for _, u := range uplinkTrouble(in.Uplink, in.Air, in.Own, in.Now) {
		if u.Full >= UplinkFullMinutes {
			way, whose := "into the AP, to its clients", "there the wire, not the Wi-Fi, held its clients back"
			if u.PeakOut {
				way = "out of the AP, from its clients"
			}
			// Not its Wi-Fi clients' where they moved under half of it
			// (0404): the AP's own traffic, as a test run on it or what
			// it fetches, or that of what is plugged in to it.
			if u.Air != nil && *u.Air < UplinkAirShare {
				way = "into the AP"
				if u.PeakOut {
					way = "out of the AP"
				}
				whose = fmt.Sprintf("its Wi-Fi clients moved %d%% of that, so it was the AP's own traffic, or that of what is plugged in to it", int(100**u.Air+0.5))
			}
			add(Warning, "uplink-full", u.Port, "uplink "+u.Port+" full", fmt.Sprintf("%s, its %s uplink, ran full in %d minutes of the last %d, at %s at its busiest, %s: %s",
				u.Port, linkRate(u.Speed), u.Full, int(UplinkBusyWindow/time.Minute), mbitRate(u.Peak), way, whose))
		}
		if u.Errors >= UplinkErrorsFewest {
			add(Warning, "uplink-errors", u.Port, fmt.Sprintf("uplink %s: %d errors", u.Port, u.Errors), fmt.Sprintf("%s, its uplink, had %d errors in the last %d minutes: a cable, a connector or the switch port is at fault, and what they spoil is sent again",
				u.Port, u.Errors, int(UplinkBusyWindow/time.Minute)))
		}
		if u.Losses >= UplinkLossesFewest {
			add(Warning, "uplink-flaps", u.Port, fmt.Sprintf("uplink %s lost its link %d times", u.Port, u.Losses), fmt.Sprintf("%s, its uplink, lost its link %d times in the last hour: each time, its clients reach nothing until it is back. A cable, a connector, the switch port, or its power",
				u.Port, u.Losses))
		}
	}
	// An update that failed is news only while the bundle it was to is
	// still the one the AP should run, and it does not run it (0079).
	if u := r.Agent; u != nil && u.Update != nil && (u.Update.State == "failed" || u.Update.State == "rolled-back") &&
		in.WantsAgent != "" && u.Update.Hash == in.WantsAgent && u.Hash != in.WantsAgent {
		ago = u.Update.Ago
		add(Warning, "agent-update", u.Update.Version, "agent update "+u.Update.State, fmt.Sprintf("the agent update to %s %s: %s", u.Update.Version, u.Update.State, u.Update.Why))
	}
	for _, net := range sortedKeys(r.Transports) {
		t := r.Transports[net]
		switch {
		case t.Active == "none":
			add(Critical, "no-transport", net, net+" has no transport", fmt.Sprintf("network %s has no transport in its bridge: its clients reach nothing", net))
		case t.CannotSwitch != "":
			add(Warning, "cannot-switch", net, net+" cannot switch", fmt.Sprintf("network %s cannot switch: %s", net, t.CannotSwitch))
		case t.Active == "fallback":
			add(Warning, "on-fallback", net, net+" on its fallback", fmt.Sprintf("network %s runs on its fallback: its primary is down", net))
		}
	}
	// A network that went off the air on this AP while it cannot reach its
	// way on, as it was set to (0201).
	for _, net := range sortedKeys(r.OffAir) {
		if o := r.OffAir[net]; o.Off {
			why := o.Why
			if why == "" {
				why = "its way on does not answer"
			}
			ago = o.Ago
			add(Warning, "off-air", net, net+" off the air here", fmt.Sprintf("network %s is off the air on this AP: %s, so its clients join another AP or network until it answers", net, why))
		}
	}
	gatewayAlerts(in, &r, func(since *int, sev, kind, subject, short, msg string) {
		ago = since
		add(sev, kind, subject, short, msg)
	})
	// A radio whose firmware crashed (0310), the latest crash of each
	// device: one that did not come back stays down until its driver is
	// bound again, which a restart of the AP does, unless it serves again;
	// one that did dropped its clients as it restarted, and is said for
	// FWCrashFor.
	latest := map[string]int{}
	for i, c := range r.FWCrashes {
		latest[c.Device] = i
	}
	for _, dev := range sortedKeys(latest) {
		c := r.FWCrashes[latest[dev]]
		if c.Ago == nil {
			continue
		}
		what, part := "a radio ("+c.Driver+" "+c.Device+")", "a radio"
		if len(c.Bands) > 0 {
			var bs []string
			for _, b := range c.Bands {
				bs = append(bs, bandName(b))
			}
			part = andList(bs) + " radio"
			if len(c.Bands) > 1 {
				part += "s"
			}
			what = "its " + part + " (" + strings.Join(c.Radios, ", ") + ")"
		}
		why := ""
		if c.Why != nil && *c.Why != "" {
			why = " (" + *c.Why + ")"
		}
		// The scan radio (0126) serves no client: its crash is a warning,
		// and it is over only with the AP's restart, as it serves nothing.
		if c.Scan {
			what, part = "its scan radio ("+strings.Join(c.Radios, ", ")+")", "scan radio"
			ago = c.Ago
			if !c.Recovered && starting(c.Lost, *c.Ago) {
				add(Warning, "fw-crash", dev, part+" firmware starting again", fmt.Sprintf("the firmware of %s crashed%s and is starting again", what, why))
			} else if !c.Recovered {
				add(Warning, "fw-crash", dev, part+" firmware down", fmt.Sprintf("the firmware of %s crashed%s and it did not come back: its surveys and client tests stop until a restart of the AP", what, why))
			} else if time.Duration(*c.Ago)*time.Second < FWCrashFor {
				add(Warning, "fw-crash", dev, part+" firmware crashed, back", fmt.Sprintf("the firmware of %s crashed%s and came back", what, why))
				past()
			} else {
				ago = nil
			}
			continue
		}
		// One lost is over once a radio of it serves again: its driver was
		// bound again by hand, without a restart. Of one not lost, hostapd
		// may say its networks are on the air while its firmware is down,
		// as the SoC's own radios' while their processor waits (the W-318,
		// 2026-11-05): the agent's word, which counts its failed commands,
		// is it.
		back := c.Recovered
		for _, rd := range r.Radios {
			back = back || (c.Lost && slices.Contains(c.Radios, rd.Radio) && rd.BSS != nil && *rd.BSS > 0)
		}
		switch {
		case !back && starting(c.Lost, *c.Ago):
			ago = c.Ago
			add(Warning, "fw-crash", dev, part+" firmware starting again", fmt.Sprintf("the firmware of %s crashed%s and is starting again: its clients are dropped meanwhile", what, why))
		case !back && c.Driver == "remoteproc":
			// The SoC's own radios (AHB): their processor starts again by
			// itself, and hostapd may say they are on the air meanwhile.
			ago = c.Ago
			add(Critical, "fw-crash", dev, part+" firmware down", fmt.Sprintf("the firmware of %s crashed%s and has not started again: its clients have no service here meanwhile, whatever hostapd says. "+
				"Its processor starts again by itself, in up to 5 minutes where the build waits for its crash dump to be read; if it does not, a restart of the AP brings it back", what, why))
		case !back:
			ago = c.Ago
			add(Critical, "fw-crash", dev, part+" firmware down", fmt.Sprintf("the firmware of %s crashed%s and it did not come back: it stays down until its driver is bound again, which a restart of the AP does", what, why))
		case time.Duration(*c.Ago)*time.Second < FWCrashFor:
			ago = c.Ago
			add(Warning, "fw-crash", dev, part+" firmware crashed, back", fmt.Sprintf("the firmware of %s crashed%s and came back: its clients were dropped as it started again", what, why))
			past()
		}
	}
	// A process that holds two builds of a library at once (0317): one was
	// installed for another image than the AP's, and a program with both
	// may wait for good, as three agents did on 2026-11-05.
	for _, m := range r.MixedLibs {
		hold := "hold"
		if len(m.Procs) == 1 {
			hold = "holds"
		}
		add(Warning, "mixed-libs", m.Lib, "two builds of "+m.Lib, fmt.Sprintf("%s %s two builds of %s at once (%s): a package was installed for another image than the AP's, and what holds both may hang. Remove that package, or put in its build for this image, then restart what holds both",
			andList(m.Procs), hold, m.Lib, strings.Join(m.Builds, ", ")))
	}
	// The firewall that holds the clients of a network that reaches the
	// internet alone is not loaded (0370): they reach everything their
	// network does, which is what the network was set not to allow.
	if r.Reach != nil && r.Reach.Interfaces > 0 && !r.Reach.Loaded {
		add(Warning, "reach-open", "", "guests are not held: firewall not loaded", "its firewall for the networks whose clients are to reach the internet alone is not loaded, and the AP could not load it: those clients reach everything their network does. It is so after a flash until kmod-nft-bridge is back; the AP tries again at each report")
	}
	// The limits and classes of its networks that have them are not held
	// (0373): their clients go as fast as the network lets them.
	if r.Traffic != nil && r.Traffic.Interfaces > 0 && !r.Traffic.Loaded {
		add(Warning, "traffic-open", "", "rate limits not held: firewall not loaded", "its firewall for the networks whose clients are held to a rate or a class is not loaded, and the AP could not load it: those clients are held to nothing. It is so after a flash until kmod-nft-bridge is back; the AP tries again at each report")
	}
	// A portal's network (0371). Its rules not loaded: no one is sent to
	// the portal, and everyone is on as if let on. Its rules loaded and its
	// portal not answering: no one new can be let on.
	if r.Portal != nil && r.Portal.Networks > 0 && !r.Portal.Loaded {
		add(Warning, "portal-open", "", "portal passed by: firewall not loaded", "the rules that send a network's clients to its portal are not loaded, and the AP could not load them: its clients are on without agreeing to anything. It is so after a flash until kmod-nft-bridge is back; the AP tries again at each report")
	} else if r.Portal != nil && r.Portal.Networks > 0 && !r.Portal.Serving {
		add(Warning, "portal-down", "", "portal does not answer", "the AP's portal does not answer on each of its networks that have one: a client not yet let on there cannot be, and reaches nothing. Those let on already stay on. It is so for a few seconds as the AP's agent starts")
	}
	out = append(out, minutesStopped(in, st, r)...)
	// An address the AP holds on a network its own Wi-Fi serves (0209):
	// what the AP itself broadcasts there goes out over the air, and that
	// network's clients can reach it.
	for _, a := range r.OnAir {
		if len(a.SSIDs) == 0 {
			continue
		}
		where := "on a bridge"
		if a.VLAN != nil {
			where = fmt.Sprintf("on VLAN %d", *a.VLAN)
		}
		if a.Management {
			// One private network for everything, as most homes have: there
			// is no other VLAN to manage it on (0487).
			if (a.VLAN == nil || *a.VLAN == in.OneNetworkVLAN) && !slices.ContainsFunc(a.SSIDs, func(s string) bool { return !slices.Contains(in.OneNetwork, s) }) {
				continue
			}
			add(Warning, "shared-with-wifi", a.Interface, "managed on a Wi-Fi network", fmt.Sprintf("managed %s (%s), which %s also on: what the AP itself broadcasts goes out over the air, and their clients can reach its management. Manage it on a VLAN no Wi-Fi network is on",
				where, a.Interface, ssidsOn(a.SSIDs)))
			continue
		}
		add(Warning, "shared-with-wifi", a.Interface, "an address on a Wi-Fi network", fmt.Sprintf("holds an address %s (%s), which %s also on: what the AP itself broadcasts there goes out over the air, and their clients can reach it there. Take the address off, or move it to a VLAN no Wi-Fi network is on",
			where, a.Interface, ssidsOn(a.SSIDs)))
	}
	if x := r.VXLAN; x != nil {
		for _, t := range x.Tunnels {
			// Up to netifd, but its device gone (0187): nothing goes over
			// it, until the prober makes it again.
			if t.Gone {
				add(Critical, "tunnel-gone", fmt.Sprint(t.VNI), fmt.Sprintf("tunnel %d has no device", t.VNI), fmt.Sprintf("tunnel VNI %d to %s has no device, though netifd has it up: its clients reach nothing", t.VNI, t.Peer))
				continue
			}
			if !t.Standby && t.Probe != nil && t.Probe.Verdict == "down" {
				add(Warning, "tunnel-down", fmt.Sprint(t.VNI), fmt.Sprintf("tunnel %d down", t.VNI), fmt.Sprintf("tunnel VNI %d to %s is down", t.VNI, t.Peer))
			}
		}
		for _, l := range x.Loops {
			ago = l.Ago
			add(Critical, "loop", fmt.Sprintf("%s/%d", l.Port, l.VNI), "port "+l.Port+" loops", fmt.Sprintf("port %s loops on VNI %d: the loop guard took it off its tunnels", l.Port, l.VNI))
		}
	}
	for _, v := range r.UplinkVLANs {
		if v.Verdict == "silent" {
			add(Warning, "vlan-silent", fmt.Sprint(v.VLAN), fmt.Sprintf("VLAN %d silent on the uplink", v.VLAN), vlanSilent(v.VLAN, r.UplinkNeighbor))
		}
	}
	for _, net := range sortedKeys(r.DHCP) {
		// Two requests unanswered at the least: one alone, as a client's
		// lease renewal the server let pass, is answered at its next try
		// (Griff, 2026-10-23: two ESP32s raised 30 alerts in three days so,
		// and stayed online).
		// And not where the APs' own test clients alone went unanswered
		// (0393): their test says that, once, where this began and ended
		// with each test (155 times in three days on one AP, 2026-11-19).
		if d := r.DHCP[net]; d.Unanswered >= minUnanswered && d.Answered == 0 && !onlyTesters(in, d.UnansweredClients) {
			add(Warning, "dhcp-silent", net, "no DHCP answer on "+net, fmt.Sprintf("DHCP on network %s: %d requests in the last 10 minutes, and nothing answered", net, d.Unanswered))
		}
		// More than one DHCP server answered on the network in the last
		// hour (0160): one is a rogue, or set up by mistake. Where the
		// network says the servers it has, any other is, one alone too. A
		// server heard with no address of its own is the one of its MAC.
		d := r.DHCP[net]
		d.Servers = FoldDHCP(d.Servers, func(s dhcpHeard) string { return s.ID }, func(s dhcpHeard) string { return s.MAC }, nil)
		if len(in.DHCPServers[net]) > 0 {
			var others []string
			for _, x := range d.Servers {
				if !DHCPKnown(in.DHCPServers[net], x.ID, x.MAC) {
					others = append(others, fmt.Sprintf("%s (%s)", x.ID, x.MAC))
				}
			}
			if len(others) > 0 {
				add(Warning, "dhcp-servers", net, "another DHCP server on "+net, fmt.Sprintf("a DHCP server that is not one of network %s's answers there: %s. A rogue, or one set up by mistake; if it is the network's own, add it to the network's dhcp_servers", net, strings.Join(others, ", ")))
			}
		} else if len(d.Servers) > 1 {
			var each []string
			for _, x := range d.Servers {
				each = append(each, fmt.Sprintf("%s (%s)", x.ID, x.MAC))
			}
			add(Warning, "dhcp-servers", net, fmt.Sprintf("%d DHCP servers on %s", len(d.Servers), net), fmt.Sprintf("%d DHCP servers answer on network %s: %s. One is a rogue, or set up by mistake; if they are both the network's own, as a failover pair, say so in its dhcp_servers", len(d.Servers), net, strings.Join(each, ", ")))
		}
	}
	// Its scan radio (0126), which radio resource management listens through
	// and client tests borrow: its service not answering, no radio for it,
	// or a radio that hears nothing and that nothing is bringing back. One
	// airscan is binding again, or has just, is no alert: it sees to it.
	// heal_failed counts the binds that failed running, and is none again
	// once one works: more than none, the latest did not bring it back.
	if sr := r.ScanRadio; sr != nil {
		switch {
		case sr.State == "missing":
			add(Warning, "scan-radio", "", "airscan does not answer", "airscan, which runs its scan radio, does not answer: channel ratings age and client tests wait until it does")
		case sr.State == "waiting":
			add(Warning, "scan-radio", "", "no scan radio", "its scan radio is not there for airscan to use: channel ratings age and client tests wait until it is")
		case sr.Networks != nil && *sr.Networks == 0 && sr.LookedAgo != nil && *sr.LookedAgo <= 900 && sr.State != "healing" &&
			(sr.Heals == nil || (sr.HealFailed != nil && *sr.HealFailed > 0)):
			why := "and its airscan does not bring a deaf radio back: bind its driver again on the AP, or update airscan"
			if sr.Heals != nil {
				why = "and binding its driver again did not bring it back"
			}
			add(Warning, "scan-radio", "", "scan radio hears nothing", "its scan radio hears no network, not even its own, "+why)
		}
	}
	// The AP itself (0119): memory or storage nearly gone, a processor
	// busy all through the time since its last report, or running hot.
	if h := r.Health; h != nil {
		if h.MemTotal > 0 {
			switch free := 100 * h.MemAvailable / h.MemTotal; {
			case free < 5:
				add(Critical, "memory-low", "", fmt.Sprintf("memory low: %d%% free", free), fmt.Sprintf("%d%% of its memory is free: %d MB of %d", free, h.MemAvailable/1024, h.MemTotal/1024))
			case free < 10:
				add(Warning, "memory-low", "", fmt.Sprintf("memory low: %d%% free", free), fmt.Sprintf("%d%% of its memory is free: %d MB of %d", free, h.MemAvailable/1024, h.MemTotal/1024))
			}
		}
		if h.StorageTotal > 0 && 100*h.StorageFree/h.StorageTotal < 5 {
			add(Warning, "storage-low", "", fmt.Sprintf("storage low: %d%% free", 100*h.StorageFree/h.StorageTotal), fmt.Sprintf("%d%% of its storage is free: %d kB of %d; a config or an update may not fit", 100*h.StorageFree/h.StorageTotal, h.StorageFree, h.StorageTotal))
		}
		if h.CPU != nil && *h.CPU >= 90 {
			add(Warning, "cpu-busy", "", fmt.Sprintf("processor %d%% busy", *h.CPU), fmt.Sprintf("its processor was %d%% busy over the time since its last report", *h.CPU))
		}
		// One core pinned while the whole is not (0405): the figure of all
		// its cores together hides it. Where the whole is busy too, that
		// is said above, once.
		if c := h.CoreMax; c != nil && c.Busy >= CorePinned && (h.CPU == nil || *h.CPU < 90) {
			whole := ""
			if h.CPU != nil {
				whole = fmt.Sprintf(", while its processor as a whole reads %d%%", *h.CPU)
			}
			why := "a process that spins, or work one core does alone: see what used its processor most"
			if c.Softirq >= CoreSoftirq {
				why = fmt.Sprintf("%d%% of that core went on handling packets: the network's work lands on one core, which holds back what goes through the AP however idle the others are", c.Softirq)
			}
			add(Warning, "core-pinned", "", fmt.Sprintf("one core %d%% busy", c.Busy), fmt.Sprintf("one of its cores, core %d, was %d%% busy over the time since its last report%s: %s", c.Core, c.Busy, whole, why))
		}
		if h.Temp != nil && *h.Temp >= 95 {
			add(Warning, "hot", "", fmt.Sprintf("hot: %.0f °C", *h.Temp), fmt.Sprintf("it runs at %.0f °C", *h.Temp))
		}
	}
	// A daemon of its Thread and Zigbee radio that does not run, or runs
	// and is of no use (0384): of a radio that is on, and a side of it that
	// is, once the AP has been up long enough for them to have started.
	// With the one that speaks to the chip down, the others wait for it,
	// and only it is said.
	if x := r.IoTRadio; x != nil && x.Enabled && r.Uptime != nil && time.Duration(*r.Uptime)*time.Second >= IoTRadioStartsIn {
		sides := map[string]bool{"": true, "thread": x.Thread != nil && x.Thread.Enabled, "zigbee": x.Zigbee != nil && x.Zigbee.Enabled}
		for _, d := range iotDaemons {
			s, said := x.Services[d.name]
			if !said || !sides[d.side] {
				continue
			}
			if how := s.how(); how != "" {
				add(Warning, "iot-radio-down", d.name, d.short, fmt.Sprintf(d.lost, how))
				if d.side == "" {
					break
				}
			}
		}
	}
	// Its Thread and Zigbee radio reset itself (0391), in the last
	// IoTRadioResetFor: Thread and Zigbee heard nothing for a moment, and
	// nothing else of the report shows it, as the daemons ride it out. Not
	// where its firmware says its daemon was restarted (0394), as by an
	// update or by hand: that is no reset of the radio's own.
	if x := r.IoTRadio; x != nil && x.Radio != nil && x.Radio.Resets > 0 && x.Radio.LastReset > 0 && x.Radio.LastResetBy != "daemon" {
		if since := st.At.Sub(time.Unix(x.Radio.LastReset, 0)); since >= 0 && since < IoTRadioResetFor {
			s := int(since / time.Second)
			ago = &s
			times := "once"
			if x.Radio.Resets > 1 {
				times = fmt.Sprintf("%d times", x.Radio.Resets)
			}
			// The reason the radio gave for the last, where its firmware
			// passes it on (0394): then the count is of its starts, a
			// daemon's restarts among them.
			why := ""
			switch l := x.Radio; {
			case l.LastResetBy != "radio":
			// A reason the radio itself calls unknown is none given: one
			// radio's firmware says so of every reset (2026-11-19).
			case strings.EqualFold(l.LastResetReasonName, "unknown"):
			case l.LastResetReasonName != "" && l.LastResetReason != nil:
				why = fmt.Sprintf("%s (reason %d)", l.LastResetReasonName, *l.LastResetReason)
			case l.LastResetReasonName != "":
				why = l.LastResetReasonName
			case l.LastResetReason != nil:
				why = fmt.Sprintf("reason %d", *l.LastResetReason)
			}
			if x.Radio.LastResetBy == "radio" {
				said := "it gave no reason"
				if why != "" {
					said = "the reason it gave: " + why
				}
				add(Warning, "iot-radio-reset", "", "Thread and Zigbee radio reset",
					fmt.Sprintf("its Thread and Zigbee radio reset itself, %s. It has started anew %s since its service started, its daemon's restarts among them: Thread and Zigbee heard nothing for a moment each time, and a device may have been let go. One reset is a fault of the radio or its firmware; several are worth its log", said, times))
			} else {
				add(Warning, "iot-radio-reset", "", "Thread and Zigbee radio reset",
					fmt.Sprintf("its Thread and Zigbee radio reset itself %s since its service started: Thread and Zigbee heard nothing for a moment each time, and a device may have been let go. One reset is a fault of the radio or its firmware; several are worth its log", times))
			}
		}
	}
	// A RADIUS server that does not answer this AP (0114): no one can sign
	// in to the network through it.
	// With a second server (0376), a first that does not answer leaves the
	// network on its second, and a second that does not is one that will
	// not be there when it is needed: each a warning. Both silent, no one
	// signs in.
	second := map[string]int{}
	for i, x := range r.Radius {
		if x.Second {
			second[x.Network] = i + 1
		}
	}
	for _, x := range r.Radius {
		if x.Verdict != "silent" {
			continue
		}
		other := second[x.Network]
		switch {
		case x.Second:
			// Said with the first, where that is silent too.
			if first := firstRADIUS(r.Radius, x.Network); first == "" {
				add(Warning, "radius-second-silent", x.Network, "second RADIUS silent for "+x.Network,
					fmt.Sprintf("the second RADIUS server of network %s, %s, does not answer this AP: clients sign in against the first, and if that fails no one signs in here. It is down, cannot be reached, or does not know this AP or its secret", x.Network, radiusSaid(x.Server, x.Port)))
			}
		case other > 0 && r.Radius[other-1].Verdict != "silent":
			add(Warning, "radius-on-second", x.Network, "RADIUS on its second server for "+x.Network,
				fmt.Sprintf("the RADIUS server %s does not answer this AP: clients of network %s sign in against its second server, %s. It is down, cannot be reached, or does not know this AP or its secret", radiusSaid(x.Server, x.Port), x.Network, radiusSaid(r.Radius[other-1].Server, r.Radius[other-1].Port)))
		case other > 0:
			add(Critical, "radius-silent", x.Network, "RADIUS silent for "+x.Network,
				fmt.Sprintf("neither RADIUS server of network %s answers this AP, %s nor its second, %s: no one can sign in to it here. They are down, cannot be reached, or do not know this AP or its secret", x.Network, radiusSaid(x.Server, x.Port), radiusSaid(r.Radius[other-1].Server, r.Radius[other-1].Port)))
		default:
			add(Critical, "radius-silent", x.Network, "RADIUS silent for "+x.Network, fmt.Sprintf("the RADIUS server %s does not answer this AP: no one can sign in to network %s here. It is down, cannot be reached, or does not know this AP or its secret", x.Server, x.Network))
		}
	}
	// A network not one of the APs' that the scan radio found on our wire
	// is a rogue for certain (0160). One broadcasting one of Aeolus's SSIDs
	// and not found there is an evil twin, or an AP of the same name Aeolus
	// does not manage (0105).
	if f := in.Fleet; f != nil {
		heard := r.heard()
		// Each named by its maker, as the threats page names it (0160): the
		// registry's for its prefix, or a sibling BSSID's heard with it.
		bssids := make([]string, 0, len(heard))
		for _, o := range heard {
			bssids = append(bssids, o.BSSID)
		}
		by := func(bssid string) string {
			if m, _ := oui.BSSIDMaker(bssid, bssids); m != "" {
				return bssid + " (" + m + ")"
			}
			return bssid
		}
		for _, o := range heard {
			switch f.Kind(o.BSSID, o.SSID, o.Wired, in.Known.Has(o.BSSID)) {
			case Rogue:
				ago = o.Ago
				add(Critical, "rogue-wired", o.BSSID, "rogue AP on your wire: "+named(o.SSID), fmt.Sprintf("%s, not one of the APs', is on your wire, on %s: frames sent there came out of its radio. It broadcasts %s on %s channel %d, heard at %.0f dBm",
					by(o.BSSID), vlanList(o.VLANs), named(o.SSID), bandName(o.Band), o.Channel, o.Signal))
			case Suspect:
				ago = o.Ago
				// A name that only reads as one of Aeolus's (0377).
				if like := f.Lookalike(o.SSID); like != "" {
					add(Warning, "rogue", o.BSSID, fmt.Sprintf("look-alike of %q", like), fmt.Sprintf("%s, not one of the APs', broadcasts %q, which reads as your %q, on %s channel %d, heard at %.0f dBm: a name made to be taken for yours, or a neighbour's that happens to be like it",
						by(o.BSSID), o.SSID, like, bandName(o.Band), o.Channel, o.Signal))
					continue
				}
				add(Warning, "rogue", o.BSSID, fmt.Sprintf("evil twin of %q", o.SSID), fmt.Sprintf("%s, not one of the APs', broadcasts %q on %s channel %d, heard at %.0f dBm: an evil twin, or an AP of that name Aeolus does not manage",
					by(o.BSSID), o.SSID, bandName(o.Band), o.Channel, o.Signal))
			}
		}
	}
	// RRM with nowhere to go (0267): a band whose channels it rated, none
	// of them its best. A radio's own block is always one it may go to, so
	// none means RRM finds no block it may use at all, and moves it nowhere.
	if r.RRM != nil {
		rated, best := map[string]int{}, map[string]bool{}
		for _, x := range r.RRM.Ratings {
			// One only remembered (0332) is no rating RRM moves by.
			if x.Stale {
				continue
			}
			rated[x.Band]++
			best[x.Band] = best[x.Band] || x.Best
		}
		// Not a band no radio here has a network on, where the report says
		// its radios: RRM's ratings of it are left from before, as the
		// W-318's 6 GHz were once a test network there was taken off
		// (2026-11-05), and it moves no radio that serves nothing.
		serves := func(band string) bool {
			if len(r.Radios) == 0 {
				return true
			}
			for _, rd := range r.Radios {
				if rd.Band == band && ((rd.BSS != nil && *rd.BSS > 0) || (rd.BSSWant != nil && *rd.BSSWant > 0)) {
					return true
				}
			}
			return false
		}
		for _, b := range sortedKeys(rated) {
			if rated[b] >= nowhereRated && !best[b] && serves(b) {
				add(Warning, "rrm-nowhere", b, "RRM finds no "+bandName(b)+" channel", fmt.Sprintf("RRM rated %d of its %s channels and finds none its radio may use, not even its own: it moves it nowhere. Its radio's channels and width may leave it no whole block, or RRM reads them wrong (0266)",
					rated[b], bandName(b)))
			}
		}
	}
	// A radio that can't scan, past the half hour its ratings last (0263):
	// RRM rates its channels no more, so it neither moves it nor sees a
	// neighbour come. One on a DFS channel it went to after a look (0120)
	// has where it steps off to, and rates its own channel by its counts.
	if r.RRM != nil {
		for _, d := range r.RRM.CannotScan {
			if d.Home > 0 || d.Ago < deafFor {
				continue
			}
			short := bandName(d.Band) + " radio cannot scan"
			msg := fmt.Sprintf("its %s radio has refused every scan for %s, on channel %d, so RRM rates no channel for it and moves it nowhere",
				bandName(d.Band), lasted(d.Ago), d.Channel)
			if d.Why == "dfs" {
				short = fmt.Sprintf("%s cannot scan on DFS %d", bandName(d.Band), d.Channel)
				msg = fmt.Sprintf("its %s radio has been on DFS channel %d for %s, where Linux keeps it listening for radar and refuses every scan, so RRM rates no channel for it and moves it nowhere. With radio.%s.dfs allow, a radio starts outside DFS and goes to one only after a look where RRM moves radios and its width and channels leave it a block outside DFS to start on: 160 MHz has none on 5 GHz (0120, 0328)",
					bandName(d.Band), d.Channel, lasted(d.Ago), d.Band)
			}
			a := d.Ago
			ago = &a
			add(Warning, "cannot-scan", d.Band, short, msg)
		}
	}
	// Power control that asks (0206): a client only this AP reaches that
	// hears it below the threshold set, or clients that took a step down
	// badly in the last hour. Either is for a person to choose: guard, and
	// power control keeps such clients in reach, or ignore, and it steps by
	// the neighbours alone. Where it guards or ignores, it has its answer.
	if r.RRM != nil {
		for _, p := range r.RRM.APC {
			if p.Clients != "" && p.Clients != "ask" {
				continue
			}
			floor := -80
			if p.ClientFloor != nil {
				floor = *p.ClientFloor
			}
			var below []string
			for _, c := range p.Lonely {
				if c.Est < floor {
					below = append(below, c.MAC)
				}
			}
			if len(below) > 0 {
				// What it hears is what it said (802.11k), or reckoned.
				about, says := "about ", ""
				if p.Lonely[0].Measured {
					about, says = "", ", as it says itself"
				}
				add(Warning, "apc-client", p.Band, bandName(p.Band)+" power leaves a client weak", fmt.Sprintf("power control has %s at %d dBm, where %s, which no other AP hears better, hears it at %s%d dBm%s, below %d. Choose apc.clients guard to keep such clients in reach, or ignore to step by the neighbours alone",
					bandName(p.Band), p.Power, clientsSaid(below), about, p.Lonely[0].Est, says, floor))
			}
			if d := p.Distress; d != nil && !d.Acted && d.At > 0 && st.At.Sub(time.Unix(d.At, 0)) < time.Hour {
				a := int(max(0, st.At.Unix()-d.At))
				ago = &a
				add(Warning, "apc-distress", p.Band, bandName(p.Band)+" power step hurt clients", fmt.Sprintf("after power control stepped %s down, its clients %s. Choose apc.clients guard to step back and hold, or ignore to keep stepping by the neighbours alone",
					bandName(p.Band), distressSaid(d.Why, d.Scanning, d.Left, d.Ratio)))
			}
		}
	}
	if t := r.Time; t != nil && t.Synced != nil && !*t.Synced {
		add(Info, "clock", "", "clock not synced", "the clock is not synced: logs and key expiry may be off")
	}
	// What runs by local hours with no zone set runs by UTC's (0262): what
	// the AP runs, where its own clock is on UTC; what the manager runs for
	// it, at once.
	if in.Zone == "" {
		var utc []string
		if t := r.Time; t != nil && t.Rule != nil && utcRule.MatchString(*t.Rule) {
			utc = append(utc, in.OnClock...)
		}
		utc = append(utc, in.ByZone...)
		if len(utc) > 0 {
			add(Warning, "clock-zone", "", "no time zone set", fmt.Sprintf("no time zone is set for it, so %s happen at those hours in UTC. Set system.tz on its folder",
				andList(utc)))
		}
	}
	return out
}

// nowhereRated is how many of a band's channels RRM must have rated
// before having no best among them is said (0267).
const nowhereRated = 4

// deafFor is how long a radio can't scan before it is said (0263): its
// ratings last half an hour (0073).
const deafFor = 30 * 60

// FWCrashFor is how long a radio's firmware crash it came back from is said
// (0310), and FWCrashStarting how long one it has not come back from yet,
// and that mac80211 has not said it lost, is taken to be starting again:
// a driver that recovers does so in seconds (ath11k with porting's 0085,
// 2.8 s), and the agent sees a serving radio back only a minute on.
const (
	FWCrashFor      = 6 * time.Hour
	FWCrashStarting = 2 * time.Minute
)

// starting says whether a crash not seen to have come back is still
// taken to be starting again: young, and not said to be lost.
func starting(lost bool, ago int) bool {
	return !lost && time.Duration(ago)*time.Second < FWCrashStarting
}

// firstRADIUS is a network's first server where it is silent, or "": what
// a silent second is said with, and not on its own.
func firstRADIUS(list []struct {
	Network string `json:"network"`
	Server  string `json:"server"`
	Port    int    `json:"port"`
	Verdict string `json:"verdict"`
	Second  bool   `json:"second"`
}, network string) string {
	for _, x := range list {
		if x.Network == network && !x.Second && x.Verdict == "silent" {
			return x.Server
		}
	}
	return ""
}

// radiusSaid is a RADIUS server as an alert names it: with its port where
// that is not the usual one, as two servers at one address differ by it.
func radiusSaid(server string, port int) string {
	if port == 0 || port == 1812 {
		return server
	}
	return fmt.Sprintf("%s port %d", server, port)
}

// onlyTesters says whether every client a report names as left without a
// DHCP answer is one of Aeolus's own test clients (0393). False where it
// names none, as an older agent does, or where nothing says which MACs are
// testers: the silence is then taken for a client's.
func onlyTesters(in Input, macs []string) bool {
	if in.Testers == nil || len(macs) == 0 {
		return false
	}
	for _, m := range macs {
		if !in.Testers(strings.ToLower(m)) {
			return false
		}
	}
	return true
}
