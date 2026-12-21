package api

// The renewal of the manager's certificate (0375). Every AP pins the
// certificate, which is made for two years. Half a year before it ends the
// manager makes the next one; each AP is told of it on its poll, fetches
// it over the line the current one keeps, and says in its state report
// which it holds; a month before the end, once every AP that calls holds
// the next, the manager serves it. The one before is held by the APs until
// it ends, so that a manager put back from a backup made before the switch
// is still known to them.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
)

// CertsHeader tells an AP, on every answer to its poll, the certificates
// it is to hold: cur:<sha256>, and next: and prev: where there are such,
// each the SHA-256 of a certificate's DER in hex, with commas between.
const CertsHeader = "Aeolus-Certs"

// certCalls is how lately an AP must have called for the switch to wait
// for it: one gone longer is not waited for.
const certCalls = 30 * 24 * time.Hour

var certSum = regexp.MustCompile(`^[0-9a-f]{64}$`)

// WithCerts gives the server the manager's certificate, to renew (0375).
func (s *Server) WithCerts(b *managercert.Book) *Server {
	s.certs = b
	return s
}

// setCertsHeader says the certificates an AP is to hold.
func (s *Server) setCertsHeader(w http.ResponseWriter) {
	if s.certs == nil {
		return
	}
	said := []string{"cur:" + s.certs.Current().SHA256}
	if n := s.certs.Next(); n != nil {
		said = append(said, "next:"+n.SHA256)
	}
	if p := s.certs.Prev(time.Now()); p != nil {
		said = append(said, "prev:"+p.SHA256)
	}
	w.Header().Set(CertsHeader, strings.Join(said, ","))
}

// apCert hands an AP one of the certificates it is to hold, by its
// SHA-256: GET /v1/ap/cert/{sha256}, as PEM.
func (s *Server) apCert(w http.ResponseWriter, r *http.Request, _ apCall) error {
	if s.certs == nil {
		return errNotFound
	}
	want := r.PathValue("sha256")
	if !certSum.MatchString(want) {
		return errNotFound
	}
	for _, p := range []*managercert.Pair{s.certs.Current(), s.certs.Next(), s.certs.Prev(time.Now())} {
		if p != nil && p.SHA256 == want {
			w.Header().Set("Content-Type", "application/x-pem-file")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(p.PEM)
			return nil
		}
	}
	return errNotFound
}

// certsHeld is the certificates an AP's state report says it holds, or
// nil: an agent from before 0375 says none.
func certsHeld(report json.RawMessage) []string {
	var r struct {
		Certs []string `json:"manager_certs"`
	}
	if len(report) == 0 || json.Unmarshal(report, &r) != nil {
		return nil
	}
	return r.Certs
}

// certAP is an AP that does not hold a certificate, as it is listed.
type certAP struct {
	ID   hierarchy.NodeID `json:"id"`
	Name string           `json:"name"`
}

// certHolders says, of the APs that called in the last 30 days, how many
// there are, how many hold the certificate sum names, and which do not.
func (s *Server) certHolders(state *change.State, now time.Time, sum string) (aps, hold int, lacking []certAP) {
	t := state.Org.Locations
	name := namer(t)
	for _, id := range t.APs() {
		l, err := s.conds.Latest(id)
		if err != nil || l.Seen == nil || now.Sub(l.Seen.At) > certCalls {
			continue
		}
		aps++
		if l.State != nil && slices.Contains(certsHeld(l.State.Report), sum) {
			hold++
			continue
		}
		lacking = append(lacking, certAP{id, name(id)})
	}
	sort.Slice(lacking, func(i, j int) bool { return lacking[i].Name < lacking[j].Name })
	return aps, hold, lacking
}

// Certificates renews the manager's certificate by itself (0375), looking
// every interval until ctx ends: the next one made half a year before the
// current one ends, and served a month before, once every AP that calls
// holds it, or a week before, whoever does.
func (s *Server) Certificates(ctx context.Context, every time.Duration) {
	if s.certs == nil {
		return
	}
	nowAndEvery(ctx, every, func() {
		now := time.Now()
		cur, next := s.certs.Current(), s.certs.Next()
		held := false
		if next != nil {
			aps, hold, _ := s.certHolders(s.log.Snapshot(), now, next.SHA256)
			held = hold == aps
		}
		switch managercert.Due(now, cur.Leaf.NotAfter, next != nil, held) {
		case "renew":
			n, err := s.certs.Renew(now, s.advertisedHost())
			if err != nil {
				slog.Error("certificate: the next one was not made", "err", err)
				return
			}
			slog.Info("certificate: the next one is made, and the APs are given it", "sha256", n.Fingerprint(), "ends", n.Leaf.NotAfter.UTC().Format(time.RFC3339),
				"the current one ends", cur.Leaf.NotAfter.UTC().Format(time.RFC3339))
		case "switch":
			n, err := s.certs.Switch()
			if err != nil {
				slog.Error("certificate: the next one was not served", "err", err)
				return
			}
			slog.Info("certificate: the next one is served from now on", "sha256", n.Fingerprint(), "every AP held it", held)
		}
	})
}

// certSaid is a certificate as the page is told it; where the manager
// advertises an address, host, whether it covers it (0455).
func certSaid(p *managercert.Pair, host string) map[string]any {
	out := map[string]any{"sha256": p.SHA256, "fingerprint": p.Fingerprint(), "from": p.Leaf.NotBefore.UTC(), "ends": p.Leaf.NotAfter.UTC(),
		"names": p.Names(), "pem": string(p.PEM)}
	if host != "" {
		out["covers"] = p.Covers(host)
	}
	return out
}

// certView is the manager's certificate and the one after it, for an
// admin at the Org: GET /v1/system/certificate. current and, where there
// are such, next and previous, each {sha256, fingerprint, from, ends,
// names, pem}; renews, when the next one is made by itself; and with a
// next one, switches, when it is served at the soonest by itself, aps, how
// many APs called in the last 30 days, hold, how many of them hold it, and
// lacking, those that do not, each {id, name}. Where the manager advertises
// an address (0455), advertise, host:port, and each certificate's covers,
// whether it names it.
func (s *Server) certView(w http.ResponseWriter, _ *http.Request, c call) error {
	if !administers(c) || s.certs == nil {
		return errNotFound
	}
	now := time.Now()
	cur, host := s.certs.Current(), s.advertisedHost()
	out := map[string]any{"current": certSaid(cur, host), "renews": cur.Leaf.NotAfter.Add(-managercert.RenewBefore).UTC()}
	if host != "" {
		out["advertise"] = s.advertise
	}
	if n := s.certs.Next(); n != nil {
		aps, hold, lacking := s.certHolders(c.state, now, n.SHA256)
		if lacking == nil {
			lacking = []certAP{}
		}
		out["next"], out["aps"], out["hold"], out["lacking"] = certSaid(n, host), aps, hold, lacking
		out["switches"] = cur.Leaf.NotAfter.Add(-managercert.SwitchBefore).UTC()
		out["switches_whoever"] = cur.Leaf.NotAfter.Add(-managercert.LastBefore).UTC()
	}
	if p := s.certs.Prev(now); p != nil {
		out["previous"] = certSaid(p, host)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// certAsk has an admin at the Org renew the certificate by hand: POST
// /v1/system/certificate {action, force?}. renew makes the next one now,
// and the APs are given it. switch serves it now: refused while an AP that
// calls does not hold it, unless force, for that AP then no longer knows
// the manager. discard drops a next one not yet served. forget drops the
// one before, which the APs then let go of.
func (s *Server) certAsk(w http.ResponseWriter, r *http.Request, c call) error {
	if !administers(c) || s.certs == nil {
		return errNotFound
	}
	var b struct {
		Action string `json:"action"`
		Force  bool   `json:"force"`
	}
	if err := readJSON(r, &b); err != nil {
		return err
	}
	now := time.Now()
	var err error
	switch b.Action {
	case "renew":
		_, err = s.certs.Renew(now, s.advertisedHost())
	case "switch":
		n := s.certs.Next()
		if n == nil {
			err = managercert.ErrNoNext
			break
		}
		if _, _, lacking := s.certHolders(c.state, now, n.SHA256); len(lacking) > 0 && !b.Force {
			names := make([]string, 0, len(lacking))
			for _, a := range lacking {
				names = append(names, a.Name)
			}
			return &apiError{http.StatusConflict, "these APs do not hold the next certificate yet, and would no longer know the manager: " + strings.Join(names, ", ") + ". Wait for them, or switch with force"}
		}
		_, err = s.certs.Switch()
	case "discard":
		err = s.certs.Discard()
	case "forget":
		err = s.certs.Forget()
	default:
		return badRequest("action is renew, switch, discard or forget")
	}
	if errors.Is(err, managercert.ErrNext) || errors.Is(err, managercert.ErrNoNext) {
		return &apiError{http.StatusConflict, err.Error()}
	}
	if err != nil {
		return err
	}
	slog.Info("certificate: asked", "action", b.Action, "force", b.Force, "by", c.actor, "serving", s.certs.Current().Fingerprint())
	return s.certView(w, r, c)
}

// certAlerts is what needs attention about the manager's certificate
// (0375): the Org's.
func (s *Server) certAlerts(state *change.State, now time.Time) []alerts.Alert {
	if s.certs == nil {
		return nil
	}
	in := alerts.CertInput{Node: state.Org.Locations.Root(), Now: now, Ends: s.certs.Current().Leaf.NotAfter}
	if n := s.certs.Next(); n != nil {
		in.Next = true
		_, _, lacking := s.certHolders(state, now, n.SHA256)
		for _, a := range lacking {
			in.Lacking = append(in.Lacking, a.Name)
		}
	}
	return alerts.ForCert(in)
}
