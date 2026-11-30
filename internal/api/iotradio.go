package api

import "regexp"

// An AP's Thread and Zigbee radio (0379): what its firmware says of the
// 802.15.4 chip some APs carry beside their Wi-Fi, as the agent passes it
// on. The firmware shapes that word, not Aeolus; so the agent sends only
// the fields here, each of its kind, and the manager takes the whole of it
// or leaves it out of a report it keeps the rest of (reportParts).

// iotRadioState is the radio as an AP's state report has it: the chip,
// whether the radio is switched on, the firmware the chip runs, the
// daemons that serve it, the Bluetooth device it gives the AP, and its
// Thread and Zigbee sides, which a radio switched off does not say.
type iotRadioState struct {
	Chip      string                `json:"chip"`
	Enabled   bool                  `json:"enabled"`
	Firmware  *iotFirmware          `json:"firmware,omitempty"`
	Services  map[string]iotService `json:"services,omitempty"`
	Bluetooth *iotBluetooth         `json:"bluetooth,omitempty"`
	Radio     *iotRadioLife         `json:"radio,omitempty"`
	Thread    *iotThread            `json:"thread,omitempty"`
	Zigbee    *iotZigbee            `json:"zigbee,omitempty"`
}

// iotRadioLife is the radio's own life (0391): since when it has run
// without a reset, by the AP's clock; how often it has reset since its
// service started; and when last. A reset is a moment in which Thread and
// Zigbee hear nothing, and one the daemons' own states do not show.
//
// Who reset it last (0394), where its firmware says: the radio, by itself,
// or its daemon, restarted as by an update or by hand; and where it was the
// radio, the reason it gave, by its number and by name. A daemon restarted
// is no fault of the radio's.
type iotRadioLife struct {
	Since               int64  `json:"since,omitempty"`
	Resets              int    `json:"resets"`
	LastReset           int64  `json:"last_reset,omitempty"`
	LastResetBy         string `json:"last_reset_by,omitempty"`
	LastResetReason     *int   `json:"last_reset_reason,omitempty"`
	LastResetReasonName string `json:"last_reset_reason_name,omitempty"`
}

// iotResetBy is who may have reset a radio last (0394).
var iotResetBy = map[string]bool{"": true, "radio": true, "daemon": true}

// iotReasonRE is a reset's reason by name: a few plain words.
var iotReasonRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _-]{0,62}[A-Za-z0-9]$|^[A-Za-z0-9]$`)

// iotFirmware is what the chip runs: Bluetooth alone, or Thread and Zigbee
// with it; and its version, which it says only while Thread is on.
type iotFirmware struct {
	Mode    string `json:"mode"`
	Version string `json:"version,omitempty"`
}

// iotService is one of the radio's daemons: up, since when by the AP's
// clock; or started and still waiting for what it needs; or not running.
// The one that speaks to the chip says whether its link is up. One that is
// up may say whether it answers: the border router that runs and gave the
// firmware no answer in the time it waits says it does not.
type iotService struct {
	Up        bool   `json:"up"`
	Waiting   bool   `json:"waiting,omitempty"`
	Since     int64  `json:"since,omitempty"`
	Link      *bool  `json:"link,omitempty"`
	Answering *bool  `json:"answering,omitempty"`
	Version   string `json:"version,omitempty"`
}

// iotBluetooth is the Bluetooth device the chip gives the AP.
type iotBluetooth struct {
	HCI     string `json:"hci,omitempty"`
	Address string `json:"address,omitempty"`
}

// iotListener is a door another uses the radio by, as Home Assistant does:
// whether it is open (asked for, someone allowed, and what serves it up),
// its port, who is allowed, and, of a door for one at a time, who is on it.
type iotListener struct {
	Enabled bool     `json:"enabled"`
	Port    int      `json:"port,omitempty"`
	Allowed []string `json:"allowed"`
	Client  string   `json:"client,omitempty"`
}

// iotThread is the AP's Thread side: off; or on, with only its door while
// its border router does not answer yet; or its role in a Thread network
// (disabled where it has none), the network's channel, name and IDs,
// whether it has one at all, its own short address there (fffe: not
// attached), its partition once attached, whether it is the network's way
// to the IP network, and its neighbours. Its backbone is the AP's device
// the border router announces itself on and routes Thread to (0384).
type iotThread struct {
	Enabled      bool          `json:"enabled"`
	Backbone     string        `json:"backbone,omitempty"`
	REST         *iotListener  `json:"rest,omitempty"`
	State        string        `json:"state,omitempty"`
	Channel      int           `json:"channel,omitempty"`
	NetworkName  string        `json:"network_name,omitempty"`
	PANID        string        `json:"panid,omitempty"`
	ExtPANID     string        `json:"extpanid,omitempty"`
	Provisioned  *bool         `json:"provisioned,omitempty"`
	RLOC16       string        `json:"rloc16,omitempty"`
	PartitionID  *int64        `json:"partition_id,omitempty"`
	BorderRouter *bool         `json:"border_router,omitempty"`
	Neighbors    *int          `json:"neighbors,omitempty"`
	NeighborList []iotNeighbor `json:"neighbor_list,omitempty"`
}

// iotNeighbor is a Thread device the AP hears directly: a child of it, or
// another router; its short and long addresses, how long since it was
// heard, in seconds, and how strongly on average.
type iotNeighbor struct {
	Role    string `json:"role,omitempty"`
	RLOC16  string `json:"rloc16,omitempty"`
	Age     *int   `json:"age,omitempty"`
	RSSI    *int   `json:"rssi,omitempty"`
	ExtAddr string `json:"extaddr,omitempty"`
}

// iotZigbee is the AP's Zigbee side: off; or whether its daemon runs,
// which is the radio's half of a coordinator and says nothing of a
// network, and the door a coordinator's software uses it by.
type iotZigbee struct {
	Enabled     bool         `json:"enabled"`
	Coordinator *bool        `json:"coordinator,omitempty"`
	TCP         *iotListener `json:"tcp,omitempty"`
}

var (
	iotModes    = map[string]bool{"multiprotocol": true, "ble": true, "unknown": true}
	iotStates   = map[string]bool{"": true, "disabled": true, "detached": true, "child": true, "router": true, "leader": true}
	iotRoles    = map[string]bool{"": true, "child": true, "router": true}
	iotServices = map[string]bool{"cpcd": true, "hci_bridge": true, "otbr": true, "zigbeed": true}
	hex4RE      = regexp.MustCompile(`^([0-9a-f]{4})?$`)
	hex16RE     = regexp.MustCompile(`^([0-9a-f]{16})?$`)
	iotDeviceRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{0,15}$`)
)

// iotSaid says whether s is something the agent may have written of the
// radio: printable, of at most most characters.
func iotSaid(s string, most int) bool {
	return len(s) <= most && printable(s)
}

// ok says a listener of the IoT radio's is well formed: its port, the
// client it serves, and the 16 at most it allows. None is well formed.
func (l *iotListener) ok() bool {
	if l == nil {
		return true
	}
	if l.Port < 0 || l.Port > 65535 || len(l.Allowed) > 16 || !iotSaid(l.Client, 64) {
		return false
	}
	for _, a := range l.Allowed {
		if a == "" || !iotSaid(a, 64) {
			return false
		}
	}
	return true
}

// check holds what an AP says of its Thread and Zigbee radio to what the
// agent writes.
func (r iotRadioState) check() error {
	bad := badRequest("iot_radio: not an AP's Thread and Zigbee radio as the agent writes it")
	if r.Chip == "" || !iotSaid(r.Chip, 64) || len(r.Services) > len(iotServices) {
		return bad
	}
	if f := r.Firmware; f != nil && (!iotModes[f.Mode] || !iotSaid(f.Version, 128)) {
		return bad
	}
	for name, s := range r.Services {
		if !iotServices[name] || s.Since < 0 || !iotSaid(s.Version, 128) || (s.Up && s.Waiting) || (!s.Up && s.Answering != nil) {
			return bad
		}
	}
	if l := r.Radio; l != nil && (l.Since < 0 || l.Resets < 0 || l.LastReset < 0 || !iotResetBy[l.LastResetBy] ||
		(l.LastResetBy != "radio" && (l.LastResetReason != nil || l.LastResetReasonName != "")) ||
		(l.LastResetReason != nil && (*l.LastResetReason < 0 || *l.LastResetReason > 255)) ||
		(l.LastResetReasonName != "" && !iotReasonRE.MatchString(l.LastResetReasonName))) {
		return bad
	}
	if b := r.Bluetooth; b != nil && (!iotSaid(b.HCI, 16) || (b.Address != "" && !macRE.MatchString(b.Address))) {
		return bad
	}
	if t := r.Thread; t != nil {
		if !t.REST.ok() || !iotDeviceRE.MatchString(t.Backbone) || !iotStates[t.State] || (t.Channel != 0 && (t.Channel < 11 || t.Channel > 26)) || !iotSaid(t.NetworkName, 64) ||
			!hex4RE.MatchString(t.PANID) || !hex16RE.MatchString(t.ExtPANID) || !hex4RE.MatchString(t.RLOC16) ||
			(t.PartitionID != nil && (*t.PartitionID < 0 || *t.PartitionID > 0xffffffff)) ||
			(t.Neighbors != nil && (*t.Neighbors < 0 || *t.Neighbors > 65535)) || len(t.NeighborList) > 64 {
			return bad
		}
		for _, n := range t.NeighborList {
			if !iotRoles[n.Role] || !hex4RE.MatchString(n.RLOC16) || !hex16RE.MatchString(n.ExtAddr) || (n.RLOC16 == "" && n.ExtAddr == "") ||
				(n.Age != nil && *n.Age < 0) || (n.RSSI != nil && (*n.RSSI < -127 || *n.RSSI > 20)) {
				return bad
			}
		}
	}
	if z := r.Zigbee; z != nil && !z.TCP.ok() {
		return bad
	}
	return nil
}

// The Thread network an AP's border router is in, device by device (0389):
// what its firmware's `iot-radio thread` says, as the agent passes it on.
// As with the radio's state, the firmware shapes it, so the manager takes
// the whole of it or leaves it out of a report it keeps the rest of.

// iotThreadNet is that network as a state report has it: when the border
// router was asked, by the AP's clock, and whether it answered; and where
// it did, its role, the network's routers and its own children, what
// devices have registered with it, and the prefixes it announces.
type iotThreadNet struct {
	At        int64         `json:"at,omitempty"`
	Answering bool          `json:"answering"`
	State     string        `json:"state,omitempty"`
	Routers   []iotMeshNode `json:"routers,omitempty"`
	Children  []iotMeshNode `json:"children,omitempty"`
	SRP       *iotSRP       `json:"srp,omitempty"`
	Prefixes  *iotPrefixes  `json:"prefixes,omitempty"`
}

// iotMeshNode is a router of the network or a child of the AP: its number
// there, its short and its long address, the seconds since it was heard,
// how well each way (0 to 3), and how strongly, where the AP hears it
// itself. A router says its next hop (63: none) and the cost of the path
// to it, and the AP's own row says it is its own. A child says how long it
// may stay silent, whether it listens while idle, whether it is a full
// Thread device, and the version of Thread it speaks.
type iotMeshNode struct {
	ID       *int   `json:"id,omitempty"`
	RLOC16   string `json:"rloc16,omitempty"`
	ExtAddr  string `json:"extaddr,omitempty"`
	Age      *int   `json:"age,omitempty"`
	LQIn     *int   `json:"lq_in,omitempty"`
	LQOut    *int   `json:"lq_out,omitempty"`
	AvgRSSI  *int   `json:"avg_rssi,omitempty"`
	LastRSSI *int   `json:"last_rssi,omitempty"`
	NextHop  *int   `json:"next_hop,omitempty"`
	PathCost *int   `json:"path_cost,omitempty"`
	Self     bool   `json:"self,omitempty"`
	Timeout  *int   `json:"timeout,omitempty"`
	RxOnIdle *bool  `json:"rx_on_idle,omitempty"`
	FTD      *bool  `json:"ftd,omitempty"`
	Version  *int   `json:"version,omitempty"`
}

// iotSRP is what devices have registered with the border router: whether
// it takes registrations, each device by the name it gave and its
// addresses, and each thing a device offers, as a Matter device's
// _matter._tcp, with the device that offers it. Of what a service says of
// itself only the keys are passed on, never the values.
type iotSRP struct {
	State    string          `json:"state,omitempty"`
	Hosts    []iotSRPHost    `json:"hosts"`
	Services []iotSRPService `json:"services"`
}

type iotSRPHost struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
	Deleted   bool     `json:"deleted,omitempty"`
}

type iotSRPService struct {
	Instance string   `json:"instance"`
	Type     string   `json:"type,omitempty"`
	Subtypes []string `json:"subtypes,omitempty"`
	Host     string   `json:"host,omitempty"`
	Port     *int     `json:"port,omitempty"`
	TTL      *int     `json:"ttl,omitempty"`
	TXTKeys  []string `json:"txt_keys,omitempty"`
	Deleted  bool     `json:"deleted,omitempty"`
}

// iotPrefixes are the prefixes the border router announces: the one its
// Thread devices are reached by, and the one it gives its backbone where
// that has none.
type iotPrefixes struct {
	OMR    string `json:"omr,omitempty"`
	OnLink string `json:"onlink,omitempty"`
}

var (
	iotSRPStates = map[string]bool{"": true, "disabled": true, "stopped": true, "running": true}
	iotAddressRE = regexp.MustCompile(`^[0-9A-Fa-f:./]{0,49}$`)
)

// ok says a node of the Thread mesh is well formed: it has an address,
// and each number it gives is one Thread can give.
func (n iotMeshNode) ok() bool {
	in := func(v *int, lo, hi int) bool { return v == nil || (*v >= lo && *v <= hi) }
	return hex4RE.MatchString(n.RLOC16) && hex16RE.MatchString(n.ExtAddr) && (n.RLOC16 != "" || n.ExtAddr != "") &&
		in(n.ID, 0, 511) && in(n.Age, 0, 1<<31-1) && in(n.LQIn, 0, 3) && in(n.LQOut, 0, 3) && in(n.AvgRSSI, -127, 20) && in(n.LastRSSI, -127, 20) &&
		in(n.NextHop, 0, 63) && in(n.PathCost, 0, 255) && in(n.Timeout, 0, 1<<31-1) && in(n.Version, 0, 255)
}

// check holds what an AP says of its Thread network to what the agent
// writes.
func (n iotThreadNet) check() error {
	bad := badRequest("iot_thread: not an AP's Thread network as the agent writes it")
	if n.At < 0 || !iotStates[n.State] || len(n.Routers) > 64 || len(n.Children) > 64 {
		return bad
	}
	for _, list := range [][]iotMeshNode{n.Routers, n.Children} {
		for _, x := range list {
			if !x.ok() {
				return bad
			}
		}
	}
	said := func(list []string, most, size int) bool {
		if len(list) > most {
			return false
		}
		for _, s := range list {
			if s == "" || !iotSaid(s, size) {
				return false
			}
		}
		return true
	}
	if s := n.SRP; s != nil {
		if !iotSRPStates[s.State] || len(s.Hosts) > 64 || len(s.Services) > 64 {
			return bad
		}
		for _, h := range s.Hosts {
			if h.Name == "" || !iotSaid(h.Name, 128) || len(h.Addresses) > 8 {
				return bad
			}
			for _, a := range h.Addresses {
				if a == "" || !iotAddressRE.MatchString(a) {
					return bad
				}
			}
		}
		for _, v := range s.Services {
			if v.Instance == "" || !iotSaid(v.Instance, 128) || !iotSaid(v.Type, 64) || !iotSaid(v.Host, 128) || !said(v.Subtypes, 8, 64) || !said(v.TXTKeys, 16, 64) ||
				(v.Port != nil && (*v.Port < 0 || *v.Port > 65535)) || (v.TTL != nil && *v.TTL < 0) {
				return bad
			}
		}
	}
	if p := n.Prefixes; p != nil && (!iotAddressRE.MatchString(p.OMR) || !iotAddressRE.MatchString(p.OnLink)) {
		return bad
	}
	return nil
}
