package api

import (
	"net"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/WiFiGUY512/aeolus/internal/conditions"
)

// What a state report says of the AP's wired side: its uplink and the switch
// there (0064), its Ethernet ports and bonds, and its networks' transports,
// their tunnels (0054) and the probes of them (0059).

// uplinkPort is what the AP knows of its uplink itself (0064): its name, MAC
// and MTU; how often its link has come and gone; the VLANs it carries, as
// its network config has them, and which is the management VLAN; and its
// counters.
type uplinkPort struct {
	Name           string        `json:"name"`
	MAC            string        `json:"mac"`
	MTU            int           `json:"mtu"`
	CarrierChanges int64         `json:"carrier_changes"`
	VLANs          []carriedVLAN `json:"vlans,omitempty"`
	ManagementVLAN int           `json:"management_vlan,omitempty"`
	RxBytes        int64         `json:"rx_bytes"`
	TxBytes        int64         `json:"tx_bytes"`
	RxPackets      int64         `json:"rx_packets"`
	TxPackets      int64         `json:"tx_packets"`
	RxErrors       int64         `json:"rx_errors"`
	TxErrors       int64         `json:"tx_errors"`
	RxDropped      int64         `json:"rx_dropped"`
	TxDropped      int64         `json:"tx_dropped"`
}

// carriedVLAN is a VLAN on the uplink, tagged or not.
type carriedVLAN struct {
	VLAN   int  `json:"vlan"`
	Tagged bool `json:"tagged"`
	// The MAC the AP talks with on it, and the addresses it holds there
	// (0186), where it has a device on it.
	MAC       string   `json:"mac,omitempty"`
	Addresses []string `json:"addresses,omitempty"`
}

// uplinkVLAN is a VLAN the AP carries on its uplink for its intent, and
// whether it reaches the AP from the switch (0064): present, when a frame
// came in on it within three minutes; silent, when none has for that long,
// though nudged; unknown, before it has been watched that long.
type uplinkVLAN struct {
	VLAN     int    `json:"vlan"`
	Tagged   bool   `json:"tagged"`
	Verdict  string `json:"verdict"`
	HeardAgo *int64 `json:"heard_ago"`
}

// uplinkNeighbor is all the switch's LLDP says of itself and of the port the
// AP's uplink is on (0064), as the prober reads it, and seconds since it last
// said so. What the prober doesn't know is in Other, as hex.
type uplinkNeighbor struct {
	Chassis             string            `json:"chassis,omitempty"`
	ChassisKind         string            `json:"chassis_kind,omitempty"`
	System              string            `json:"system,omitempty"`
	SystemDescription   string            `json:"system_description,omitempty"`
	Port                string            `json:"port,omitempty"`
	PortKind            string            `json:"port_kind,omitempty"`
	PortDescription     string            `json:"port_description,omitempty"`
	TTL                 *int              `json:"ttl,omitempty"`
	Capabilities        []string          `json:"capabilities,omitempty"`
	EnabledCapabilities []string          `json:"enabled_capabilities,omitempty"`
	Management          []lldpManagement  `json:"management,omitempty"`
	NativeVLAN          int               `json:"native_vlan,omitempty"`
	VLANs               []int             `json:"vlans,omitempty"`
	VLANNames           map[string]string `json:"vlan_names,omitempty"`
	ProtocolVLANs       []int             `json:"protocol_vlans,omitempty"`
	Protocols           []string          `json:"protocols,omitempty"`
	Aggregation         *lldpAggregation  `json:"aggregation,omitempty"`
	MaxFrame            int               `json:"max_frame,omitempty"`
	MACPHY              *lldpMACPHY       `json:"mac_phy,omitempty"`
	Power               *lldpPower        `json:"power,omitempty"`
	MED                 *lldpMED          `json:"med,omitempty"`
	Other               []lldpOther       `json:"other,omitempty"`
	Ago                 int64             `json:"ago"`
}

type lldpManagement struct {
	Address       string `json:"address"`
	Interface     int64  `json:"interface"`
	InterfaceKind string `json:"interface_kind"`
}

type lldpAggregation struct {
	Capable bool  `json:"capable"`
	Enabled bool  `json:"enabled"`
	Port    int64 `json:"port"`
}

type lldpMACPHY struct {
	AutonegSupported bool   `json:"autoneg_supported"`
	AutonegEnabled   bool   `json:"autoneg_enabled"`
	Advertised       string `json:"advertised"`
	MAU              int    `json:"mau"`
	MAUName          string `json:"mau_name,omitempty"`
}

type lldpPower struct {
	PSE        bool     `json:"pse"`
	Supported  bool     `json:"supported"`
	Enabled    bool     `json:"enabled"`
	Pair       string   `json:"pair,omitempty"`
	Class      *int     `json:"class,omitempty"`
	RequestedW *float64 `json:"requested_w,omitempty"`
	AllocatedW *float64 `json:"allocated_w,omitempty"`
}

type lldpMED struct {
	Capabilities string            `json:"capabilities,omitempty"`
	Class        int               `json:"class,omitempty"`
	Policies     []lldpPolicy      `json:"policies,omitempty"`
	Inventory    map[string]string `json:"inventory,omitempty"`
	Location     string            `json:"location,omitempty"`
	PowerW       *float64          `json:"power_w,omitempty"`
}

type lldpPolicy struct {
	Application string `json:"application"`
	Unknown     bool   `json:"unknown"`
	Tagged      bool   `json:"tagged"`
	VLAN        int    `json:"vlan"`
	Priority    int    `json:"priority"`
	DSCP        int    `json:"dscp"`
}

type lldpOther struct {
	Type    int    `json:"type"`
	OUI     string `json:"oui,omitempty"`
	Subtype int    `json:"subtype,omitempty"`
	Data    string `json:"data"`
}

// check holds the switch's account to what the prober can write: printable
// names of at most 255 characters, short lists, VLANs from 1 to 4094, and hex
// for what it doesn't know.
func (n *uplinkNeighbor) check() error {
	bad := func(what string) error {
		return badRequest("uplink_neighbor: %s", what)
	}
	texts := []string{n.Chassis, n.ChassisKind, n.System, n.SystemDescription, n.Port, n.PortKind, n.PortDescription}
	texts = append(texts, n.Capabilities...)
	texts = append(texts, n.EnabledCapabilities...)
	for _, m := range n.Management {
		texts = append(texts, m.Address, m.InterfaceKind)
	}
	if p := n.Power; p != nil {
		texts = append(texts, p.Pair)
	}
	if m := n.MED; m != nil {
		texts = append(texts, m.Capabilities)
		for k, v := range m.Inventory {
			texts = append(texts, k, v)
		}
		for _, p := range m.Policies {
			texts = append(texts, p.Application)
			if p.VLAN < 0 || p.VLAN > 4095 || p.Priority < 0 || p.Priority > 7 || p.DSCP < 0 || p.DSCP > 63 {
				return bad("a network policy's VLAN, priority or DSCP is out of range")
			}
		}
		if len(m.Policies) > 8 || len(m.Inventory) > 8 || !hexRE.MatchString(m.Location) {
			return bad("at most 8 network policies and 8 inventory items, and the location in hex")
		}
	}
	for _, t := range texts {
		if len(t) > 255 || !printable(t) {
			return bad("its names are printable, and at most 255 characters")
		}
	}
	if len(n.Capabilities) > 16 || len(n.EnabledCapabilities) > 16 || len(n.Management) > 4 || len(n.Protocols) > 16 ||
		len(n.ProtocolVLANs) > 64 || len(n.Other) > 16 || len(n.VLANs) > 4094 || len(n.VLANNames) > 4094 {
		return bad("too many capabilities, addresses, protocols, VLANs or unknown TLVs")
	}
	named := map[int]bool{}
	for _, v := range n.VLANs {
		if v < 1 || v > 4094 || named[v] {
			return bad("the VLANs it names are distinct, from 1 to 4094")
		}
		named[v] = true
	}
	for k, name := range n.VLANNames {
		if v, err := strconv.Atoi(k); err != nil || !named[v] || len(name) > 32 || !printable(name) {
			return bad("each VLAN name is for a VLAN it names, printable, and at most 32 characters")
		}
	}
	for _, v := range n.ProtocolVLANs {
		if v < 0 || v > 4094 {
			return bad("protocol VLANs are from 0 to 4094")
		}
	}
	for _, p := range n.Protocols {
		if !hexRE.MatchString(p) {
			return bad("protocols are in hex")
		}
	}
	for _, o := range n.Other {
		if o.Type < 0 || o.Type > 127 || o.Subtype < 0 || o.Subtype > 255 || !hexRE.MatchString(o.OUI) || !hexRE.MatchString(o.Data) {
			return bad("an unknown TLV has a type, and its data in hex")
		}
	}
	if (n.TTL != nil && (*n.TTL < 0 || *n.TTL > 65535)) || n.NativeVLAN < 0 || n.NativeVLAN > 4094 || n.MaxFrame < 0 || n.MaxFrame > 65535 || n.Ago < 0 {
		return bad("a TTL and maximum frame size from 0 to 65535, a native VLAN from 1 to 4094, and seconds since it was heard, not negative")
	}
	return nil
}

// check holds the uplink's own account (0064).
func (u *uplinkPort) check() error {
	if !portNameRE.MatchString(u.Name) || !macRE.MatchString(u.MAC) || u.MTU < 0 || u.MTU > 65535 || u.CarrierChanges < 0 ||
		u.ManagementVLAN < 0 || u.ManagementVLAN > 4094 || len(u.VLANs) > 4094 {
		return badRequest("uplink_port: a port's name, its MAC, an MTU up to 65535, a management VLAN up to 4094, and counts that are not negative")
	}
	for _, c := range []int64{u.RxBytes, u.TxBytes, u.RxPackets, u.TxPackets, u.RxErrors, u.TxErrors, u.RxDropped, u.TxDropped} {
		if c < 0 {
			return badRequest("uplink_port: counters are not negative")
		}
	}
	seen := map[int]bool{}
	for _, v := range u.VLANs {
		if v.VLAN < 1 || v.VLAN > 4094 || seen[v.VLAN] {
			return badRequest("uplink_port: its VLANs are distinct, from 1 to 4094")
		}
		seen[v.VLAN] = true
		if (v.MAC != "" && !macRE.MatchString(v.MAC)) || len(v.Addresses) > 16 {
			return badRequest("uplink_port: a VLAN's MAC, and at most 16 addresses")
		}
		for _, a := range v.Addresses {
			if _, _, err := net.ParseCIDR(a); err != nil {
				return badRequest("uplink_port: a VLAN's addresses are each an address and its prefix length")
			}
		}
	}
	return nil
}

// vlanProbe is what the prober found on a VLAN transport of a network with a
// fallback (0061), probed on the uplink, tagged or not as the uplink carries
// the VLAN.
type vlanProbe struct {
	VLAN   int         `json:"vlan"`
	Tagged bool        `json:"tagged"`
	Probe  *probeState `json:"probe"`
}

// vxlanState is what the AP's VXLAN tunnels are doing (0054): whether the
// packages they need are installed (vxlan, and kmod-nft-bridge for the
// clamp), each tunnel Aeolus made, and whether the prober can run and which
// tunnel ports its loop guard took off their tunnels (0059).
type vxlanState struct {
	Installed bool          `json:"installed"`
	Loaded    *bool         `json:"loaded,omitempty"` // whether netifd has loaded vxlan (0057)
	Clamp     bool          `json:"clamp"`
	Prober    *bool         `json:"prober,omitempty"`     // whether ucode-mod-socket, which the prober needs, is installed (0059)
	UplinkMTU int           `json:"uplink_mtu,omitempty"` // what the AP's uplink carries now (0056)
	Tunnels   []tunnelState `json:"tunnels,omitempty"`
	Loops     []loopState   `json:"loops,omitempty"`
}

// tunnelState is one tunnel: its VNI, the concentrator's address and port,
// its MTU, the VLAN it starts from and the AP's address there (0063), the
// gateway there and whether it answers, by the AP's neighbour table; the
// AP's other interfaces holding that address on that VLAN, and seconds
// since the prober last put back routes the start lost
// (2026-10-06); whether it is up, or standing by as a fallback, or gone
// though netifd has it up (0187); and what the prober found.
type tunnelState struct {
	VNI                int      `json:"vni"`
	Peer               string   `json:"peer"`
	Port               int      `json:"port"`
	MTU                int      `json:"mtu"`
	FromVLAN           int      `json:"from_vlan,omitempty"`
	FromAddress        string   `json:"from_address,omitempty"`
	FromGateway        string   `json:"from_gateway,omitempty"`
	FromGatewayAnswers *bool    `json:"from_gateway_answers,omitempty"`
	FromShared         []string `json:"from_shared,omitempty"`
	FromPutBackAgo     *int64   `json:"from_put_back_ago,omitempty"`
	Up                 bool     `json:"up"`
	Standby            bool     `json:"standby,omitempty"`
	// Up to netifd, with no device in the kernel, and seconds since the
	// prober last made its device again (0187).
	Gone      bool        `json:"gone,omitempty"`
	RemadeAgo *int64      `json:"remade_ago,omitempty"`
	Probe     *probeState `json:"probe,omitempty"`
}

// probeState is what the prober found for a tunnel (0059): its verdict, how
// often it probes and what it asks, whether the concentrator answers a ping
// over the underlay and how fast, and what on the segment last answered,
// how fast, and how many seconds ago. What is not known yet is null.
type probeState struct {
	Verdict     string   `json:"verdict"`
	Interval    int      `json:"interval"`
	Asks        []string `json:"asks,omitempty"`
	Underlay    *bool    `json:"underlay"`
	UnderlayMS  *float64 `json:"underlay_ms"`
	From        string   `json:"from,omitempty"`
	RTTMS       *float64 `json:"rtt_ms"`
	AnsweredAgo *int64   `json:"answered_ago"`
	Lease       *lease   `json:"lease,omitempty"`
}

// lease is the address the AP holds on a tunnel's segment, for its probes
// (0060): who gave it, the gateway it names, and seconds until it ends; and
// the MAC it holds it with (0186).
type lease struct {
	Address   string `json:"address"`
	Server    string `json:"server,omitempty"`
	Router    string `json:"router,omitempty"`
	ExpiresIn int64  `json:"expires_in"`
	MAC       string `json:"mac,omitempty"`
}

// loopState is a tunnel port the loop guard took off its tunnels (0059):
// the device whose frame came back, the VNI it carries, the device the frame
// came back in on, and how many seconds ago.
type loopState struct {
	Port   string `json:"port"`
	Device string `json:"device"`
	VNI    int    `json:"vni,omitempty"`
	CameIn string `json:"came_in,omitempty"`
	Ago    int64  `json:"ago"`
}

// portState is one Ethernet port in the bridge the AP's uplink is in
// (0053): whether it is up, whether it has a link and at what speed, in
// Mbit/s and duplex ("1000F"), and whether it is the uplink. Since 0093,
// the fastest it can go and the fastest the far end offers it, in Mbit/s,
// and for a bond its members.
type portState struct {
	Name       string     `json:"name"`
	Up         bool       `json:"up"`
	Carrier    bool       `json:"carrier"`
	Speed      string     `json:"speed,omitempty"`
	Uplink     bool       `json:"uplink,omitempty"`
	Max        *int       `json:"max,omitempty"`
	PartnerMax *int       `json:"partner_max,omitempty"`
	Bond       *bondState `json:"bond,omitempty"`
	// Where the bridge runs spanning tree, the port's state in it (0095):
	// forwarding, blocking, learning, listening or disabled.
	STP string `json:"stp,omitempty"`
	// Where the uplink is two ports, its bond taken apart (0096): both are
	// the uplink, and this one the path out, which the AP's traffic takes.
	Path bool `json:"path,omitempty"`
	// The switch port its LLDP names, where more than one Ethernet port is
	// under the uplink (0096).
	Neighbor *portNeighbor `json:"neighbor,omitempty"`
	// Spare (0382): the board has it as a LAN port and the AP's config has
	// it on nothing, so it is down and carries nothing. A setting that
	// gives it a mode brings it into the uplink's bridge.
	Spare bool `json:"spare,omitempty"`
	// Sign-in on the port (0383), where it has it.
	SignIn *portSignIn `json:"sign_in,omitempty"`
}

// portSignIn is a port held for sign-in (0383), as the AP's daemon says it:
// the way (8021x); whether hostapd runs on the port; whether a device has
// signed in, which one where hostapd still says, and how many seconds ago;
// and why not, where hostapd does not run on it.
type portSignIn struct {
	Way      string `json:"way"`
	Running  bool   `json:"running"`
	SignedIn bool   `json:"signed_in"`
	MAC      string `json:"mac,omitempty"`
	Ago      *int   `json:"ago,omitempty"`
	Why      string `json:"why,omitempty"`
}

// portSignInWays are the ways of sign-in an agent may say.
var portSignInWays = map[string]bool{"8021x": true}

// ok says what an AP says of a port's sign-in is well formed. None is well formed.
func (s *portSignIn) ok() bool {
	if s == nil {
		return true
	}
	return portSignInWays[s.Way] && (s.MAC == "" || macRE.MatchString(s.MAC)) && (s.Ago == nil || (*s.Ago >= 0 && *s.Ago <= 366*86400)) &&
		len(s.Why) <= 160 && printable(s.Why) && (s.SignedIn || (s.MAC == "" && s.Ago == nil))
}

// wiredHost is a host on one of the AP's Ethernet ports that is not its
// uplink (0378), as the bridge the port is in learned it: the port, its
// MAC, the VLAN it is on there (0 where that bridge has none), and how many
// seconds ago it was last heard.
type wiredHost struct {
	Port string `json:"port"`
	MAC  string `json:"mac"`
	VLAN int    `json:"vlan"`
	Ago  int    `json:"ago"`
}

// wiredMost is how many hosts a report lists at most: the agent lists 64
// of a port.
const wiredMost = 256

// wiredAgoMost is the longest ago a listed host was heard, in seconds: the
// agent lets one go after a quarter of an hour, and a day is past any
// clock's slip.
const wiredAgoMost = 86400

// check holds one wired host to what the agent writes: the port it is on,
// its MAC, its VLAN, and how long ago it was heard.
func (h wiredHost) check() error {
	if !portNameRE.MatchString(h.Port) || !macRE.MatchString(h.MAC) || h.VLAN < 0 || h.VLAN > 4094 || h.Ago < 0 || h.Ago > wiredAgoMost {
		return badRequest("wired: each host has the port it is on (such as lan2), its MAC in lower case, a VLAN of 0 to 4094, and how many seconds ago it was heard, a day at most")
	}
	return nil
}

// wiredSeen is the report's hosts as the store takes them, each once: the
// first of two alike, which is the one heard last. Where the report says
// the AP's ports, a host on none of them is left out: it is on no port.
func (st *stateReport) wiredSeen() []conditions.WiredSeen {
	type key struct {
		mac  string
		vlan int
	}
	ports := map[string]bool{}
	for _, p := range st.Ports {
		ports[p.Name] = true
	}
	had := map[key]bool{}
	out := make([]conditions.WiredSeen, 0, len(st.Wired))
	for _, h := range st.Wired {
		if len(ports) > 0 && !ports[h.Port] {
			continue
		}
		k := key{h.MAC, h.VLAN}
		if had[k] {
			continue
		}
		had[k] = true
		out = append(out, conditions.WiredSeen{Port: h.Port, MAC: h.MAC, VLAN: h.VLAN, Ago: time.Duration(h.Ago) * time.Second})
	}
	return out
}

// portNeighbor is the switch and switch port one Ethernet port under the
// uplink is on, as LLDP names them (0096).
type portNeighbor struct {
	System string `json:"system,omitempty"`
	Port   string `json:"port,omitempty"`
}

// ok says the names are printable, as the prober keeps them, and at most 255
// characters.
func (n *portNeighbor) ok() bool {
	return n == nil || len(n.System) <= 255 && len(n.Port) <= 255 && printable(n.System) && printable(n.Port)
}

// stpStates are the bridge port states a port reports (0095).
var stpStates = map[string]bool{"": true, "disabled": true, "listening": true, "learning": true, "forwarding": true, "blocking": true}

// mbitOK says whether a speed a port can go is one a port could: absent,
// or 1 Mbit/s to a terabit.
func mbitOK(m *int) bool { return m == nil || *m >= 1 && *m <= 1000000 }

// bondState is a bond's mode ("802.3ad" for LACP), the LACP aggregator in
// use, and its member ports, each with its link, MII status and aggregator
// (0093): the C-360's uplink is bond0, of eth0 and eth1.
type bondState struct {
	Mode       string       `json:"mode"`
	Aggregator *int         `json:"aggregator,omitempty"`
	Members    []bondMember `json:"members"`
}

type bondMember struct {
	Name       string        `json:"name"`
	Up         bool          `json:"up"`
	Carrier    bool          `json:"carrier"`
	Speed      string        `json:"speed,omitempty"`
	Max        *int          `json:"max,omitempty"`
	PartnerMax *int          `json:"partner_max,omitempty"`
	MII        string        `json:"mii,omitempty"`
	Aggregator *int          `json:"aggregator,omitempty"`
	Neighbor   *portNeighbor `json:"neighbor,omitempty"`
}

// transportState is one network's transports: which is carrying traffic, and
// how each is doing (0020, 0022), by the prober's verdicts (0061). A
// transport not started, a VXLAN fallback waiting, is off. With automatic
// switching, the last switch, and why a switch that is due cannot be made.
type transportState struct {
	Active       string      `json:"active"`
	Primary      string      `json:"primary,omitempty"`
	Fallback     string      `json:"fallback,omitempty"`
	LastSwitch   *lastSwitch `json:"last_switch,omitempty"`
	CannotSwitch string      `json:"cannot_switch,omitempty"`
}

// onAirState is an interface the AP holds an IPv4 address on whose network
// its own Wi-Fi serves too (0209): its name, whether it is the management
// interface, its VLAN where it is a bridge's, and the SSIDs there.
type onAirState struct {
	Interface  string   `json:"interface"`
	Management bool     `json:"management"`
	VLAN       *int     `json:"vlan"`
	SSIDs      []string `json:"ssids"`
}

// offAirState is a network that goes off the air on the AP while it cannot
// reach its way on (0201): whether it is off now, since how many seconds,
// why, and the Wi-Fi interfaces taken off.
type offAirState struct {
	Off     bool     `json:"off"`
	Ago     *int     `json:"ago,omitempty"`
	Why     string   `json:"why,omitempty"`
	Stopped []string `json:"stopped,omitempty"`
}

// lastSwitch is a network's last move between its transports (0061): from
// which to which, why, and how many seconds ago.
type lastSwitch struct {
	From string `json:"from"`
	To   string `json:"to"`
	Why  string `json:"why"`
	Ago  int64  `json:"ago"`
}

// check is one port of a state report, as check has it of each: that no
// two have one name is check's.
func (p portState) check() error {
	if !portNameRE.MatchString(p.Name) || !speedRE.MatchString(p.Speed) || !mbitOK(p.Max) || !mbitOK(p.PartnerMax) {
		return badRequest("ports: each has its own name (such as lan1), a speed such as 1000F, or none, and speeds it can go of 1 to 1000000 Mbit/s")
	}
	if !stpStates[p.STP] {
		return badRequest("ports: a port's spanning tree state is forwarding, blocking, learning, listening or disabled")
	}
	if !p.Neighbor.ok() {
		return badRequest("ports: the switch and switch port a port is on are printable, of at most 255 characters")
	}
	if !p.SignIn.ok() {
		return badRequest("ports: a port's sign-in has a way (8021x), and who signed in by MAC, how long ago in seconds, only where one has")
	}
	if b := p.Bond; b != nil {
		if len(b.Members) > 8 || len(b.Mode) > 32 {
			return badRequest("ports: a bond has at most 8 members, and a mode of at most 32 characters")
		}
		for _, m := range b.Members {
			if !portNameRE.MatchString(m.Name) || !speedRE.MatchString(m.Speed) || !mbitOK(m.Max) || !mbitOK(m.PartnerMax) || len(m.MII) > 16 || !m.Neighbor.ok() {
				return badRequest("ports: a bond's member has a name (such as eth0), a speed such as 2500F, or none, and speeds it can go of 1 to 1000000 Mbit/s")
			}
		}
	}
	return nil
}

// check is one interface of a state report's on_air, as check has it.
func (a onAirState) check() error {
	if !netifdNameRE.MatchString(a.Interface) || (a.VLAN != nil && (*a.VLAN < 1 || *a.VLAN > 4094)) || len(a.SSIDs) > 32 {
		return badRequest("on_air: each an interface's name, a VLAN from 1 to 4094 or none, and at most 32 SSIDs")
	}
	for _, s := range a.SSIDs {
		if len(s) > 32 || !utf8.ValidString(s) {
			return badRequest("on_air: interface %s: an SSID is at most 32 bytes", a.Interface)
		}
	}
	return nil
}

// check is one of a state report's VLAN probes, as check has it.
func (v vlanProbe) check() error {
	if v.VLAN < 1 || v.VLAN > 4094 || v.Probe == nil {
		return badRequest("vlan_probes: each has a VLAN from 1 to 4094 and what its probe found")
	}
	return v.Probe.check()
}

// check is one of the VLANs a state report says it watches on its uplink,
// as check has it: that no two are one VLAN is check's.
func (v uplinkVLAN) check() error {
	if v.VLAN < 1 || v.VLAN > 4094 || !watchVerdicts[v.Verdict] || (v.HeardAgo != nil && *v.HeardAgo < 0) {
		return badRequest("uplink_vlans: each is a distinct VLAN from 1 to 4094, with its verdict (present, silent or unknown) and seconds since it was heard, not negative")
	}
	return nil
}

// check refuses a tunnel's probe that is not well formed; none is well formed.
func (p *probeState) check() error {
	if p == nil {
		return nil
	}
	bad := func(f *float64) bool { return f != nil && (*f < 0 || *f > 1e6) }
	if !verdicts[p.Verdict] || p.Interval < 0 || p.Interval > 300 || len(p.Asks) > 8 || bad(p.UnderlayMS) || bad(p.RTTMS) ||
		(p.AnsweredAgo != nil && *p.AnsweredAgo < 0) || (p.From != "" && net.ParseIP(p.From) == nil) {
		return badRequest("vxlan: a tunnel's probe has a verdict (up, down, unverified, unknown or off), an interval of at most 300 seconds, at most 8 addresses it asks, times that are not negative, and the IP address that answered")
	}
	for _, a := range p.Asks {
		if net.ParseIP(a) == nil {
			return badRequest("vxlan: a probe asks IP addresses")
		}
	}
	if l := p.Lease; l != nil {
		ip := func(s string, need bool) bool { return (s == "" && !need) || net.ParseIP(s).To4() != nil }
		if !ip(l.Address, true) || !ip(l.Server, false) || !ip(l.Router, false) || l.ExpiresIn < 0 || (l.MAC != "" && !macRE.MatchString(l.MAC)) {
			return badRequest("vxlan: a probe's lease is an IPv4 address, from a server and with a gateway that are IPv4 addresses, and seconds left that are not negative")
		}
	}
	return nil
}
