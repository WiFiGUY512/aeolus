package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"sync"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
)

// Viewing (0464): a listener of the manager's on which everything that
// arrives is a viewer of the whole Org, and can be nothing more. It is for
// a place that shows the manager's pages inside its own and signs people
// in itself, which is Home Assistant's sidebar: there the pages are served
// from Home Assistant's origin, beside every other app's, so nothing a
// script could take there may be worth taking. No account is signed in to,
// no cookie or token is read or set, and nothing but a read is answered.
// What the viewer may read is what an account with the viewer role at the
// top of both trees may: the rights are the listener's, not a person's.

// Viewer is who a request on the viewing listener is. It is no account:
// the Org's accounts do not hold it, the change log never names it, and no
// account can be made with its ID, which no account's ID may look like.
const Viewer access.AccountID = "(viewing)"

// viewKey is the context key of a request that came in on the viewing
// listener. Only Viewing puts it there: no request carries it.
type viewKey struct{}

// viewing says a request came in on the viewing listener.
func viewing(r *http.Request) bool {
	on, _ := r.Context().Value(viewKey{}).(bool)
	return on
}

// viewClosed are the parts of the API the viewing listener does not have
// at all, whoever asks: what APs ask, a terminal, an invite's page and
// signing in.
var viewClosed = []string{"/v1/ap", "/v1/terminal", "/v1/register", "/v1/session"}

// viewOpen says whether the viewing listener answers a path: the page, its
// files, the manager's health and the API's reads but for viewClosed.
func viewOpen(p string) bool {
	if p == "/" || p == "/healthz" {
		return true
	}
	if strings.HasPrefix(p, "/ui/") {
		// A terminal is not a viewer's; its page is not served here.
		return p != "/ui/terminal.html" && p != "/ui/terminal.js"
	}
	if !strings.HasPrefix(p, "/v1/") {
		return false
	}
	for _, c := range viewClosed {
		if p == c || strings.HasPrefix(p, c+"/") {
			return false
		}
	}
	return true
}

// ParseViewingFrom reads who the viewing listener answers: addresses and
// prefixes, comma-separated. There is no default: a listener that asks
// nobody to sign in is told exactly who may call it.
func ParseViewingFrom(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("%q is not an address or a prefix", part)
		}
		out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
	}
	if len(out) == 0 {
		return nil, errors.New("the viewing listener is told which addresses it answers")
	}
	return out, nil
}

// Viewing is the viewing listener's handler over h, the pages and the
// API. It answers only a caller whose address is in from, only a read, and
// only what viewOpen has; what it lets through is the Viewer's.
func (s *Server) Viewing(h http.Handler, from []netip.Prefix) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !viewFrom(from, source(r)) {
			writeError(w, http.StatusForbidden, "this listener answers Home Assistant only")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "viewing only: open the manager's own pages to change anything")
			return
		}
		if !viewOpen(path.Clean("/" + r.URL.Path)) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), viewKey{}, true)))
	})
}

// viewFrom says whether an address, as source gives it, is one of from.
func viewFrom(from []netip.Prefix, addr string) bool {
	a, err := netip.ParseAddr(addr)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range from {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// viewCache keeps the state the Viewer sees for the snapshot it was made
// from: a new one is made only when the Org changes.
type viewCache struct {
	mu   sync.Mutex
	of   *change.State
	seen *change.State
}

// viewed is state as the Viewer sees it: the same Org, with the Viewer
// among its accounts as a viewer at the top of both trees. The copy is the
// request's alone; the Org's own accounts and its change log never hold
// the Viewer.
func (s *Server) viewed(state *change.State) (*change.State, error) {
	s.viewer.mu.Lock()
	defer s.viewer.mu.Unlock()
	if s.viewer.of == state && s.viewer.seen != nil {
		return s.viewer.seen, nil
	}
	acc := state.Access.Clone()
	if err := acc.AddAccount(Viewer, "Home Assistant"); err != nil {
		return nil, err
	}
	for _, g := range []access.Grant{
		{Account: Viewer, Tree: string(change.Locations), Node: state.Org.Locations.Root(), Role: access.Viewer},
		{Account: Viewer, Tree: string(change.Services), Node: state.Org.Services.Root(), Role: access.Viewer},
	} {
		if err := acc.Grant(g); err != nil {
			return nil, err
		}
	}
	seen := *state
	seen.Access = acc
	s.viewer.of, s.viewer.seen = state, &seen
	return &seen, nil
}

// viewingSays is what whoami adds for the Viewer: that the page is for
// viewing, and where the manager's own pages are, for the link that opens
// them, where the manager knows (0455).
func (s *Server) viewingSays() map[string]any {
	out := map[string]any{}
	if s.advertised() {
		out["manage"] = "https://" + s.advertise
	}
	return out
}
