package alerts

import (
	"cmp"
	"fmt"
)

// The alerts of an internet gateway's connections (0470).

// connectionWhy says what is wrong with a connection, by the state its
// gateway gives it; "" where nothing is, or it is still being looked at.
func connectionWhy(state, port, address string) string {
	switch state {
	case "down":
		return "it is connected, and nothing on the internet answers over it"
	case "no-link":
		return fmt.Sprintf("nothing is connected on %s, or it is off", port)
	case "no-address":
		return fmt.Sprintf("what is on %s gives it no address", port)
	case "overlap":
		return fmt.Sprintf("the address it is given, %s, is one of your network's own: either its cable goes back into the network, or the provider's box uses the same addresses as you do, and has to use others", address)
	}
	return ""
}

// gatewayAlerts are those of an AP that is the internet gateway: no
// connection works; the one in use is not the first; another does not work,
// which would be found out only when it is needed; and nothing watches them.
func gatewayAlerts(in Input, r *report, add func(since *int, sev, kind, subject, short, msg string)) {
	g := r.Gateway
	if g == nil {
		return
	}
	if !g.Running {
		// Its watcher has its first look within seconds of a start.
		if r.Uptime != nil && *r.Uptime < 180 {
			return
		}
		add(nil, Warning, "gateway-unwatched", "", "internet connections not watched",
			"it is the internet gateway, and nothing on it looks after its connections: the internet stays by the one in use while that has a link, and moves to no backup if it stops working. Its aeolus-gateway did not start, or stopped: its log says why")
		return
	}
	name := func(id string) string { return cmp.Or(in.Connections[id], id) }
	if !g.Online {
		var why string
		var since *int
		for _, c := range g.Connections {
			w := connectionWhy(c.State, c.Port, c.Address)
			if w == "" {
				w = "it is being looked at"
			}
			why += fmt.Sprintf("; %s: %s", name(c.ID), w)
			// It has been off since the last of them went.
			if c.Ago != nil && (since == nil || *c.Ago < *since) {
				since = c.Ago
			}
		}
		if r.Uptime != nil && *r.Uptime < 180 {
			return // it starts, and so may what its connections are on
		}
		add(since, Critical, "no-internet", "", "no internet", "none of its internet connections works, so the network has no internet"+why)
		return
	}
	for i, c := range g.Connections {
		why := connectionWhy(c.State, c.Port, c.Address)
		if i == 0 && c.ID != g.Active {
			if why == "" {
				why = "it works again, and is gone back to once it has for as long as is set, or when a person says so"
			}
			add(g.Since, Warning, "on-backup", "", "on "+name(g.Active)+", a backup",
				fmt.Sprintf("the internet is by %s, a backup connection, not %s: %s", name(g.Active), name(c.ID), why))
			continue
		}
		if why != "" && c.ID != g.Active {
			add(c.Ago, Warning, "connection-down", c.ID, name(c.ID)+" does not work",
				fmt.Sprintf("%s, one of its internet connections, does not work: %s. The internet is by %s, and this one cannot take over", name(c.ID), why, name(g.Active)))
		}
	}
}
