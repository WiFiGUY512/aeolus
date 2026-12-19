package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/api"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/changelog"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/dhcpwatch"
	"github.com/WiFiGUY512/aeolus/internal/firmware"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
	"github.com/WiFiGUY512/aeolus/internal/schema"
	"github.com/WiFiGUY512/aeolus/internal/secret"
	"github.com/WiFiGUY512/aeolus/internal/sessions"
)

// clock is the manager's time, which the seeding can turn back: to make a
// change weeks ago, or a day of usage five minutes at a time.
type clock struct {
	mu   sync.Mutex
	back time.Duration
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(-c.back)
}

// at turns the clock back by d; 0 is now.
func (c *clock) at(d time.Duration) {
	c.mu.Lock()
	c.back = d
	c.mu.Unlock()
}

// manager is a real manager run in this process over a folder of its own:
// its API is a handler, asked with no network between.
type manager struct {
	h       http.Handler
	routes  []string // the API's routes, as it registered them
	token   string   // the demo account's own API token
	account string
	conds   *conditions.Store
	clock   *clock
	closers []io.Closer
}

// openManager makes a new manager in dir, with an Org of the given node and
// name, owned by account.
func openManager(dir, org, name, account, version string) (*manager, error) {
	m := &manager{account: account, clock: &clock{}}
	sch, err := schema.V1()
	if err != nil {
		return nil, err
	}
	box, err := secret.LoadOrCreate(filepath.Join(dir, "secret.key"))
	if err != nil {
		return nil, err
	}
	log, err := changelog.Open(filepath.Join(dir, "aeolus.db"), changelog.Options{Now: m.clock.now, Check: api.Check(sch)})
	if err != nil {
		return nil, err
	}
	m.closers = append(m.closers, log)
	if m.conds, err = conditions.Open(filepath.Join(dir, "conditions.db"), m.clock.now); err != nil {
		m.close()
		return nil, err
	}
	m.closers = append(m.closers, m.conds)
	plain, id, hash, err := access.NewToken()
	if err != nil {
		m.close()
		return nil, err
	}
	m.token = plain
	m.clock.at(22 * 24 * time.Hour)
	for _, c := range []struct {
		actor string
		op    change.Op
	}{
		{account, change.Op{Kind: change.CreateOrg, Node: hierarchy.NodeID(org), Name: name, Account: access.AccountID(account)}},
		{change.SystemActor, change.Op{Kind: change.AddBuiltins, Builtins: change.BuiltinsNow}},
		{account, change.Op{Kind: change.IssueToken, Account: access.AccountID(account), TokenID: id, TokenHash: hash}},
	} {
		if _, err := log.Commit(c.actor, "", c.op); err != nil {
			m.close()
			return nil, err
		}
	}
	m.clock.at(0)
	watch, err := dhcpwatch.Open(m.conds, m.clock.now)
	if err != nil {
		m.close()
		return nil, err
	}
	signs, err := sessions.Open(filepath.Join(dir, "sessions.db"), nil)
	if err != nil {
		m.close()
		return nil, err
	}
	m.closers = append(m.closers, signs)
	fw, err := firmware.Open(filepath.Join(dir, "firmware"))
	if err != nil {
		m.close()
		return nil, err
	}
	crt, key := filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
	if err := managercert.Make(crt, key, []string{"aeolus.example.com"}, nil, time.Now()); err != nil {
		m.close()
		return nil, err
	}
	book, err := managercert.Open(crt, key)
	if err != nil {
		m.close()
		return nil, err
	}
	server := api.New(log, sch, box, m.conds).WithWatch(watch).WithSessions(signs).WithCerts(book).WithFirmware(fw).
		WithBackups(api.Backups{Dir: filepath.Join(dir, "backups"), Key: filepath.Join(dir, "secret.key")}).
		WithVersion(version)
	m.h = server.Handler()
	// Read the route declarations at build time. The deployed manager needs
	// no demo routes, instrumentation or permission to read source files.
	declarations, err := os.ReadFile(checkoutPath("internal/api/api.go"))
	if err != nil {
		m.close()
		return nil, err
	}
	pattern := regexp.MustCompile(`(?m)^\s*mux\.Handle(?:Func)?\("(GET [^"]+)"`)
	for _, match := range pattern.FindAllSubmatch(declarations, -1) {
		m.routes = append(m.routes, string(match[1]))
	}
	if len(m.routes) == 0 {
		m.close()
		return nil, fmt.Errorf("no GET routes in internal/api/api.go")
	}
	return m, nil
}

func (m *manager) close() {
	for i := len(m.closers) - 1; i >= 0; i-- {
		m.closers[i].Close()
	}
	m.closers = nil
}

// answer is what the manager answered one request: its status and body.
type answer struct {
	status int
	body   []byte
	ctype  string
}

// ask sends the manager one request, with a token where one is given, and
// gives its answer. A request still unanswered after a few seconds is
// given up: the routes held open are not the recorder's.
func (m *manager) ask(method, target, token string, body any) answer {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return answer{status: 0, body: []byte(err.Error())}
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, target, rd)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	m.h.ServeHTTP(rec, req)
	return answer{status: rec.Code, body: rec.Body.Bytes(), ctype: rec.Header().Get("Content-Type")}
}

// seeder makes calls in order and keeps the first that failed: the seeding
// reads as a list of what is done, and is checked once at its end.
type seeder struct {
	m   *manager
	err error
}

// call asks the manager and gives its answer as JSON; after a failure it
// does nothing.
func (s *seeder) call(method, path, token string, body any) map[string]any {
	if s.err != nil {
		return map[string]any{}
	}
	a := s.m.ask(method, path, token, body)
	out := map[string]any{}
	if len(a.body) > 0 {
		_ = json.Unmarshal(a.body, &out)
	}
	if a.status >= 300 {
		s.err = fmt.Errorf("%s %s: %d %s", method, path, a.status, bytes.TrimSpace(a.body))
	}
	return out
}

// change commits one change as the demo's account, with its reason.
func (s *seeder) change(reason string, op map[string]any) {
	s.call("POST", "/v1/changes", s.m.token, map[string]any{"op": op, "reason": reason})
}

// must keeps err where it is the first.
func (s *seeder) must(err error) {
	if s.err == nil && err != nil {
		s.err = err
	}
}
