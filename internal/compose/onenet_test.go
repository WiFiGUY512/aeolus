package compose

import (
	"slices"
	"testing"
)

// One private network, on one VLAN, is a home's (0487); one more on another
// VLAN, or one that takes in strangers, is not.
func TestOneNetwork(t *testing.T) {
	net := func(ssid string, vlan float64, more map[string]any) map[string]any {
		n := map[string]any{"ssid": ssid, "security": "wpa2-psk", "transport": map[string]any{"primary": map[string]any{"type": "vlan", "vlan": vlan}}}
		for k, v := range more {
			n[k] = v
		}
		return n
	}
	home := net("Home", 1, nil)
	for _, c := range []struct {
		name string
		nets map[string]any
		want []string
	}{
		{"none", nil, nil},
		{"one", map[string]any{"home": home}, []string{"Home"}},
		{"two on it", map[string]any{"home": home, "iot": net("IoT", 1, nil)}, []string{"Home", "IoT"}},
		{"a guest one turned off", map[string]any{"home": home, "guest": net("Guest", 1, map[string]any{"security": "open", "enabled": false})}, []string{"Home"}},
		{"a second VLAN", map[string]any{"home": home, "iot": net("IoT", 20, nil)}, nil},
		{"open", map[string]any{"home": home, "guest": net("Guest", 1, map[string]any{"security": "open"})}, nil},
		{"owe", map[string]any{"guest": net("Guest", 1, map[string]any{"security": "owe"})}, nil},
		{"isolated", map[string]any{"home": home, "guest": net("Guest", 1, map[string]any{"isolation": true})}, nil},
		{"internet alone", map[string]any{"home": home, "guest": net("Guest", 1, map[string]any{"reach": "internet"})}, nil},
		{"a portal", map[string]any{"home": home, "guest": net("Guest", 1, map[string]any{"portal": "click"})}, nil},
		{"keys with VLANs", map[string]any{"home": net("Home", 1, map[string]any{"keys": map[string]any{"vlans": []any{20.0}}})}, nil},
		{"a server's VLANs", map[string]any{"home": net("Home", 1, map[string]any{"radius": map[string]any{"vlans": []any{20.0}}})}, nil},
		{"a tunnel", map[string]any{"home": net("Home", 1, map[string]any{"transport": map[string]any{"primary": map[string]any{"type": "vxlan"}}})}, nil},
		{"a fallback", map[string]any{"home": net("Home", 1, map[string]any{"transport": map[string]any{"primary": map[string]any{"type": "vlan", "vlan": 1.0}, "fallback": map[string]any{"type": "vxlan"}}})}, nil},
	} {
		if got, vlan := OneNetwork(map[string]any{"network": c.nets}); !slices.Equal(got, c.want) || (vlan == 1) != (c.want != nil) {
			t.Errorf("%s: %q on VLAN %d, want %q", c.name, got, vlan, c.want)
		}
	}
}
