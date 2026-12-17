package api

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/eapi"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// How the switches' ports are watched (0357): a switch's ports' minutes are
// kept a week. A minute is what its counters moved between two askings a
// minute apart; one counted over under switchSecsLeast or over
// switchSecsMost seconds, as after the manager or a switch was away, is no
// minute and is not kept.
const (
	switchMinutesKeep = 7 * 24 * time.Hour
	switchSecsLeast   = 20
	switchSecsMost    = 600
)

// switchSite is the switches set at one Locations node (system.switches,
// 0168, 0440), their addresses, each with how it is read, and the APs they
// are read for.
type switchSite struct {
	node  hierarchy.NodeID
	addrs []string
	hows  map[string]switchHow
	aps   []hierarchy.NodeID
}

// switchSeen is what the manager last read of one switch's ports (0357):
// where it is set; when it was last asked; what it last said, at sw.At;
// when it was last read, zero where not in the week the minutes are kept;
// and where the last asking failed, why, and since when it has: since it
// was last read, as the minutes kept say across the manager's restarts, or
// where none is kept, since this manager first asked it.
type switchSeen struct {
	node    hierarchy.NodeID
	at      time.Time
	sw      *eapi.Switch
	read    time.Time
	err     string
	failing time.Time
}

// switchBook is each switch as last read, by its address as set.
type switchBook struct {
	sync.Mutex
	seen map[string]*switchSeen
	// read asks one switch for its ports; readSwitch unless a test sets
	// another.
	read func(ctx context.Context, host string, how switchHow) (*eapi.Switch, error)
}

// switchSites are the switches the APs are read for, a site each node they
// are set at, in the tree's order of APs, each read as switchesFor says: as
// a client's way out reads them (0168, 0440).
func (s *Server) switchSites(state *change.State) []switchSite {
	t := state.Org.Locations
	by := map[hierarchy.NodeID]int{}
	hows := map[string]*switchHow{}
	var out []switchSite
	for _, ap := range t.APs() {
		asks, _ := s.switchesFor(state, ap, hows)
		for _, a := range asks {
			i, ok := by[a.node]
			if !ok {
				i = len(out)
				by[a.node] = i
				out = append(out, switchSite{node: a.node, hows: map[string]switchHow{}})
			}
			site := &out[i]
			if _, had := site.hows[a.addr]; !had {
				site.addrs = append(site.addrs, a.addr)
				site.hows[a.addr] = a.how
			}
			if !slices.Contains(site.aps, ap) {
				site.aps = append(site.aps, ap)
			}
		}
	}
	return out
}

// WatchSwitches reads the switches' ports every interval until ctx ends
// (0357), and keeps what each minute came to on them.
func (s *Server) WatchSwitches(ctx context.Context, every time.Duration) {
	nowAndEvery(ctx, every, func() { s.readSwitchPorts(ctx) })
}

// readSwitchPorts asks every switch set, all at once and each once though
// it be set at two sites, and keeps what the time since the last asking
// came to on each one's ports. A switch that cannot be read is said so in
// the log when it begins, and when it is read again; one no longer set is
// forgotten.
func (s *Server) readSwitchPorts(ctx context.Context) {
	type asking struct {
		node hierarchy.NodeID
		addr string
		sw   *eapi.Switch
		err  error
	}
	var asks []*asking
	asked := map[string]bool{}
	var wg sync.WaitGroup
	s.switches.Lock()
	read := s.switches.read
	s.switches.Unlock()
	if read == nil {
		read = func(ctx context.Context, host string, how switchHow) (*eapi.Switch, error) {
			return readSwitch(ctx, host, how, true)
		}
	}
	for _, site := range s.switchSites(s.log.Snapshot()) {
		for _, addr := range site.addrs {
			if asked[addr] {
				continue
			}
			asked[addr] = true
			a := &asking{node: site.node, addr: addr}
			asks = append(asks, a)
			wg.Add(1)
			go func(how switchHow) {
				defer wg.Done()
				rctx, cancel := context.WithTimeout(ctx, switchesWait)
				defer cancel()
				a.sw, a.err = read(rctx, a.addr, how)
			}(site.hows[addr])
		}
	}
	wg.Wait()
	if ctx.Err() != nil {
		return
	}
	now := time.Now()
	var minutes []conditions.SwitchMinute
	s.switches.Lock()
	if s.switches.seen == nil {
		s.switches.seen = map[string]*switchSeen{}
	}
	for addr := range s.switches.seen {
		if !asked[addr] {
			delete(s.switches.seen, addr)
		}
	}
	for _, a := range asks {
		seen := s.switches.seen[a.addr]
		if seen == nil {
			seen = &switchSeen{}
			s.switches.seen[a.addr] = seen
		}
		seen.node, seen.at = a.node, now
		if a.err != nil {
			if why := a.err.Error(); why != seen.err {
				slog.Warn("switches: a switch's ports could not be read", "switch", a.addr, "why", why)
				seen.err = why
			}
			if seen.failing.IsZero() {
				if seen.read.IsZero() {
					seen.read = s.switchLastRead(a.addr)
				}
				seen.failing = now
				if !seen.read.IsZero() {
					seen.failing = seen.read
				}
			}
			continue
		}
		if seen.sw == nil || seen.err != "" {
			up := 0
			for _, p := range a.sw.Ports {
				if p.Up {
					up++
				}
			}
			slog.Info("switches: a switch's ports are read", "switch", a.addr, "name", a.sw.Hostname, "ports", len(a.sw.Ports), "up", up)
		}
		if seen.sw != nil {
			minutes = append(minutes, portMinutes(a.addr, seen.sw, a.sw)...)
		}
		seen.sw, seen.read, seen.err, seen.failing = a.sw, now, "", time.Time{}
	}
	s.switches.Unlock()
	if err := s.conds.RecordSwitchMinutes(minutes); err != nil {
		slog.Warn("switches: the ports' minutes were not kept", "err", err)
	}
}

// switchLastRead is when a switch was last read, by the minutes kept of
// it: zero where none is kept.
func (s *Server) switchLastRead(addr string) time.Time {
	at, err := s.conds.SwitchLastRead(addr)
	if err != nil {
		slog.Warn("switches: when a switch was last read is not known", "switch", addr, "err", err)
	}
	if at == nil {
		return time.Time{}
	}
	return *at
}

// portMinutes is what the time between two readings of a switch came to on
// each of its ports (0357), stamped with the minute of the later: what each
// counter moved, and its bytes as Mbit/s. Nothing where the readings are
// not about a minute apart. A port whose counters ran backwards, cleared or
// the switch started again, has no minute; nor has one with no link at
// either reading that counted nothing. Bytes past what its link carries are
// no count, as with an AP's uplink (0351), and are left out, the rest kept.
func portMinutes(device string, was, now *eapi.Switch) []conditions.SwitchMinute {
	secs := int(now.At.Sub(was.At).Seconds() + 0.5)
	if secs < switchSecsLeast || secs > switchSecsMost {
		return nil
	}
	before := map[string]eapi.Port{}
	for _, p := range was.Ports {
		before[p.Name] = p
	}
	at := now.At.Truncate(time.Minute)
	var out []conditions.SwitchMinute
	for _, p := range now.Ports {
		q, ok := before[p.Name]
		if !ok {
			continue
		}
		rx, tx := p.InBytes-q.InBytes, p.OutBytes-q.OutBytes
		errs := p.InErrors - q.InErrors + p.OutErrors - q.OutErrors
		in, outd, changes := p.InDiscards-q.InDiscards, p.OutDiscards-q.OutDiscards, p.Changes-q.Changes
		if rx < 0 || tx < 0 || p.InErrors < q.InErrors || p.OutErrors < q.OutErrors || in < 0 || outd < 0 || changes < 0 {
			continue
		}
		if !p.Up && !q.Up && changes == 0 && rx == 0 && tx == 0 {
			continue
		}
		m := conditions.SwitchMinute{Device: device, At: at, Port: p.Name, Up: p.Up, Secs: secs, Errors: errs, RxDrops: in, TxDrops: outd, Changes: changes}
		// One that lost its link since is said at the speed it had.
		speed, full := p.Speed, p.Full
		if speed == 0 {
			speed, full = q.Speed, q.Full
		}
		if speed > 0 {
			m.Speed, m.Full = &speed, &full
		}
		mbit := func(bytes int64) float64 { return math.Round(float64(bytes)*8/float64(secs)/1e3) / 1e3 }
		if r, t := mbit(rx), mbit(tx); speed == 0 || (r <= float64(speed)*1.05 && t <= float64(speed)*1.05) {
			m.Rx, m.Tx, m.RxBytes, m.TxBytes = &r, &t, rx, tx
		}
		out = append(out, m)
	}
	return out
}
