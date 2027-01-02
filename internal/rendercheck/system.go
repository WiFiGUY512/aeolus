package rendercheck

import (
	"regexp"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/schema"
	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The AP's own: its hostname and system settings, SNMP, the names its
// servers go by, captures, Bluetooth, and the agent's own settings.

// captures checks whether aeolus-journey keeps a capture of each attempt
// that fails (0135): it does unless told not to, so the agent's journey
// section is there only where system.captures is off, and says so.
func (k *checker) captures(system map[string]any) {
	const where = "aeolus.aeolus_journey"
	s := k.c.Package("aeolus").Named("aeolus_journey")
	if system["captures"] != false {
		if s != nil {
			k.add("%s: captures of failed attempts are not set off, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "journey" {
		k.add("%s: captures of failed attempts are set off, but the section is missing", where)
		return
	}
	for _, o := range s.Names() {
		if o != "captures" {
			k.add("%s: %s is %q, and nothing calls for it", where, o, value(s, o))
		}
	}
	k.option(where, s, "captures", "0")
}

// ownName checks whether the AP answers for its hostname under .local
// (0488): it does unless told not to, so the agent's mdns section is there
// only where system.mdns is off, and says so.
func (k *checker) ownName(system map[string]any) {
	const where = "aeolus.aeolus_mdns"
	s := k.c.Package("aeolus").Named("aeolus_mdns")
	if system["mdns"] != false {
		if s != nil {
			k.add("%s: mDNS is not set off, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "mdns" {
		k.add("%s: mDNS is set off, but the section is missing", where)
		return
	}
	for _, o := range s.Names() {
		if o != "enabled" {
			k.add("%s: %s is %q, and nothing calls for it", where, o, value(s, o))
		}
	}
	k.option(where, s, "enabled", "0")
}

// radarSurvey checks whether the AP listens for radar on the DFS channels it
// is not using (0490): the agent's radar section is there, and says it is
// on, only where system.radar_survey is on.
func (k *checker) radarSurvey(system map[string]any) {
	const where = "aeolus.aeolus_radar"
	s := k.c.Package("aeolus").Named("aeolus_radar")
	if system["radar_survey"] != true {
		if s != nil {
			k.add("%s: the radar survey is off, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "radar" {
		k.add("%s: the radar survey is on, but the section is missing", where)
		return
	}
	for _, o := range s.Names() {
		if o != "enabled" {
			k.add("%s: %s is %q, and nothing calls for it", where, o, value(s, o))
		}
	}
	k.option(where, s, "enabled", "1")
}

// leds checks that the LEDs are off, the agent's leds section saying so,
// only where system.leds is false (0491).
func (k *checker) leds(system map[string]any) {
	const where = "aeolus.aeolus_leds"
	s := k.c.Package("aeolus").Named("aeolus_leds")
	if system["leds"] != false {
		if s != nil {
			k.add("%s: nothing turns the LEDs off, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "leds" {
		k.add("%s: the LEDs are to be off, but the section is missing", where)
		return
	}
	if !s.Flag("off") {
		k.add("%s: off is not set", where)
	}
}

// ble checks whether the AP's Bluetooth radio is lent to Home Assistant
// (0156): the agent's ble section is there, and says it is on, only where
// system.ble_proxy is on.
func (k *checker) ble(system map[string]any) {
	const where = "aeolus.aeolus_ble"
	s := k.c.Package("aeolus").Named("aeolus_ble")
	if system["ble_proxy"] != true {
		if s != nil {
			k.add("%s: the Bluetooth radio is not lent, but the section is there", where)
		}
		return
	}
	if s == nil || s.Type != "ble" {
		k.add("%s: the Bluetooth radio is lent, but the section is missing", where)
		return
	}
	for _, o := range s.Names() {
		if o != "enabled" {
			k.add("%s: %s is %q, and nothing calls for it", where, o, value(s, o))
		}
	}
	k.option(where, s, "enabled", "1")
}

// snmp checks that snmpd answers exactly what the intent asks, read-only,
// and nothing at all while SNMP is off (0052). Aeolus owns snmpd's whole
// config, so OpenWrt's default communities must be gone. A secret is never
// quoted.
func (k *checker) snmp(want map[string]any) {
	on, _ := want["enabled"].(bool)
	p := k.c.Package("snmpd")
	// No package, or an empty one, as the agent exports on an AP without
	// snmpd (a C-360's image, say, 0081): snmpd isn't installed.
	if p == nil || len(p.Sections) == 0 {
		if on {
			k.add("snmpd: SNMP needs snmpd, which this AP does not have; install it (apk add snmpd-ssl)")
		}
		return
	}
	general := p.Named("general")
	if general == nil {
		k.add("snmpd: there is no general section")
		return
	}
	k.option("snmpd.general", general, "enabled", map[bool]string{true: "1", false: "0"}[on])
	community, _ := want["community"].(string)
	v3 := obj(want, "v3")
	user, _ := v3["user"].(string)

	var communities []string
	for _, typ := range []string{"com2sec", "com2sec6"} {
		for _, s := range p.OfType(typ) {
			c, _ := s.Option("community")
			communities = append(communities, c)
		}
	}
	if !on || community == "" {
		if len(communities) > 0 {
			k.add("snmpd: %d communities are set, want none", len(communities))
		}
	} else if len(communities) != 2 || communities[0] != community || communities[1] != community {
		k.add("snmpd: the communities do not match the intent's community, for IPv4 and IPv6")
	}
	for _, s := range p.OfType("access") {
		if w, _ := s.Option("write"); w != "none" {
			k.add("snmpd.%s: write is %q, want none: SNMP is read-only", s.Name, w)
		}
	}

	users := p.OfType("v3")
	switch {
	case !on || user == "":
		if len(users) > 0 {
			k.add("snmpd: %d v3 users are set, want none", len(users))
		}
	case len(users) != 1:
		k.add("snmpd: %d v3 users are set, want 1", len(users))
	default:
		u := users[0]
		where := "snmpd." + u.Name
		k.option(where, u, "username", user)
		k.option(where, u, "auth_type", "SHA")
		k.option(where, u, "privacy_type", "AES")
		auth, _ := v3["auth"].(string)
		privacy, _ := v3["privacy"].(string)
		if got, _ := u.Option("auth_pass"); got != auth {
			k.add("%s: auth_pass does not match the intent", where)
		}
		if got, _ := u.Option("privacy_pass"); got != privacy {
			k.add("%s: privacy_pass does not match the intent", where)
		}
		if u.Flag("allow_write") {
			k.add("%s: allow_write is on, want off: SNMP is read-only", where)
		}
		if v, _ := general.Option("snmp_version"); !strings.Contains(v, "v3") {
			k.add("snmpd.general: snmp_version is %q, want one with v3", v)
		}
	}
	if !on {
		return
	}
	systems := p.OfType("system")
	for name, opt := range map[string]string{"location": "sysLocation", "contact": "sysContact"} {
		v, set := want[name].(string)
		if !set {
			continue
		}
		if len(systems) != 1 {
			k.add("snmpd: %d system sections, want 1 for %s", len(systems), opt)
			continue
		}
		k.option("snmpd."+systems[0].Name, systems[0], opt, v)
	}
}

// hostname checks the AP's hostname (0476).
func (k *checker) hostname(ap map[string]any) {
	h, ok := ap["hostname"].(string)
	if !ok {
		return
	}
	var s *uci.Section
	if p := k.c.Package("system"); p != nil {
		if all := p.OfType("system"); len(all) > 0 {
			s = all[0]
		}
	}
	if s == nil {
		k.add("system: no system section for the hostname %q", h)
		return
	}
	k.option("system", s, "hostname", h)
}

// system checks the system package against the intent's system settings
// that have a place there: the time zone, the time servers and the log.
func (k *checker) system(sys map[string]any) {
	if len(sys) == 0 {
		return
	}
	p := k.c.Package("system")
	checked := sys["tz"] != nil || sys["ntp"] != nil || sys["syslog"] != nil
	if p == nil {
		if checked {
			k.add("package system is missing")
		}
		return
	}
	var s *uci.Section
	if all := p.OfType("system"); len(all) > 0 {
		s = all[0]
	}
	if s == nil {
		if sys["tz"] != nil || sys["syslog"] != nil {
			k.add("system: no system section")
		}
	} else {
		if tz, ok := sys["tz"].(string); ok {
			k.option("system", s, "zonename", tz)
			// The rule sets the clock: a name alone leaves it on UTC (0074).
			if rule, ok := schema.ZoneRule(tz); ok {
				k.option("system", s, "timezone", rule)
			}
		}
		if syslog, ok := sys["syslog"].(string); ok {
			host, port := splitHostPort(syslog)
			k.option("system", s, "log_ip", host)
			if port != "" {
				k.option("system", s, "log_port", port)
			}
		}
	}
	if ntp := list(sys["ntp"]); sys["ntp"] != nil {
		var got []string
		if t := p.Named("ntp"); t != nil && t.Type == "timeserver" {
			got = t.List("server")
		}
		if !sameSet(got, ntp) {
			k.add("system.ntp: servers are %v, want %v", got, ntp)
		}
	} else if t := p.Named("ntp"); t != nil && t.Type == "timeserver" {
		// Never OpenWrt's internet pool (0069).
		for _, v := range t.List("server") {
			if strings.HasSuffix(v, ".openwrt.pool.ntp.org") {
				k.add("system.ntp: OpenWrt's internet pool is still set (%s)", v)
				break
			}
		}
	}
	k.rebind(sys)
}

// hostName matches a DNS name, not an address.
var hostName = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*$`)

var dotted = regexp.MustCompile(`^[0-9.]+$`)

// rebind checks that each name the AP's time servers and syslog host are
// given by may resolve to a private address (0069): dnsmasq's rebind
// protection lists it in rebind_domain, where the AP runs dnsmasq.
func (k *checker) rebind(sys map[string]any) {
	d := k.c.Package("dhcp")
	if d == nil {
		return
	}
	all := d.OfType("dnsmasq")
	if len(all) == 0 {
		return
	}
	names := list(sys["ntp"])
	if syslog, ok := sys["syslog"].(string); ok {
		host, _ := splitHostPort(syslog)
		names = append(names, host)
	}
	have := map[string]bool{}
	for _, n := range all[0].List("rebind_domain") {
		have[n] = true
	}
	for _, n := range names {
		if hostName.MatchString(n) && !dotted.MatchString(n) && !have[n] {
			k.add("dnsmasq: %s, which the AP uses, is not in rebind_domain, so it cannot resolve to a private address", n)
		}
	}
}

// agent checks the settings rendered for the agent itself, in its own
// package (0040): the poll interval.
func (k *checker) agent(sys map[string]any) {
	poll, ok := sys["poll"]
	if !ok {
		return
	}
	s := k.c.Package("aeolus").Named("agent")
	if s == nil || s.Type != "agent" {
		k.add("aeolus: no agent section, want poll %s", text(poll))
		return
	}
	k.option("aeolus.agent", s, "poll", text(poll))
}
