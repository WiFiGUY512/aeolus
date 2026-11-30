package api

import (
	"net"
	"regexp"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/identify"
	"github.com/WiFiGUY512/aeolus/internal/oui"
)

// What a state report says of the AP's Wi-Fi clients (0066), and of the DHCP
// it saw on its networks.

// wifiClient is one Wi-Fi client on an AP (0066), as nl80211 and the DHCP
// watch saw it: its MAC; its network (Aeolus's, or none for the AP's own),
// SSID and band; its signal and average; its rates each way, in Mbit/s, with
// MCS and streams; its data, packets, retries and failures; how long it has
// been connected, and since it was last heard; and on Aeolus's networks the
// address it uses, the host name it gave, and how it does with DHCP. Its
// retries are null where the AP's radio counted none for it: an ath11k
// radio counts them only for a client that joined while its extended tx
// stats were on (0164).
type wifiClient struct {
	MAC        string   `json:"mac"`
	Network    string   `json:"network"`
	SSID       string   `json:"ssid"`
	Band       string   `json:"band"`
	Signal     *int     `json:"signal"`
	SignalAvg  *int     `json:"signal_avg"`
	RxRate     *float64 `json:"rx_rate"`
	RxMCS      *int     `json:"rx_mcs"`
	RxNSS      *int     `json:"rx_nss"`
	TxRate     *float64 `json:"tx_rate"`
	TxMCS      *int     `json:"tx_mcs"`
	TxNSS      *int     `json:"tx_nss"`
	RxBytes    int64    `json:"rx_bytes"`
	TxBytes    int64    `json:"tx_bytes"`
	RxPackets  int64    `json:"rx_packets"`
	TxPackets  int64    `json:"tx_packets"`
	TxRetries  *int64   `json:"tx_retries"`
	TxFailed   int64    `json:"tx_failed"`
	Connected  int64    `json:"connected"`
	InactiveMS int64    `json:"inactive_ms"`
	Address    string   `json:"address"`
	Host       string   `json:"host"`
	DHCP       string   `json:"dhcp"`
	// What it said of itself in DHCP, and the 802.11 features its
	// association showed (0067).
	// The VLAN a per-user key put it in, if any (0070).
	VLAN *int `json:"vlan"`
	// Who it signed in as on WPA Enterprise (0113), as hostapd has it.
	User        string `json:"user,omitempty"`
	VendorClass string `json:"vendor_class"`
	Params      string `json:"params"`
	Gen         string `json:"gen"`
	K           *bool  `json:"k"`
	V           *bool  `json:"v"`
	W           *bool  `json:"w"`
	// Whether the key management it chose is a fast transition's, 802.11r
	// (0150); not there from an agent that does not ask.
	R   *bool `json:"r,omitempty"`
	MBO *bool `json:"mbo"`
	WMM *bool `json:"wmm"`
	// Added by the manager when the report arrives (0067): the maker by
	// OUI, whether the MAC is private, and a guess at what the device is.
	Maker   string `json:"maker,omitempty"`
	Private bool   `json:"private,omitempty"`
	Kind    string `json:"kind,omitempty"`
	OS      string `json:"os,omitempty"`
	Basis   string `json:"basis,omitempty"`
	// Added by the manager too: that it is an AP's scan radio, joined as a
	// client for a test (0121), and no device of anyone's.
	TestClient bool `json:"test_client,omitempty"`
}

// gens are the 802.11 generations a client can show: n, ac, ax and be, or
// none, for a/b/g (0067).
var gens = map[string]bool{"": true, "n": true, "ac": true, "ax": true, "be": true}

// paramsRE is a DHCP parameter request list, as the prober writes it.
var paramsRE = regexp.MustCompile(`^([0-9]{1,3}(,[0-9]{1,3}){0,63})?$`)

// identify adds to each client what the manager knows of it (0067): its
// maker, by OUI; whether its MAC is private; and a guess at its kind and
// operating system, with what the guess went on. One that is an AP's scan
// radio making a client test (0121) is said to be that, and not guessed at.
func (st *stateReport) identify(own map[string]hierarchy.NodeID) {
	// And what its Bluetooth radio hears (0157).
	st.BLEDevices.name()
	for i := range st.Clients {
		c := &st.Clients[i]
		c.Maker, c.Private = oui.Lookup(c.MAC)
		if _, c.TestClient = own[strings.ToLower(c.MAC)]; c.TestClient {
			c.Kind, c.OS, c.Basis = "", "", ""
			continue
		}
		g := identify.Of(identify.Evidence{Host: c.Host, VendorClass: c.VendorClass, Params: c.Params, Maker: c.Maker, Private: c.Private})
		c.Kind, c.OS, c.Basis = g.Kind, g.OS, g.Basis
	}
}

// The verdicts of the DHCP watch on a client (0065); "" off Aeolus's networks.
var clientDHCP = map[string]bool{"": true, "ok": true, "static": true, "none": true, "unknown": true}

// check holds a client to what the prober writes.
func (c wifiClient) check() error {
	bad := badRequest("clients: each has a MAC, a network ID or none, an SSID of at most 32 bytes, a band (2g, 5g or 6g), a signal from -150 to 50 dBm, rates up to 100000 Mbit/s, MCS up to 31 and up to 16 streams, counts not negative, an IPv4 address or none, a printable host name of at most 64 characters, a DHCP verdict (ok, static, none or unknown), and a printable user name of at most 64 characters")
	inRange := func(p *int, lo, hi int) bool { return p == nil || (*p >= lo && *p <= hi) }
	rate := func(p *float64) bool { return p == nil || (*p >= 0 && *p <= 100000) }
	ip := net.ParseIP(c.Address)
	if !macRE.MatchString(c.MAC) || (c.Network != "" && !networkIDRE.MatchString(c.Network)) || len(c.SSID) > 32 ||
		(c.Band != "" && !bands[c.Band]) || !inRange(c.Signal, -150, 50) || !inRange(c.SignalAvg, -150, 50) ||
		!rate(c.RxRate) || !rate(c.TxRate) || !inRange(c.RxMCS, 0, 31) || !inRange(c.TxMCS, 0, 31) || !inRange(c.RxNSS, 0, 16) || !inRange(c.TxNSS, 0, 16) ||
		c.RxBytes < 0 || c.TxBytes < 0 || c.RxPackets < 0 || c.TxPackets < 0 || (c.TxRetries != nil && *c.TxRetries < 0) || c.TxFailed < 0 || c.Connected < 0 || c.InactiveMS < 0 ||
		(c.Address != "" && (ip == nil || ip.To4() == nil)) || len(c.Host) > 64 || !printable(c.Host) || !clientDHCP[c.DHCP] ||
		len(c.VendorClass) > 64 || !printable(c.VendorClass) || !paramsRE.MatchString(c.Params) || !gens[c.Gen] ||
		(c.VLAN != nil && (*c.VLAN < 1 || *c.VLAN > 4094)) || len(c.User) > 64 || !printable(c.User) {
		return bad
	}
	return nil
}

// dhcpState is what the AP saw of one network's DHCP on its Wi-Fi
// interfaces (0065): the servers that answered, and when last; how many of
// the clients' requests in the last 10 minutes were answered, and how many
// not, and which clients made those; requests more than one server answered;
// and the clients that don't use DHCP, with the address each shows.
type dhcpState struct {
	Servers           []dhcpServer    `json:"servers"`
	Answered          int             `json:"answered"`
	Unanswered        int             `json:"unanswered"`
	UnansweredClients []string        `json:"unanswered_clients"`
	Duplicates        []dhcpDuplicate `json:"duplicates"`
	Without           []dhcpClient    `json:"without"`
}

type dhcpServer struct {
	ID      string `json:"id"`
	MAC     string `json:"mac"`
	Answers int    `json:"answers"`
	Ago     int64  `json:"ago"`
}

type dhcpDuplicate struct {
	Servers []string `json:"servers"`
	Client  string   `json:"client"`
	Ago     int64    `json:"ago"`
}

type dhcpClient struct {
	MAC       string  `json:"mac"`
	JoinedAgo int64   `json:"joined_ago"`
	Address   *string `json:"address"`
}

// check holds a network's DHCP findings to what the prober writes: IPv4
// addresses, MACs, counts that are not negative, and short lists.
func (d dhcpState) check(id string) error {
	bad := badRequest("dhcp.%s: servers by IPv4 address and MAC, counts not negative, clients by MAC, at most 8 servers, 16 unanswered clients, 8 duplicates and 32 clients without DHCP", id)
	ipv4 := func(s string) bool {
		ip := net.ParseIP(s)
		return ip != nil && ip.To4() != nil
	}
	if !networkIDRE.MatchString(id) || len(d.Servers) > 8 || len(d.UnansweredClients) > 16 || len(d.Duplicates) > 8 || len(d.Without) > 32 ||
		d.Answered < 0 || d.Unanswered < 0 {
		return bad
	}
	for _, s := range d.Servers {
		if !ipv4(s.ID) || !macRE.MatchString(s.MAC) || s.Answers < 0 || s.Ago < 0 {
			return bad
		}
	}
	for _, m := range d.UnansweredClients {
		if !macRE.MatchString(m) {
			return bad
		}
	}
	for _, x := range d.Duplicates {
		if !macRE.MatchString(x.Client) || x.Ago < 0 || len(x.Servers) < 2 || len(x.Servers) > 8 {
			return bad
		}
		for _, s := range x.Servers {
			if !ipv4(s) {
				return bad
			}
		}
	}
	for _, c := range d.Without {
		if !macRE.MatchString(c.MAC) || c.JoinedAgo < 0 || (c.Address != nil && !ipv4(*c.Address)) {
			return bad
		}
	}
	return nil
}
