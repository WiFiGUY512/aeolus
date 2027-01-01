package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/compose"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/rendercheck"
	"github.com/WiFiGUY512/aeolus/internal/uci"
)

// The render check and the reports (0039).

const (
	maxUCI    = 256 << 10
	maxReport = 512 << 10 // room for 256 clients (0066, 0067)
	maxError  = 2048
)

var (
	hashRE      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	networkIDRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	portNameRE  = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,15}$`) // as the schema names ports
	speedRE     = regexp.MustCompile(`^([0-9]{1,6}[FH])?$`)
	// deviceRE is a Linux device's name, as the loop guard reports one (0059).
	deviceRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,14}$`)
	// netifdNameRE is an interface's name as netifd has it (lan, vlan20,
	// aeolus_home_wi_fi_iot), which a device's 15 characters do not bound.
	netifdNameRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
	// ifaceNameRE is a netifd interface's name, a UCI section's.
	ifaceNameRE = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
	// macRE is a MAC as Linux writes one; hexRE, bytes as the prober writes
	// what it doesn't know of the switch's LLDP, at most 64 of them (0064).
	macRE = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)
	hexRE = regexp.MustCompile(`^([0-9a-f]{2}){0,64}$`)
)

// secretOptions are the UCI options that hold keys and passwords (0041).
var secretOptions = map[string]bool{
	"key": true, "sae_password": true, "password": true,
	"auth_secret": true, "acct_secret": true, "radius_das_secret": true, "private_key": true, "preshared_key": true,
	"community": true, "auth_pass": true, "privacy_pass": true,
}

// secretsIn lists the secret values in a composed config (0027), so a kept
// copy of rendered UCI can blank them wherever they appear (0041).
func (s *Server) secretsIn(doc map[string]any) []string {
	var out []string
	var walk func(v any, path string)
	walk = func(v any, path string) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				if path == "" {
					walk(e, k)
				} else {
					walk(e, path+"."+k)
				}
			}
		case string:
			if f, err := s.schema.Field(hierarchy.Path(path)); err == nil && f.Secret {
				out = append(out, x)
			}
		}
	}
	walk(doc, "")
	return out
}

// unadopted refuses a check or report from an AP in Landing Zone: it has no
// config, and nobody has vouched for it yet (0039). Nothing is recorded.
func unadopted(state *change.State, ap hierarchy.NodeID) error {
	if state.Org.Locations.InIsolated(ap) {
		return &apiError{http.StatusConflict, "this AP is in New APs: it has nothing to check or report until a person adopts it"}
	}
	return nil
}

// render checks the UCI an AP rendered before it applies it (0008, 0039).
// The UCI itself is not kept, since it carries passphrases in plain text;
// its hash is.
func (s *Server) render(w http.ResponseWriter, r *http.Request, c apCall) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxUCI+4096)
	var req struct {
		Version int64  `json:"version"`
		UCI     string `json:"uci"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(req.UCI))
	hash := hex.EncodeToString(sum[:])

	// The version is read on both sides of the snapshot: if a change landed
	// in between, the state may not be the one the AP rendered.
	current, _ := s.log.Version(c.ap)
	state := s.log.Snapshot()
	after, _ := s.log.Version(c.ap)
	if err := unadopted(state, c.ap); err != nil {
		return err
	}
	check := conditions.Check{Version: req.Version, Hash: hash}
	switch {
	case req.Version != after || after != current:
		check.Result = conditions.Stale
		check.Problems = []string{fmt.Sprintf("version %d is not current (%d): poll again", req.Version, after)}
	default:
		res, err := s.compose(state, c.ap, s.reveal)
		if err != nil {
			return err
		}
		// Kept for the record, secrets blanked (0041). A stale render is
		// not kept: it will never run.
		check.UCI = uci.Redact(req.UCI, secretOptions, s.secretsIn(res.Doc))
		switch parsed, err := uci.Parse(req.UCI); {
		case len(res.Problems) > 0:
			check.Result, check.Problems = conditions.Refused, append([]string{"the config itself is held (0029)"}, res.Problems...)
		case err != nil:
			check.Result, check.Problems = conditions.Refused, []string{"the UCI does not parse: " + err.Error()}
		default:
			// A test network is checked for only while it is on (0179), as
			// the AP renders it.
			check.Problems = rendercheck.CheckAP(compose.Live(res.Doc, time.Now()), parsed, string(c.ap))
			check.Result = conditions.OK
			if len(check.Problems) > 0 {
				check.Result = conditions.Refused
			}
		}
	}
	if check.Problems == nil {
		check.Problems = []string{}
	}
	if err := s.conds.RecordCheck(c.ap, check); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": check.Result, "problems": check.Problems, "version": after, "hash": hash})
	return nil
}

// applied records an apply attempt, and whether an ok check covered it.
func (s *Server) applied(w http.ResponseWriter, r *http.Request, c apCall) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxReport)
	var req struct {
		Version int64  `json:"version"`
		Hash    string `json:"hash"`
		OK      bool   `json:"ok"`
		Error   string `json:"error"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if !hashRE.MatchString(req.Hash) {
		return badRequest("hash must be the SHA-256 of the UCI, as 64 lowercase hex digits")
	}
	if len(req.Error) > maxError {
		return badRequest("error is longer than %d characters", maxError)
	}
	if err := unadopted(s.log.Snapshot(), c.ap); err != nil {
		return err
	}
	a, err := s.conds.RecordApply(c.ap, conditions.Apply{Version: req.Version, Hash: req.Hash, OK: req.OK, Error: req.Error})
	if err != nil {
		return err
	}
	if !a.Checked {
		slog.Warn("AP applied UCI that no ok check covers", "ap", c.ap, "version", req.Version, "hash", req.Hash)
	}
	if req.OK {
		if err := s.conds.Running(c.ap, req.Version); err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"recorded": true, "checked": a.Checked})
	return nil
}

// stateReport is what an AP reports about itself periodically (0039).
type stateReport struct {
	Version int64  `json:"version"`
	Uptime  int64  `json:"uptime"`
	OpenWrt string `json:"openwrt,omitempty"`
	// The image it runs, in the words OpenWrt's board description gives
	// (0361).
	Firmware *firmwareState `json:"firmware,omitempty"`
	Radios   []radioState   `json:"radios,omitempty"`
	// Its own BSSIDs, which another AP hearing them should not take for a
	// stranger's (0105).
	BSSIDs     []string                  `json:"bssids,omitempty"`
	Transports map[string]transportState `json:"transports,omitempty"`
	Steering   *steeringState            `json:"steering,omitempty"`
	// PortAuth says whether the AP can hold a port for sign-in (0383): its
	// hostapd takes an interface by a config of its own, and its netifd
	// holds a port until told it is authorized. Not said by an agent from
	// before it, or where neither answered.
	PortAuth   *bool       `json:"port_auth,omitempty"`
	Ports      []portState `json:"ports,omitempty"`
	VXLAN      *vxlanState `json:"vxlan,omitempty"`
	VLANProbes []vlanProbe `json:"vlan_probes,omitempty"`
	// The networks that go off the air while they cannot reach their way
	// on (0201), by ID.
	OffAir map[string]offAirState `json:"off_air,omitempty"`
	// The VLANs the AP watches on its uplink, and the switch it is on (0064).
	UplinkVLANs    []uplinkVLAN    `json:"uplink_vlans,omitempty"`
	UplinkNeighbor *uplinkNeighbor `json:"uplink_neighbor,omitempty"`
	UplinkPort     *uplinkPort     `json:"uplink_port,omitempty"`
	// Its addresses on networks its own Wi-Fi serves (0209).
	OnAir []onAirState `json:"on_air,omitempty"`
	// What the AP saw of its Wi-Fi clients' DHCP, by network (0065).
	DHCP map[string]dhcpState `json:"dhcp,omitempty"`
	// Its Thread and Zigbee radio, where its firmware says how one is
	// (0379): taken whole, or left out of a report whose rest is kept.
	IoTRadio *iotRadioState `json:"iot_radio,omitempty"`
	// The Thread network its border router is in, device by device (0389):
	// taken whole, or left out, as its radio's state is.
	IoTThread *iotThreadNet `json:"iot_thread,omitempty"`
	// Every Wi-Fi client on the AP (0066).
	Clients []wifiClient `json:"clients,omitempty"`
	// The hosts on its Ethernet ports that are not its uplink (0378). An
	// agent that looks says the list, empty where none is there; one that
	// cannot look, or is older, says nothing.
	Wired []wiredHost `json:"wired,omitempty"`
	// Its internet connections, where it is the gateway (0470): taken whole,
	// or left out, so that none of the rest is lost for it.
	Gateway *gatewayState `json:"gateway,omitempty"`
	// And what it has for being one, whether or not it is.
	CouldGateway *couldGateway `json:"could_gateway,omitempty"`
	// Its own Wi-Fi networks, set on the AP and not by Aeolus (0137).
	Others []otherNetwork `json:"others,omitempty"`
	// What its steering asked of clients, and what came of it (0138).
	Steer *steerState `json:"steer,omitempty"`
	// The clients it heard asking for one of its networks by name, that
	// were on none of them (0410).
	Unserved []unservedClient `json:"unserved,omitempty"`
	// Every client it heard asking that was on none of its networks: for
	// one of them, for another name, or for any network (0413).
	Heard []heardClient `json:"heard,omitempty"`
	// The RADIUS servers its networks sign clients in against (0114).
	Radius []radiusState `json:"radius,omitempty"`
	// Its own way out: its gateway, its name servers, the internet and the
	// manager, each with how long it took to answer (0142).
	Path *pathState `json:"path,omitempty"`
	// How the AP itself is doing: processor, memory, storage, heat (0119).
	Health *apHealth `json:"health,omitempty"`
	// Its scan radio, where it has one (0126).
	ScanRadio *scanRadioState `json:"scan_radio,omitempty"`
	// Radar heard on the DFS channels it is not using, where it listens for
	// it (0490).
	Radar *radarState `json:"radar,omitempty"`
	// Its radios whose firmware crashed, while its log holds it (0310).
	FWCrashes []fwCrash `json:"fw_crashes,omitempty"`
	// The libraries a process holds two builds of at once (0317).
	MixedLibs []mixedLib `json:"mixed_libs,omitempty"`
	// What holds the clients of its networks that reach the internet alone
	// (0370): how many of its Wi-Fi interfaces are named for it, and
	// whether the firewall's table is loaded with each.
	Reach *reachState `json:"reach,omitempty"`
	// What holds its networks' limits and classes (0373), said as reach's.
	Traffic *reachState `json:"traffic,omitempty"`
	// Its networks' portals (0371).
	Portal *portalState `json:"portal,omitempty"`
	// The manager's certificates it holds (0375), each by the SHA-256 of
	// its DER, in hex.
	ManagerCerts []string `json:"manager_certs,omitempty"`
	// Its Bluetooth radio, where it is lent to Home Assistant (0156).
	BLE *bleState `json:"ble,omitempty"`
	// What its Bluetooth radio hears, device by device (0157).
	BLEDevices *bleDevices `json:"ble_devices,omitempty"`
	// Whether its agent can make a client test over the wire (0128).
	WireTests bool `json:"wire_tests,omitempty"`
	// Its clock (0069).
	Time *timeState `json:"time,omitempty"`
	// The per-user keys it has (0070): their version, and how many.
	Keys *keysState `json:"keys,omitempty"`
	// Each BSS of a network with 802.11r it runs, a key holder (0224).
	FT []ftBSS `json:"ft,omitempty"`
	// What its radio resource management found (0073).
	RRM *rrmState `json:"rrm,omitempty"`
	// What its scan radio found of other APs, and their clients (0160).
	Airscan *airscanState `json:"airscan,omitempty"`
	// The agent it runs, and its last update (0079).
	Agent *agentState `json:"agent,omitempty"`
	// netifd's network.wireless object is gone: the radios run, but the
	// agent, its prober and RRM see none of them, nor their clients, until
	// the network restarts on the AP (2026-10-06).
	WirelessMissing bool `json:"wireless_missing,omitempty"`
}

var (
	verdicts = map[string]bool{"up": true, "down": true, "unverified": true, "unknown": true, "off": true}
	bands    = map[string]bool{"2g": true, "5g": true, "6g": true}
	actives  = map[string]bool{"primary": true, "fallback": true, "none": true}
	// What the prober says of a VLAN watched on the uplink (0064).
	watchVerdicts = map[string]bool{"present": true, "silent": true, "unknown": true}
	sides         = map[string]bool{"primary": true, "fallback": true}
	healths       = map[string]bool{"": true, "up": true, "down": true, "unknown": true, "unverified": true, "off": true}
)

// check says what of a state report is not as an agent writes it, the first
// thing found, as a 400. Each part is held by its own check.
func (st *stateReport) check() error {
	if st.Version < 0 || st.Uptime < 0 {
		return badRequest("version and uptime cannot be negative")
	}
	if len(st.FWCrashes) > fwCrashesMost {
		return badRequest("fw_crashes: at most %d", fwCrashesMost)
	}
	if st.Reach != nil && (st.Reach.Interfaces < 0 || st.Reach.Interfaces > 256) {
		return badRequest("reach: interfaces, at most 256")
	}
	if st.Traffic != nil && (st.Traffic.Interfaces < 0 || st.Traffic.Interfaces > 256) {
		return badRequest("traffic: interfaces, at most 256")
	}
	if st.Portal != nil && (st.Portal.Networks < 0 || st.Portal.Networks > 64 || st.Portal.Sessions < 0 || st.Portal.Sessions > 1<<20) {
		return badRequest("portal: networks, at most 64, and sessions")
	}
	if len(st.MixedLibs) > mixedLibsMost {
		return badRequest("mixed_libs: at most %d", mixedLibsMost)
	}
	if len(st.Unserved) > unservedMost {
		return badRequest("unserved: at most %d", unservedMost)
	}
	if len(st.Heard) > heardMost {
		return badRequest("heard: at most %d", heardMost)
	}
	if err := st.Time.check(); err != nil {
		return err
	}
	if err := st.Keys.check(); err != nil {
		return err
	}
	if err := st.RRM.check(); err != nil {
		return err
	}
	if len(st.BSSIDs) > 64 {
		return badRequest("bssids: at most 64")
	}
	// Its own networks: those that are not well said are left out, and no
	// more than 64 kept.
	st.Others = slices.DeleteFunc(st.Others, func(o otherNetwork) bool { return !o.ok() })
	if len(st.Others) > 64 {
		st.Others = st.Others[:64]
	}
	st.Steer = st.Steer.clean()
	st.Path = st.Path.clean()
	st.FT = cleanFT(st.FT)
	for _, b := range st.BSSIDs {
		if err := bssidCheck(b); err != nil {
			return err
		}
	}
	if err := st.Agent.check(); err != nil {
		return err
	}
	if err := plainText("openwrt", st.OpenWrt, maxText); err != nil {
		return err
	}
	// An image that names itself in other words than these are written
	// with is left unsaid, and the rest of the report taken (0290).
	if st.Firmware != nil && !st.Firmware.read() {
		st.Firmware = nil
	}
	if len(st.Radios) > 8 {
		return badRequest("at most 8 radios")
	}
	for _, rd := range st.Radios {
		if err := rd.check(); err != nil {
			return err
		}
	}
	if len(st.Transports) > 64 {
		return badRequest("at most 64 networks")
	}
	if g := st.Steering; g != nil {
		if g.Interval < 0 || len(g.SSIDs) > 64 || len(g.BSS) > 64 {
			return badRequest("steering: interval cannot be negative; at most 64 SSIDs and 64 BSSes")
		}
		for _, ssid := range g.SSIDs {
			if len(ssid) > 32 {
				return badRequest("steering: an SSID is at most 32 bytes")
			}
		}
		for _, b := range g.BSS {
			if !bands[b.Band] || len(b.SSID) > 32 || b.Clients < 0 || b.SteeredAway < 0 || b.SteeredIn < 0 {
				return badRequest("steering: each BSS has a band (2g, 5g or 6g), an SSID of at most 32 bytes, and counts that are not negative")
			}
		}
	}
	if len(st.Ports) > 32 {
		return badRequest("at most 32 ports")
	}
	names := map[string]bool{}
	for _, p := range st.Ports {
		if names[p.Name] {
			return badRequest("ports: each has its own name (such as lan1), a speed such as 1000F, or none, and speeds it can go of 1 to 1000000 Mbit/s")
		}
		if err := p.check(); err != nil {
			return err
		}
		names[p.Name] = true
	}
	if x := st.VXLAN; x != nil {
		if len(x.Tunnels) > 64 || x.UplinkMTU < 0 || x.UplinkMTU > 65535 {
			return badRequest("vxlan: at most 64 tunnels, and an uplink MTU from 0 to 65535")
		}
		for _, t := range x.Tunnels {
			if t.VNI < 1 || t.VNI > 16777215 || t.Port < 1 || t.Port > 65535 || t.MTU < 0 || t.MTU > 9000 || net.ParseIP(t.Peer) == nil {
				return badRequest("vxlan: each tunnel has a VNI from 1 to 16777215, its peer's IP address, a port and an MTU of at most 9000")
			}
			if t.FromVLAN < 0 || t.FromVLAN > 4094 || (t.FromAddress != "" && (t.FromVLAN == 0 || net.ParseIP(t.FromAddress).To4() == nil)) ||
				(t.FromGateway != "" && (t.FromAddress == "" || net.ParseIP(t.FromGateway).To4() == nil)) || (t.FromGatewayAnswers != nil && t.FromGateway == "") {
				return badRequest("vxlan: a tunnel starts from a VLAN from 1 to 4094, and the AP's address and gateway there are IPv4 addresses")
			}
			if len(t.FromShared) > 8 || ((len(t.FromShared) > 0 || t.FromPutBackAgo != nil) && t.FromVLAN == 0) || (t.FromPutBackAgo != nil && *t.FromPutBackAgo < 0) {
				return badRequest("vxlan: a tunnel that starts from a VLAN names at most 8 other interfaces with an address there, and seconds since its routes were put back")
			}
			if (t.RemadeAgo != nil && *t.RemadeAgo < 0) || (t.Gone && t.Up) {
				return badRequest("vxlan: a tunnel whose device is gone is not up, and seconds since its device was made again are not negative")
			}
			for _, name := range t.FromShared {
				if !ifaceNameRE.MatchString(name) {
					return badRequest("vxlan: %q is not an interface name", name)
				}
			}
			if err := t.Probe.check(); err != nil {
				return err
			}
		}
		if len(x.Loops) > 32 {
			return badRequest("vxlan: at most 32 loops")
		}
		for _, l := range x.Loops {
			if !portNameRE.MatchString(l.Port) || !deviceRE.MatchString(l.Device) || (l.CameIn != "" && !deviceRE.MatchString(l.CameIn)) ||
				l.VNI < 0 || l.VNI > 16777215 || l.Ago < 0 {
				return badRequest("vxlan: each loop has its port's name, the devices the frame went out and came in on, a VNI and seconds ago")
			}
		}
	}
	for id, t := range st.Transports {
		if !networkIDRE.MatchString(id) {
			return badRequest("%q is not a network ID", id)
		}
		if !actives[t.Active] || !healths[t.Primary] || !healths[t.Fallback] {
			return badRequest("network %s: active is primary, fallback or none; health is up, down, unverified, unknown or off", id)
		}
		if l := t.LastSwitch; l != nil && (!sides[l.From] || !sides[l.To] || l.From == l.To || l.Why == "" || len(l.Why) > 200 || l.Ago < 0) {
			return badRequest("network %s: the last switch is from one transport to the other (primary or fallback), with why, in at most 200 characters, and seconds ago", id)
		}
		if len(t.CannotSwitch) > 200 {
			return badRequest("network %s: why it cannot switch is at most 200 characters", id)
		}
	}
	if len(st.OnAir) > 16 {
		return badRequest("on_air: at most 16 interfaces")
	}
	for _, a := range st.OnAir {
		if err := a.check(); err != nil {
			return err
		}
	}
	if len(st.OffAir) > 64 {
		return badRequest("at most 64 networks that go off the air when lost")
	}
	for id, o := range st.OffAir {
		if !networkIDRE.MatchString(id) {
			return badRequest("off_air: %q is not a network ID", id)
		}
		if (o.Ago != nil && *o.Ago < 0) || len(o.Why) > 200 || len(o.Stopped) > 16 {
			return badRequest("off_air: network %s is off or not, since seconds ago, why in at most 200 characters, and at most 16 interfaces", id)
		}
		for _, i := range o.Stopped {
			if !deviceRE.MatchString(i) {
				return badRequest("off_air: network %s: %q is not an interface", id, i)
			}
		}
	}
	if len(st.VLANProbes) > 64 {
		return badRequest("at most 64 VLAN probes")
	}
	for _, v := range st.VLANProbes {
		if err := v.check(); err != nil {
			return err
		}
	}
	if len(st.UplinkVLANs) > 64 {
		return badRequest("at most 64 VLANs on the uplink")
	}
	seen := map[int]bool{}
	for _, v := range st.UplinkVLANs {
		if err := v.check(); err != nil {
			return err
		}
		if seen[v.VLAN] {
			return badRequest("uplink_vlans: each is a distinct VLAN from 1 to 4094, with its verdict (present, silent or unknown) and seconds since it was heard, not negative")
		}
		seen[v.VLAN] = true
	}
	if n := st.UplinkNeighbor; n != nil {
		if err := n.check(); err != nil {
			return err
		}
	}
	if u := st.UplinkPort; u != nil {
		if err := u.check(); err != nil {
			return err
		}
	}
	if len(st.DHCP) > 64 {
		return badRequest("dhcp: at most 64 networks")
	}
	for id, d := range st.DHCP {
		if err := d.check(id); err != nil {
			return err
		}
	}
	if len(st.Wired) > wiredMost {
		return badRequest("wired: at most %d hosts", wiredMost)
	}
	if len(st.Clients) > 256 {
		return badRequest("clients: at most 256")
	}
	for _, c := range st.Clients {
		if err := c.check(); err != nil {
			return err
		}
	}
	if len(st.Radius) > 64 {
		return badRequest("radius: at most 64")
	}
	if err := st.Health.check(); err != nil {
		return err
	}
	if err := st.ScanRadio.check(); err != nil {
		return err
	}
	if err := st.Radar.check(); err != nil {
		return err
	}
	if err := st.Airscan.check(); err != nil {
		return err
	}
	if err := st.BLE.check(); err != nil {
		return err
	}
	st.BLEDevices, _ = st.BLEDevices.keep()
	for _, r := range st.Radius {
		if err := r.check(); err != nil {
			return err
		}
	}
	return nil
}

// printable says whether s is printable ASCII, as the prober keeps the
// switch's names (0064).
func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

// state records a state report: as much of it as can be taken (0290), its
// lists without the elements that cannot be; what was left out, or a
// report refused whole, kept for the AP's alerts.
func (s *Server) state(w http.ResponseWriter, r *http.Request, c apCall) error {
	req, trims, err := readReport(w, r)
	if err != nil {
		s.reports.note(c.ap, time.Now(), nil, err.Error())
		return err
	}
	s.reports.note(c.ap, time.Now(), trims, "")
	state := s.log.Snapshot()
	if err := unadopted(state, c.ap); err != nil {
		return err
	}
	req.identify(testClients(state))
	report, err := json.Marshal(req)
	if err != nil {
		return err
	}
	// What its clients moved since its last report (0108), before this one
	// is the last.
	prev, err := s.conds.LatestState(c.ap)
	if err != nil {
		return err
	}
	moved := clientsMoved(prev, time.Now(), req.Clients)
	// What happened to it since its last report, and how it is doing (0119).
	name := namer(state.Org.Locations)
	happened := changes(prev, time.Now(), &req, name)
	if err := s.conds.RecordState(c.ap, req.Version, report); err != nil {
		return err
	}
	s.ftNote(c.ap, time.Now(), req.FT)
	// Power control's steps, each kept once (0206). One said to be from a
	// time yet to come is of a clock not yet set, and one from before the
	// steps are kept is let go: neither is kept.
	if req.RRM != nil && len(req.RRM.APCEvents) > 0 {
		now := time.Now()
		evs := make([]conditions.APCEvent, 0, len(req.RRM.APCEvents))
		for _, e := range req.RRM.APCEvents {
			if e.fresh(now) {
				evs = append(evs, e.kept())
			}
		}
		if err := s.conds.RecordAPCEvents(c.ap, evs); err != nil {
			return err
		}
	}
	if err := s.conds.RecordHealth(c.ap, req.point(), happened); err != nil {
		return err
	}
	// Its radios' beacons, for the beacons alert's half hour (0339).
	if err := s.conds.RecordBeacons(c.ap, req.beacons()); err != nil {
		return err
	}
	// What its radar survey heard (0490).
	if err := s.conds.RecordRadar(c.ap, req.Radar.kept(time.Now())); err != nil {
		return err
	}
	// The first report after an hour ended gives that hour's account of
	// itself (0338).
	if err := s.noteHour(c.ap, prev, s.conds.Now(), &req); err != nil {
		return err
	}
	// Its clients on each band too, for the Clients overview (0166): those
	// it lists that were active on another AP since are that AP's (0185).
	gone := s.active.note(c.ap, s.conds.Now(), req.Clients)
	bands := map[string]int{}
	for _, b := range conditions.Bands {
		bands[b] = 0
	}
	for _, cl := range req.Clients {
		if _, ok := bands[cl.Band]; ok && !gone[cl.MAC] {
			bands[cl.Band]++
		}
	}
	if err := s.conds.RecordUse(c.ap, len(req.Clients)-len(gone), bands, moved); err != nil {
		return err
	}
	// Every client it has is one more seen, or seen again (0118); not one
	// active on another AP since, which is there now (0251).
	seen := make([]conditions.ClientSeen, 0, len(req.Clients))
	for _, cl := range req.Clients {
		if gone[cl.MAC] {
			continue
		}
		seen = append(seen, conditions.ClientSeen{MAC: strings.ToLower(cl.MAC), Network: cl.Network, SSID: cl.SSID, Host: cl.Host, User: cl.User, Address: cl.Address})
	}
	if err := s.conds.SeeClients(c.ap, seen); err != nil {
		return err
	}
	// The hosts on its own ports (0378), where its agent looks: those it
	// lists are there, and those it listed before and does not now are not.
	// Those kept of a port it no longer says it has go with the port.
	if req.Wired != nil {
		ports := make([]string, 0, len(req.Ports))
		for _, p := range req.Ports {
			ports = append(ports, p.Name)
		}
		if err := s.conds.SeeWired(c.ap, req.wiredSeen(), ports); err != nil {
			return err
		}
	}
	// The clients it heard asking that were on none of its networks (0413).
	if err := s.conds.SeeHeard(c.ap, req.heardSeen()); err != nil {
		return err
	}
	// How long each network's RADIUS server took to answer it (0141), and
	// what its own way out timed, under its management VLAN (0142): what
	// was answered since its report before.
	fresh := sinceBefore(prev, time.Now())
	if err := s.conds.AddSteps(c.ap, time.Now(), radiusSteps(req.Radius, fresh)); err != nil {
		return err
	}
	if err := s.conds.AddSteps(c.ap, time.Now(), pathSteps(req.Path, req.UplinkPort, fresh)); err != nil {
		return err
	}
	// What its Bluetooth radio heard (0158), a device once each five
	// minutes, and the rotating addresses counted.
	if hs, cs := req.BLEDevices.heard(time.Now()); len(hs) > 0 || len(cs) > 0 {
		if err := s.conds.RecordBluetooth(c.ap, hs, cs); err != nil {
			return err
		}
	}
	// What its steering asked of clients, each asking kept once (0139).
	if _, err := s.conds.AddSteer(c.ap, req.Steer.askings(time.Now(), req.Uptime)); err != nil {
		return err
	}
	// The rogues and suspects it hears (0160): the clients its scan radio
	// heard on them are kept, and its next report lists those it hears then.
	watch, of := s.rogueWatch(state, c.ap, report)
	if err := s.conds.RecordRogueClients(c.ap, rogueClients(&req, of, time.Now())); err != nil {
		return err
	}
	if err := s.conds.Running(c.ap, req.Version); err != nil {
		return err
	}
	answer := map[string]any{"recorded": true, "watch": watch}
	// What was left out of its lists (0290), for the agent to say.
	if len(trims) > 0 {
		out := make([]map[string]any, 0, len(trims))
		for _, t := range trims {
			out = append(out, map[string]any{"field": t.Field, "dropped": t.Dropped, "of": t.Of, "whole": t.Whole, "part": t.Part, "why": t.Why})
		}
		answer["left_out"] = out
	}
	writeJSON(w, http.StatusOK, answer)
	return nil
}

// wirelessMissing says whether an AP's last report says netifd lost its
// network.wireless object.
func wirelessMissing(report json.RawMessage) bool {
	var r struct {
		WirelessMissing bool `json:"wireless_missing"`
	}
	return len(report) > 0 && json.Unmarshal(report, &r) == nil && r.WirelessMissing
}

// condition is what the manager knows of an AP's own account of itself, for
// the AP's config view: last seen, what it runs, and whether that is its
// current version.
func (s *Server) condition(state *change.State, ap hierarchy.NodeID, version int64, now time.Time) (map[string]any, error) {
	l, err := s.conds.Latest(ap)
	if err != nil {
		return nil, err
	}
	if l.Check != nil {
		l.Check.UCI = "" // in the history; too long for a summary
	}
	out := map[string]any{"seen": l.Seen, "check": l.Check, "apply": l.Apply, "state": l.State, "in_sync": nil}
	if l.Seen != nil && l.Seen.Running != nil {
		out["in_sync"] = *l.Seen.Running == version
	}
	// The clients its report lists that were active on another AP since
	// (0185): on that AP now, and not to be counted here.
	if e := s.active.elsewhere(ap, l.State); len(e) > 0 {
		out["elsewhere"] = e
	}
	// The clients its minutes put on it since that report (0251): on it
	// now, before its next report lists them.
	if a := s.active.arrived(ap, l.State); len(a) > 0 {
		out["arrived"] = a
	}
	// Where that report no longer speaks for the AP (0392): it is offline,
	// or its reports stopped. Who it lists was on it then, not now.
	downAt, down := s.live.down(ap, now)
	if st := staleOf(l, pollOf(state, ap), downAt, down, now); st != nil {
		out["stale"] = st
	}
	return out, nil
}
