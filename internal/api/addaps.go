package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/onboard"
)

// Adding APs from the manager (0474): it finds the OpenWrt devices on its
// networks and its APs', signs in to one with a user and password a person gives,
// says what it is, and has it join. It is a shell as root on whatever is
// signed in to, so it is for who may have one on every AP: the shell right
// at the Org's root. The password is held for the one request, or until the
// join it was given for is over, and is in no log and no store.

const (
	addLimit = 45 * time.Minute // the longest one is followed, its update with it
	addKept  = time.Hour        // how long how it went is told
	addMost  = 8                // joins at once
)

// BuildFeeds says whether a port build's packages are to be had (0472).
type BuildFeeds interface {
	Offers(ctx context.Context, kernel, build string) (bool, error)
}

// WithBuildFeeds gives the server the feeds that builds' packages come from.
func (s *Server) WithBuildFeeds(f BuildFeeds) *Server {
	s.builds = f
	return s
}

// adding is an AP being joined, as a page reads it.
type adding struct {
	Address string     `json:"address"`
	Step    string     `json:"step"`
	Log     string     `json:"log"`
	State   string     `json:"state"` // running, done or failed
	Error   string     `json:"error"`
	Ports   []string   `json:"ports"` // to pick the uplink from, where the AP could not tell
	By      string     `json:"by"`
	Site    string     `json:"site"` // the site it is adopted into; "" leaves it in New APs
	AP      string     `json:"ap"`   // the AP it is, once it has joined
	Began   time.Time  `json:"began"`
	Ended   *time.Time `json:"ended"`
}

// addBook is the joins under way and lately over, by address.
type addBook struct {
	mu     sync.Mutex
	m      map[netip.AddrPort]*adding
	search sync.Mutex     // one search at a time
	told   []netip.Prefix // searched in place of the manager's own networks, where set
	nets   []netip.Prefix
	found  []onboard.Found // what the last search found, and when
	at     time.Time
	heard  map[netip.Addr]*helloed                                     // the devices whose beacon called (0475)
	at1    func(context.Context, netip.AddrPort) (onboard.Found, bool) // for a test, in place of onboard.At
}

// begin notes a join of addr, unless one is under way or too many are.
func (b *addBook) begin(addr netip.AddrPort, by, site string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	running := 0
	for k, a := range b.m {
		switch {
		case a.State == "running" && k == addr:
			return &apiError{http.StatusConflict, "that AP is being added already"}
		case a.State == "running":
			running++
		case time.Since(*a.Ended) > addKept:
			delete(b.m, k)
		}
	}
	if running >= addMost {
		return &apiError{http.StatusConflict, "8 APs are being added already: wait for one to finish"}
	}
	if b.m == nil {
		b.m = map[netip.AddrPort]*adding{}
	}
	b.m[addr] = &adding{Address: onboard.HostPort(addr), Step: "signing in", State: "running", Ports: []string{}, By: by, Site: site, Began: time.Now()}
	return nil
}

// say notes how a join stands.
func (b *addBook) say(addr netip.AddrPort, step, log string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if a := b.m[addr]; a != nil {
		a.Step, a.Log = step, log
	}
}

// is notes which AP it is.
func (b *addBook) is(addr netip.AddrPort, id hierarchy.NodeID) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if a := b.m[addr]; a != nil {
		a.AP = string(id)
	}
}

// look searches the manager's networks and those of its APs, at aps, unless
// a search is under way, and keeps what it finds.
func (b *addBook) look(ctx context.Context, aps []netip.Addr) bool {
	if !b.search.TryLock() {
		return false
	}
	defer b.search.Unlock()
	nets := onboard.Networks(b.told, aps)
	found := onboard.Search(ctx, nets)
	if ctx.Err() != nil {
		return true // cut short: what was known stands
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nets, b.found, b.at = nets, found, time.Now()
	return true
}

// WithFindNetworks sets the networks searched for APs in place of the
// manager's own (0474), comma between; "" keeps its own.
func (s *Server) WithFindNetworks(nets string) (*Server, error) {
	told, err := onboard.Told(nets)
	if err != nil {
		return s, err
	}
	s.adds.told = told
	return s, nil
}

// apsHeard is how lately an AP must have called for the network it called
// from to be searched: one gone since may have been anywhere.
const apsHeard = 7 * 24 * time.Hour

// apsAt are the addresses the manager's APs last called from. One it cannot
// read is left out: the search goes on without.
func (s *Server) apsAt() []netip.Addr {
	var out []netip.Addr
	for _, id := range s.log.Snapshot().Org.Locations.APs() {
		l, err := s.conds.Latest(id)
		if err != nil || l.Seen == nil || time.Since(l.Seen.At) > apsHeard {
			continue
		}
		if a, err := netip.ParseAddr(l.Seen.Source); err == nil {
			out = append(out, a)
		}
	}
	return out
}

// FindAPs searches the manager's networks, and those its APs are on, for APs
// that have not joined (0474), at once and then every so often, until ctx ends. It signs in to
// nothing.
func (s *Server) FindAPs(ctx context.Context, every time.Duration) {
	if s.install == nil || s.agents == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		s.adds.look(ctx, s.apsAt())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// end notes how it went.
func (b *addBook) end(addr netip.AddrPort, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	a := b.m[addr]
	if a == nil {
		return
	}
	now := time.Now()
	a.Ended, a.State = &now, "done"
	if err != nil {
		a.State, a.Error = "failed", err.Error()
		var need *onboard.NeedPort
		if errors.As(err, &need) {
			a.Ports = append(a.Ports, need.Ports...)
		}
	}
}

// all are the joins, as they stand.
func (b *addBook) all() []adding {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []adding{}
	for _, a := range b.m {
		if a.Ended == nil || time.Since(*a.Ended) <= addKept {
			out = append(out, *a)
		}
	}
	return out
}

// mayAdd says whether the caller may sign in to APs here, and this manager
// has an agent to put on them.
func (s *Server) mayAdd(c call) error {
	t := c.state.Org.Locations
	if !may(c, change.Locations, t, t.Root(), access.Shell) {
		return &apiError{http.StatusForbidden, "signing in to an AP is a shell on it as root, which needs the shell right on the Org: an admin's (0474)"}
	}
	if s.install == nil || s.agents == nil {
		return &apiError{http.StatusNotFound, "this manager hands out no agent"}
	}
	return nil
}

// foundAP is a device found, and the AP of the manager's it is, if one last
// called from there.
type foundAP struct {
	onboard.Found
	AP   string `json:"ap"`
	Name string `json:"name"`
	Says string `json:"says"` // what its beacon says it is (0475), or ""
}

// addFindOn searches one network a person names, and keeps nothing of it.
func (s *Server) addFindOn(w http.ResponseWriter, r *http.Request, c call, network string) error {
	p, err := onboard.Network(network)
	if err != nil {
		return badRequest("%v", err)
	}
	if !s.adds.search.TryLock() {
		return &apiError{http.StatusConflict, "a search is under way already: try again in a moment"}
	}
	defer s.adds.search.Unlock()
	nets := []netip.Prefix{p}
	found, err := s.named(c, onboard.Search(r.Context(), nets))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"networks": nets, "found": found})
	return nil
}

// addFind looks for APs: POST /v1/add/find {address}. With a network for the
// address, as 192.168.5.0/24, on that one. With an address, at
// that one alone; without, on its own networks and its APs'. It signs in to
// nothing. {networks, found: [{address, host_key, fingerprint, server,
// openwrt, ap, name}]}, and after a search all that GET /v1/add gives.
func (s *Server) addFind(w http.ResponseWriter, r *http.Request, c call) error {
	if err := s.mayAdd(c); err != nil {
		return err
	}
	var body struct {
		Address string `json:"address"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	if strings.Contains(body.Address, "/") {
		return s.addFindOn(w, r, c, body.Address)
	}
	if body.Address != "" {
		addr, err := onboard.Address(body.Address)
		if err != nil {
			return badRequest("%v", err)
		}
		f, ok := onboard.At(r.Context(), addr)
		if !ok {
			return &apiError{http.StatusNotFound, "nothing answers SSH at " + body.Address}
		}
		found, err := s.named(c, []onboard.Found{f})
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"networks": []netip.Prefix{}, "found": found})
		return nil
	}
	if !s.adds.look(r.Context(), s.apsAt()) {
		return &apiError{http.StatusConflict, "a search is under way already"}
	}
	return s.addList(w, r, c)
}

// named are devices found, each with the AP of the manager's it is, if any.
func (s *Server) named(c call, found []onboard.Found) ([]foundAP, error) {
	ours := map[string]foundAP{}
	t := c.state.Org.Locations
	for _, id := range t.APs() {
		l, err := s.conds.Latest(id)
		if err != nil {
			return nil, err
		}
		if l.Seen != nil {
			n, _ := t.Node(id)
			ours[l.Seen.Source] = foundAP{AP: string(id), Name: n.Name}
		}
	}
	out := []foundAP{}
	for _, f := range found {
		o := ours[f.Address]
		o.Found = f
		out = append(out, o)
	}
	return out, nil
}

// addTarget is the AP a request names, and how to sign in to it.
type addTarget struct {
	Address  string `json:"address"`
	HostKey  string `json:"host_key"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// target is it as onboard takes it: root unless another user is named.
func (a addTarget) target() (onboard.Target, error) {
	addr, err := onboard.Address(a.Address)
	if err != nil {
		return onboard.Target{}, badRequest("%v", err)
	}
	if a.HostKey == "" {
		return onboard.Target{}, badRequest("host_key: the key the AP was found with")
	}
	if a.User == "" {
		a.User = "root"
	}
	if len(a.User) > 64 || len(a.Password) > 256 {
		return onboard.Target{}, badRequest("that user or password is too long")
	}
	return onboard.Target{Addr: addr, User: a.User, Password: a.Password, HostKey: a.HostKey}, nil
}

// Whether a build's packages are to be had.
const (
	packagesOwn     = "openwrt" // OpenWrt's own feeds fit it
	packagesHere    = "yes"     // its build's are published, or here
	packagesNone    = "no"      // they are not: it needs another build first
	packagesUnknown = "unknown" // it could not be asked
)

// packagesFor says which of them an AP's build is.
func (s *Server) packagesFor(ctx context.Context, ap onboard.AP) string {
	if ap.Build == "" {
		return packagesOwn
	}
	if s.builds == nil || ap.Kernel == "" {
		return packagesUnknown
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	switch ok, err := s.builds.Offers(ctx, ap.Kernel, ap.Build); {
	case err != nil:
		return packagesUnknown
	case ok:
		return packagesHere
	}
	return packagesNone
}

// countryPath is the country an AP's radios keep the rules of.
const countryPath hierarchy.Path = "system.country"

// addLook signs in to an AP and says what it is: POST /v1/add/look
// {address, host_key, user, password}. {ap, packages, updates, no_country,
// ready, why}, updates the release it would be brought to first, by site;
// no_country the sites that have no country, for which one is asked (0487).
func (s *Server) addLook(w http.ResponseWriter, r *http.Request, c call) error {
	if err := s.mayAdd(c); err != nil {
		return err
	}
	var body addTarget
	if err := readJSON(r, &body); err != nil {
		return err
	}
	t, err := body.target()
	if err != nil {
		return err
	}
	ap, err := onboard.Look(r.Context(), t)
	slog.Info("signed in to an AP to look at it", "address", t.Addr, "by", c.actor, "ok", err == nil)
	if err != nil {
		return &apiError{http.StatusBadGateway, err.Error()}
	}
	packages, why := packagesOwn, ap.Stop
	if why == "" {
		packages = s.packagesFor(r.Context(), ap)
		here := s.managerURL(r)
		switch {
		case ap.Enrolled && ap.Manager == here:
			why = "it has joined this manager already"
		case ap.Enrolled && ap.Manager != "":
			why = "it has joined another manager, " + ap.Manager + ": take it off that one first, with aeolus-setup remove on the AP"
		}
	}
	// What it is to run first, by site; where its build has no packages
	// and nothing takes its place, it cannot be adopted.
	updates := map[hierarchy.NodeID]string{}
	noCountry := []hierarchy.NodeID{}
	if why == "" {
		var none error
		t := c.state.Org.Locations
		sites := 0
		for _, n := range append([]hierarchy.NodeID{t.Root()}, t.Descendants(t.Root())...) {
			if x, _ := t.Node(n); x.Kind == hierarchy.KindAP || t.InIsolated(n) {
				continue
			}
			if _, set := t.Resolve(n, countryPath); !set {
				noCountry = append(noCountry, n)
			}
			switch u, err := s.updateFor(r.Context(), c.state, n, ap, packages); {
			case err != nil:
				none = err
			default:
				sites++
				if u != nil {
					updates[n] = u.release
				}
			}
		}
		if sites == 0 && none != nil {
			why = none.Error()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ap": ap, "packages": packages, "updates": updates, "no_country": noCountry, "ready": why == "", "why": why})
	return nil
}

// addJoin has an AP join: POST /v1/add/join {address, host_key, user,
// password, uplink, site, name, country}, uplink its port's name where it
// could not tell, name what to call it, where not as its hostname (0476),
// country what to set for the site where it has none (0487).
// It answers at once; GET /v1/add says how it goes. Once joined, the AP is
// moved into site, in the name of who asked; with none, it waits in New APs,
// as any that enrolls does (0033).
func (s *Server) addJoin(w http.ResponseWriter, r *http.Request, c call) error {
	if err := s.mayAdd(c); err != nil {
		return err
	}
	var body struct {
		addTarget
		Uplink string `json:"uplink"`
		Site   string `json:"site"`
		Name   string `json:"name"`
		// Country is set on the site where it has none (0487).
		Country string `json:"country"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	t, err := body.target()
	if err != nil {
		return err
	}
	if site := hierarchy.NodeID(body.Site); site != "" {
		tree := c.state.Org.Locations
		n, ok := tree.Node(site)
		if !ok || n.Kind == hierarchy.KindAP || tree.InIsolated(site) {
			return badRequest("site: %q is not a site", body.Site)
		}
		if !may(c, change.Locations, tree, site, access.APs) {
			return &apiError{http.StatusForbidden, "adopting an AP into that site needs the aps right there"}
		}
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name != "" {
		// Told now, not after minutes of joining.
		if body.Site == "" {
			return badRequest("name: an AP is named as it is adopted into a site")
		}
		if err := change.NameFree(c.state.Org.Locations, "", body.Name); err != nil {
			return err
		}
	}
	var country json.RawMessage
	if body.Country != "" {
		if body.Site == "" {
			return badRequest("country: it is set for the site an AP is adopted into")
		}
		if !may(c, change.Locations, c.state.Org.Locations, hierarchy.NodeID(body.Site), access.Configure) {
			return &apiError{http.StatusForbidden, "setting that site's country needs the configure right there"}
		}
		raw, err := json.Marshal(body.Country)
		if err != nil {
			return err
		}
		if country, err = s.schema.Prepare(countryPath, raw, s.box); err != nil {
			return err
		}
	}
	fp := s.fingerprint()
	if fp == "" || !hostRE.MatchString(r.Host) {
		return &apiError{http.StatusConflict, "this manager has no certificate, or no address, to give an AP"}
	}
	url := s.managerURL(r)
	script := bytes.ReplaceAll(s.install.Script, []byte(ManagerPlaceholder), []byte(url))
	script = bytes.ReplaceAll(script, []byte(NowPlaceholder), strconv.AppendInt(nil, time.Now().Unix(), 10))
	if err := s.adds.begin(t.Addr, string(c.actor), body.Site); err != nil {
		return err
	}
	slog.Info("adding an AP", "address", t.Addr, "by", c.actor)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), addLimit)
		defer cancel()
		err := s.addRun(ctx, t, onboard.Manager{URL: url, Fingerprint: fp, Script: script}, body.Uplink, c.actor, hierarchy.NodeID(body.Site), body.Name, country)
		s.adds.end(t.Addr, err)
		slog.Info("adding an AP is over", "address", t.Addr, "err", err)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"address": onboard.HostPort(t.Addr)})
	return nil
}

// addRun brings the AP to the firmware its site names, joins it and adopts it
// into site, if one is named, as name, if it has one, with country set there
// if it has none. What the page was told is asked again here.
func (s *Server) addRun(ctx context.Context, t onboard.Target, m onboard.Manager, uplink string, actor access.AccountID, site hierarchy.NodeID, name string, country json.RawMessage) error {
	at := t.Addr // what the page knows it by, wherever it comes back
	ap, err := onboard.Look(ctx, t)
	if err != nil {
		return err
	}
	if ap.Stop == "" && !ap.Enrolled {
		u, err := s.updateFor(ctx, s.log.Snapshot(), site, ap, s.packagesFor(ctx, ap))
		if err != nil {
			return err
		}
		if u != nil {
			if ap, err = s.addUpdate(ctx, &t, u, string(actor)); err != nil {
				return err
			}
		}
	}
	log := ""
	if err := onboard.Join(ctx, &t, m, uplink, func(step, l string) { log = l; s.adds.say(at, step, l) }); err != nil {
		return err
	}
	if t.Addr != at {
		slog.Info("the AP came back at another address", "address", at, "now", t.Addr)
	}
	return s.adoptAdded(at, ap.MACs, actor, site, name, country, log)
}

// adoptAdded moves the AP that has just joined, known by one of macs, into
// site in actor's name, and calls it name, if that is not empty; with no
// site, it stays in New APs. A country, if given, is set on a site that has
// none, before the AP goes there: so its first config has it (0487).
func (s *Server) adoptAdded(addr netip.AddrPort, macs []string, actor access.AccountID, site hierarchy.NodeID, name string, country json.RawMessage, log string) error {
	state := s.log.Snapshot()
	for _, mac := range macs {
		id := knownAs(state, mac)
		if _, ok := state.Org.Locations.Node(id); !ok {
			continue
		}
		s.adds.is(addr, id)
		switch {
		case !state.Org.Locations.InIsolated(id):
			return errors.New("it has joined, and is an AP adopted before: let it back in on its own page")
		case site == "":
			return nil
		}
		s.adds.say(addr, "adopting", log)
		if _, set := state.Org.Locations.Resolve(site, countryPath); !set && len(country) > 0 {
			if _, err := s.log.Commit(string(actor), "", change.Op{Kind: change.Set, Tree: change.Locations, Node: site, Path: countryPath, Value: country}); err != nil {
				return fmt.Errorf("it has joined, and waits in New APs: the site's country could not be set: %w", err)
			}
		}
		// The change log judges the move as it does one made on a page:
		// the person's rights as they are now, and the site as it is.
		if _, err := s.log.Commit(string(actor), "", change.Op{Kind: change.Move, Tree: change.Locations, Node: id, Parent: site}); err != nil {
			return fmt.Errorf("it has joined, and waits in New APs: it could not be adopted: %w", err)
		}
		// Named once it is in its site, where the person may name it. Its
		// hostname stays as it is (0476), so this changes no config.
		if n, _ := s.log.Snapshot().Org.Locations.Node(id); name != "" && name != n.Name {
			if _, err := s.log.Commit(string(actor), "", change.Op{Kind: change.Rename, Tree: change.Locations, Node: id, Name: name}); err != nil {
				return fmt.Errorf("it is adopted, but could not be named %q: %w", name, err)
			}
		}
		NewKinds(s.log)
		return nil
	}
	return errors.New("it says it has joined, but it is not among this manager's APs")
}

// addList is what the last search found, the joins under way and those of
// the last hour: GET /v1/add. {searched, networks, found, adding}, searched
// when that was, null before the first.
func (s *Server) addList(w http.ResponseWriter, _ *http.Request, c call) error {
	if err := s.mayAdd(c); err != nil {
		return err
	}
	b := &s.adds
	b.mu.Lock()
	nets, at := append([]netip.Prefix{}, b.nets...), b.at
	last, says := b.withHeard(time.Now())
	b.mu.Unlock()
	found, err := s.named(c, last)
	if err != nil {
		return err
	}
	for i := range found {
		found[i].Says = says[found[i].Address]
	}
	out := map[string]any{"searched": nil, "networks": nets, "found": found, "adding": b.all()}
	if !at.IsZero() {
		out["searched"] = at
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
