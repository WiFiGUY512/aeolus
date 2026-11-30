package compose

import (
	"strings"
	"testing"
)

// A network's second RADIUS server (0376) is refused where it is the first
// one, or has no first to be second to; and taken where it is another, or
// the same host at another port.
func TestSecondRADIUSServer(t *testing.T) {
	net := func(radius map[string]any) map[string]any {
		return map[string]any{"network": map[string]any{"corp": map[string]any{"radius": radius}}}
	}
	for name, c := range map[string]struct {
		radius map[string]any
		want   string
	}{
		"another server":       {map[string]any{"auth_server": "192.0.2.1", "backup": map[string]any{"auth_server": "192.0.2.2"}}, ""},
		"the first again":      {map[string]any{"auth_server": "192.0.2.1", "backup": map[string]any{"auth_server": "192.0.2.1"}}, "is the network's first sign-in server too"},
		"the same, other port": {map[string]any{"auth_server": "192.0.2.1", "backup": map[string]any{"auth_server": "192.0.2.1", "auth_port": 1645.0}}, ""},
		"the same, port said":  {map[string]any{"auth_server": "192.0.2.1", "auth_port": 1645.0, "backup": map[string]any{"auth_server": "192.0.2.1"}}, "is the network's first sign-in server too"},
		"no first":             {map[string]any{"backup": map[string]any{"auth_server": "192.0.2.2"}}, "has no first sign-in server"},
		"accounting, no first": {map[string]any{"auth_server": "192.0.2.1", "backup": map[string]any{"auth_server": "192.0.2.2", "acct_server": "192.0.2.2"}}, "has no first accounting server"},
		"accounting, again":    {map[string]any{"auth_server": "192.0.2.1", "acct_server": "192.0.2.3", "backup": map[string]any{"acct_server": "192.0.2.3"}}, "is the network's first accounting server too"},
		"no second":            {map[string]any{"auth_server": "192.0.2.1"}, ""},
	} {
		got := radiusProblems(net(c.radius))
		switch {
		case c.want == "" && len(got) != 0:
			t.Errorf("%s: %v", name, got)
		case c.want != "" && (len(got) != 1 || !strings.Contains(got[0], c.want)):
			t.Errorf("%s: %v, want one that says %q", name, got, c.want)
		}
	}
}
