package compose

import (
	"fmt"
	"slices"
	"strings"
)

// A Gateway profile, put on an interface (0481). The AP is sent what it has
// always known, gateway and its connections (0470): this works them out of
// the profiles and of what each of its interfaces is.

// fromProfile are a connection's settings its profile gives, where the
// interface has none of its own; lineOwn, those only the interface has.
var (
	fromProfile = []string{"name", "how", "apn"}
	lineOwn     = []string{"pin", "user", "password", "address", "router"}
	// ofGateway are the profile's settings that are the whole gateway's.
	ofGateway = []string{"go_back", "check"}
)

// ExitsOff is what an AP's config calls the interfaces that are Off: the
// names of those set to be no way out. A modem among them has OpenWrt turn
// its radio off; a port is left as it is. It is worked out, not a setting,
// so it is added after the schema's check. A name the AP has no modem of is
// nothing to it: a template may say it for APs that lack the modem.
const ExitsOff = "exits_off"

// offs are doc's interfaces that are Off, before exits takes them out of it.
func offs(doc map[string]any) []any {
	var out []any
	all := obj(doc, "exits")
	for _, port := range sortedKeys(all) {
		if obj(all, port)["use"] == "none" {
			out = append(out, port)
		}
	}
	return out
}

// exits turns doc's profiles and interfaces into its gateway, and takes both
// out of it. It returns why they cannot be, if they cannot: no gateway is
// made then.
func exits(doc map[string]any) []string {
	profiles, all := obj(doc, "gateways"), obj(doc, "exits")
	delete(doc, "gateways")
	delete(doc, "exits")
	var gateway string
	var backups, out []string
	set := func(port string) map[string]any { return obj(all, port) }
	for _, port := range sortedKeys(all) {
		switch set(port)["use"] {
		case "gateway":
			if gateway != "" {
				out = append(out, fmt.Sprintf("exits.%s: %s is the gateway already, and an AP has one: make this a backup, or none", port, gateway))
				continue
			}
			gateway = port
		case "backup":
			backups = append(backups, port)
		}
	}
	if gateway == "" && len(backups) == 0 && len(out) == 0 {
		return nil
	}
	if gateway == "" {
		return append(out, fmt.Sprintf("exits.%s: it is a backup, and no interface is the gateway", backups[0]))
	}
	if obj(doc, "gateway")["enabled"] == true {
		return append(out, fmt.Sprintf("exits.%s: this AP has gateway.connections too: set one or the other", gateway))
	}
	place := func(port string) float64 {
		if n, ok := set(port)["order"].(float64); ok {
			return n
		}
		return 100 // after those that have a place
	}
	slices.SortStableFunc(backups, func(a, b string) int { return int(place(a) - place(b)) })

	conns, gw := map[string]any{}, map[string]any{"enabled": true, "connections": nil}
	for i, port := range append([]string{gateway}, backups...) {
		own, profile := set(port), map[string]any{}
		if id, _ := own["profile"].(string); id != "" {
			if profile = obj(profiles, id); len(profile) == 0 {
				out = append(out, fmt.Sprintf("exits.%s: there is no Gateway profile %s here", port, id))
				continue
			}
		} else if port == gateway {
			out = append(out, fmt.Sprintf("exits.%s: the gateway has no profile: pick one", port))
			continue
		}
		c := map[string]any{"port": port, "order": float64(i + 1)}
		for _, f := range fromProfile {
			if v, ok := own[f]; ok {
				c[f] = v
			} else if v, ok := profile[f]; ok {
				c[f] = v
			}
		}
		for _, f := range lineOwn {
			if v, ok := own[f]; ok {
				c[f] = v
			}
		}
		if c["name"] == nil {
			c["name"] = port
		}
		if port == gateway {
			for _, f := range ofGateway {
				if v, ok := profile[f]; ok {
					gw[f] = v
				}
			}
		}
		conns[connectionID(own, port, conns)] = c
	}
	if len(out) > 0 {
		return out
	}
	gw["connections"] = conns
	doc["gateway"] = gw
	return nil
}

// connectionID is what the AP calls the connection on a port: the one it is
// given, or the port's name as an ID allows, which no other has.
func connectionID(own map[string]any, port string, taken map[string]any) string {
	id, _ := own["id"].(string)
	if id == "" {
		id = strings.Map(func(r rune) rune {
			if r == '.' || r == '_' {
				return '-'
			}
			return r
		}, port)
	}
	at := id
	for n := 2; taken[at] != nil; n++ {
		end := fmt.Sprintf("-%d", n)
		at = id[:min(len(id), 16-len(end))] + end
	}
	return at
}
