package compose

import (
	"cmp"
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strings"
)

// The AP as the internet gateway (0470): its internet connections, in the
// order they are used, and what a config of them is refused for.

// Connection is one of a gateway's internet connections, as its AP's config
// has it.
type Connection struct {
	ID    string
	Order int
	Set   map[string]any
}

// Connections is a composed config's internet connections in the order they
// are used, the primary first: none where the AP is no gateway. Two with one
// place, which a config is refused for, go by their IDs.
func Connections(doc map[string]any) []Connection {
	g := obj(doc, "gateway")
	if g["enabled"] != true {
		return nil
	}
	all := obj(g, "connections")
	var out []Connection
	for _, id := range sortedKeys(all) {
		set, _ := all[id].(map[string]any)
		order, _ := set["order"].(float64)
		out = append(out, Connection{ID: id, Order: int(order), Set: set})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

// portInNetwork are the settings of a port that say what of the network it
// carries. A port that an internet connection comes in on carries none of
// it, whatever its site says of ports of its name.
var portInNetwork = []string{"mode", "untagged", "tagged", "bond", "sign_in", "vxlan"}

// gatewayPorts takes those settings off the ports a gateway's connections
// come in on. Whether the port is on, and its speed, stay.
func gatewayPorts(doc map[string]any) {
	ports := obj(doc, "ports")
	for _, c := range Connections(doc) {
		name, _ := c.Set["port"].(string)
		set, ok := ports[name].(map[string]any)
		if !ok {
			continue
		}
		for _, f := range portInNetwork {
			delete(set, f)
		}
		if len(set) == 0 {
			delete(ports, name)
		}
	}
	if len(ports) == 0 {
		delete(doc, "ports")
	}
}

// gatewayProblems refuses a connection with no port, place or name, two that
// share a port or a place, and one without what its way of getting an
// address needs.
func gatewayProblems(doc map[string]any) []string {
	var out []string
	ports, orders := map[string]string{}, map[int]string{}
	for _, c := range Connections(doc) {
		where := "gateway.connections." + c.ID
		add := func(format string, args ...any) { out = append(out, where+": "+fmt.Sprintf(format, args...)) }
		if c.Set["name"] == nil {
			add("it has no name")
		}
		if port, _ := c.Set["port"].(string); port == "" {
			add("it has no port or modem")
		} else if other, taken := ports[port]; taken {
			add("port %s is already the connection %s's", port, other)
		} else {
			ports[port] = c.ID
		}
		if c.Order == 0 {
			add("it has no place in the order (order)")
		} else if other, taken := orders[c.Order]; taken {
			add("its place, %d, is already the connection %s's", c.Order, other)
		} else {
			orders[c.Order] = c.ID
		}
		switch c.Set["how"] {
		case "pppoe":
			if c.Set["user"] == nil || c.Set["password"] == nil {
				add("PPPoE needs the provider's user name and password")
			}
		case "fixed":
			address, _ := c.Set["address"].(string)
			router, _ := c.Set["router"].(string)
			if address == "" || router == "" {
				add("a fixed address needs the address and the provider's router")
				break
			}
			on, err := netip.ParsePrefix(address)
			to, err2 := netip.ParseAddr(router)
			switch {
			case err != nil:
				add("%s is no address and prefix length", address)
			case err2 != nil:
				add("%s is no address", router)
			case on.Bits() < 32 && !on.Contains(to):
				add("the provider's router, %s, is not in %s", router, on.Masked())
			case on.Addr() == to:
				add("the address and the provider's router are the same, %s", router)
			}
		}
	}
	for _, a := range asList(obj(doc, "gateway")["check"]) {
		if ip, err := netip.ParseAddr(a); err != nil || ip.IsPrivate() || !ip.IsGlobalUnicast() {
			out = append(out, fmt.Sprintf("gateway.check: %s is not an address on the internet", a))
		}
	}
	return out
}

// asList is a list of strings in a config, or none.
func asList(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, e := range list {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// gatewayMeans holds what a gateway's connections need that its AP said it
// does not have.
func gatewayMeans(doc map[string]any, has *GatewayMeans) []string {
	conns := Connections(doc)
	if has == nil || len(conns) == 0 {
		return nil
	}
	var out []string
	if !has.Firewall {
		out = append(out, "gateway: this AP's firewall is off, and without it nothing would keep the internet out: turn it on there first, with /etc/init.d/firewall enable and then /etc/init.d/firewall start")
	}
	for _, c := range conns {
		if c.Set["how"] == "cellular" {
			if port, _ := c.Set["port"].(string); port != "" && !slices.Contains(has.Modems, port) {
				out = append(out, fmt.Sprintf("gateway.connections.%s: this AP has no modem %s it can use: it has %s", c.ID, port, cmp.Or(strings.Join(has.Modems, ", "), "none")))
			}
			continue
		}
		if port, _ := c.Set["port"].(string); port != "" && !slices.Contains(has.Ports, port) {
			out = append(out, fmt.Sprintf("gateway.connections.%s: this AP has no port %s free for it: it has %s", c.ID, port, cmp.Or(strings.Join(has.Ports, ", "), "none")))
		}
		if c.Set["how"] == "pppoe" && !has.PPPoE {
			out = append(out, fmt.Sprintf("gateway.connections.%s: this AP cannot use PPPoE: install ppp-mod-pppoe on it first", c.ID))
		}
	}
	return out
}
