package eapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Port is one of a switch's Ethernet ports, as "show interfaces" has it
// (0357): its name and what a person wrote of it; whether it has a link,
// and at what speed, in Mbit/s, and duplex; and its counters since they
// were last cleared, in being what came in to the switch: its bytes,
// errors and discards each way, and how often its link came or went.
type Port struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Up          bool   `json:"up"`
	Speed       int    `json:"speed,omitempty"`
	Full        bool   `json:"full"`
	InBytes     int64  `json:"in_bytes"`
	OutBytes    int64  `json:"out_bytes"`
	InErrors    int64  `json:"in_errors"`
	OutErrors   int64  `json:"out_errors"`
	InDiscards  int64  `json:"in_discards"`
	OutDiscards int64  `json:"out_discards"`
	Changes     int64  `json:"changes"`
}

// AllCommands are what ReadAll asks a switch, in one request: Commands, and
// its ports with their counters.
var AllCommands = append(append([]string{}, Commands...), "show interfaces")

// ReadAll asks the switch at host all of AllCommands, and makes a Switch of
// it, its Ports with it.
func ReadAll(ctx context.Context, hc *http.Client, host, user, password string) (*Switch, error) {
	res, err := Run(ctx, hc, host, user, password, AllCommands)
	if err != nil {
		return nil, err
	}
	sw, err := Parse(host, res[:len(Commands)])
	if err != nil {
		return nil, fmt.Errorf("%s: %v", host, err)
	}
	if sw.Ports, err = ParsePorts(res[len(Commands)]); err != nil {
		return nil, fmt.Errorf("%s: %v", host, err)
	}
	sw.At = time.Now()
	return sw, nil
}

// ParsePorts makes the Ethernet ports of the answer to "show interfaces",
// in the switch's own order, Ethernet2 before Ethernet10. A VLAN's, a port
// channel's, a loopback's and the management port are no ports of the
// wire's; nor is one the switch gives no counters of.
func ParsePorts(raw json.RawMessage) ([]Port, error) {
	// A number is taken as a float: a counter may be written past what an
	// int holds, and a rate with a fraction.
	var all struct {
		Interfaces map[string]struct {
			Name        string  `json:"name"`
			Description string  `json:"description"`
			Status      string  `json:"interfaceStatus"`
			Bandwidth   float64 `json:"bandwidth"`
			Duplex      string  `json:"duplex"`
			Counters    *struct {
				InOctets    float64 `json:"inOctets"`
				OutOctets   float64 `json:"outOctets"`
				InDiscards  float64 `json:"inDiscards"`
				OutDiscards float64 `json:"outDiscards"`
				InErrors    float64 `json:"totalInErrors"`
				OutErrors   float64 `json:"totalOutErrors"`
				Changes     float64 `json:"linkStatusChanges"`
			} `json:"interfaceCounters"`
		} `json:"interfaces"`
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("%q answered with what is not understood", "show interfaces")
	}
	var out []Port
	for key, i := range all.Interfaces {
		name := i.Name
		if name == "" {
			name = key
		}
		if !strings.HasPrefix(name, "Ethernet") || i.Counters == nil {
			continue
		}
		p := Port{
			Name: name, Description: i.Description, Up: i.Status == "connected", Full: i.Duplex != "duplexHalf",
			InBytes: int64(i.Counters.InOctets), OutBytes: int64(i.Counters.OutOctets),
			InErrors: int64(i.Counters.InErrors), OutErrors: int64(i.Counters.OutErrors),
			InDiscards: int64(i.Counters.InDiscards), OutDiscards: int64(i.Counters.OutDiscards),
			Changes: int64(i.Counters.Changes),
		}
		if p.Up {
			p.Speed = int(i.Bandwidth / 1e6)
		}
		out = append(out, p)
	}
	sort.Slice(out, func(a, b int) bool { return portLess(out[a].Name, out[b].Name) })
	return out, nil
}

// portLess orders ports as a switch does: by each run of digits as a
// number, so Ethernet2 comes before Ethernet10, and Ethernet3/1 before
// Ethernet3/10.
func portLess(a, b string) bool {
	for a != "" && b != "" {
		x, ra := chunk(a)
		y, rb := chunk(b)
		if x != y {
			if isDigits(x) && isDigits(y) {
				if len(x) != len(y) {
					return len(x) < len(y)
				}
			}
			return x < y
		}
		a, b = ra, rb
	}
	return a == "" && b != ""
}

// chunk is the leading run of s that is all digits or all not, with its
// leading zeros taken off a number, and the rest.
func chunk(s string) (string, string) {
	digit := s[0] >= '0' && s[0] <= '9'
	i := 1
	for i < len(s) && (s[i] >= '0' && s[i] <= '9') == digit {
		i++
	}
	c := s[:i]
	if digit {
		if c = strings.TrimLeft(c, "0"); c == "" {
			c = "0"
		}
	}
	return c, s[i:]
}

// isDigits says a text is digits alone, and at least one.
func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// GatewayPorts are the Ethernet ports the switch's default route leaves by
// (0357): where its next hop is behind a VLAN, the port its ARP or its MAC
// table has that router on; where it is a port channel, its members. None
// where the switch has no default route, or has not learned where its
// router is.
func (sw *Switch) GatewayPorts() []string {
	seen := map[string]bool{}
	var out []string
	add := func(port string) {
		ports := sw.Channels[port]
		if len(ports) == 0 {
			ports = []string{port}
		}
		for _, p := range ports {
			if strings.HasPrefix(p, "Ethernet") && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	for _, d := range sw.Default {
		if strings.HasPrefix(d.Interface, "Ethernet") || strings.HasPrefix(d.Interface, "Port-Channel") {
			add(d.Interface)
			continue
		}
		a, ok := sw.ARPOf(d.Address)
		if !ok {
			continue
		}
		port := a.Port
		if port == "" {
			if l, ok := sw.Where(a.MAC, 0); ok {
				port = l.Port
			}
		}
		if port != "" {
			add(port)
		}
	}
	sort.Slice(out, func(a, b int) bool { return portLess(out[a], out[b]) })
	return out
}
