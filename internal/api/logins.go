package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/library"
)

// loginSecretText is what a switch login's secret may hold: no control
// character, as the switches' own fields.
var loginSecretText = regexp.MustCompile(`^[^\x00-\x1f\x7f]+$`)

// prepareSwitchLogin readies a set-switch-login (0440): a new login gets an
// ID from its name where it has none, and each secret given in plain text
// is checked and sealed under that login and field alone. A secret left out
// or empty is kept from the login before, as a password field left empty
// is; one sent sealed is refused, so a sealed value is never moved from
// elsewhere.
func (s *Server) prepareSwitchLogin(state *change.State, op change.Op) (change.Op, error) {
	var def map[string]json.RawMessage
	if err := json.Unmarshal(op.Value, &def); err != nil || def == nil {
		return op, badRequest("switch login: its definition is an object: %v", err)
	}
	if op.Login == "" {
		var name string
		_ = json.Unmarshal(def["name"], &name)
		op.Login = loginIDFor(state, name)
	}
	delete(def, "id")
	for _, f := range library.LoginSecrets {
		raw, ok := def[f]
		if !ok {
			continue
		}
		var plain *string
		if err := json.Unmarshal(raw, &plain); err != nil {
			return op, badRequest("switch login: its %s is text", strings.ReplaceAll(f, "_", " "))
		}
		if plain == nil || *plain == "" {
			delete(def, f)
			continue
		}
		if err := checkLoginSecret(f, *plain); err != nil {
			return op, err
		}
		sealed, err := s.box.Seal(library.LoginSealPath(op.Login, f), *plain)
		if err != nil {
			return op, err
		}
		if def[f], err = json.Marshal(sealed); err != nil {
			return op, err
		}
	}
	v, err := json.Marshal(def)
	op.Value = v
	return op, err
}

// checkLoginSecret says what is wrong with a secret given for a switch
// login: 1 to 128 characters with no control character; SNMP v3's auth and
// privacy passwords 8 at least, as SNMP v3's user security model asks.
func checkLoginSecret(field, v string) error {
	n := utf8.RuneCountInString(v)
	switch {
	case n > 128 || !loginSecretText.MatchString(v):
		return badRequest("switch login: its %s is 1 to 128 characters, with no control character", strings.ReplaceAll(field, "_", " "))
	case (field == "auth_password" || field == "privacy_password") && n < 8:
		return badRequest("switch login: SNMP v3's %s is 8 characters at least", strings.ReplaceAll(field, "_", " "))
	}
	return nil
}

// loginIDFor is an ID for a new login named name: its name in lower case,
// letters and digits with dashes between, kept to 32 and made unlike every
// login's there is.
func loginIDFor(state *change.State, name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	base := b.String()
	if len(base) > 28 {
		base = strings.TrimRight(base[:28], "-")
	}
	if base == "" {
		base = "login"
	}
	id := base
	for i := 2; ; i++ {
		if _, taken := state.Library.Login(id); !taken {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
}

// The fields a site set its switches' own login with before the Library
// had switch logins (0168).
var ownSwitchLogin = []hierarchy.Path{"system.switches.addresses", "system.switches.user", "system.switches.password"}

// MoveSwitchLogins moves each site's own switch user and password into the
// Library (0440), in the manager's own name, once the manager starts: a
// login made of them, or one already there with the same user and
// password, becomes the site's switch login, and its own user and password
// are let go. Its switches stay as they are, read as before; the password is
// sealed anew for the login, so no one types it again. A site with only
// some of the three set, which reads nothing, is left as it is.
func (s *Server) MoveSwitchLogins() {
	st := s.log.Snapshot()
	if st == nil {
		return
	}
	var nodes []hierarchy.NodeID
	st.Org.Locations.EachSet(func(n hierarchy.NodeID, p hierarchy.Path, _ hierarchy.Value) {
		if p == ownSwitchLogin[2] && !slices.Contains(nodes, n) {
			nodes = append(nodes, n)
		}
	})
	for _, n := range nodes {
		if err := s.moveSwitchLogin(n); err != nil {
			slog.Warn("switches: a site's own login was not moved to the Library", "site", n, "err", err)
		}
	}
}

// moveSwitchLogin moves one site's own switch login into the Library.
func (s *Server) moveSwitchLogin(n hierarchy.NodeID) error {
	st := s.log.Snapshot()
	t := st.Org.Locations
	var vals [3]hierarchy.Value
	for i, p := range ownSwitchLogin {
		v, ok := t.Own(n, p)
		if !ok {
			return nil
		}
		vals[i] = v
	}
	user, _ := vals[1].(string)
	plain, err := s.reveal("system.switches.password", vals[2])
	password, _ := plain.(string)
	if err != nil || user == "" || password == "" {
		return fmt.Errorf("its password does not open: %v", err)
	}
	reason := fmt.Sprintf("%s's switch login moved to the Library (0440)", nameOf(t, n))
	let := change.Op{Kind: change.Unset, Tree: change.Locations, Node: n, Paths: ownSwitchLogin[1:]}
	// A site with a login of the Library reads with it: its own user and
	// password are only let go.
	if _, ok := t.Own(n, change.SwitchesLogin); ok {
		_, err := s.log.Commit(change.SystemActor, reason, let)
		return err
	}
	// One already there that reads the same way is used.
	id := ""
	for _, k := range st.Library.Logins() {
		if h, ok := s.loginHow(st, k.ID); ok && h.way == library.WayEAPI && h.user == user && h.password == password && h.port == 0 {
			id = k.ID
			break
		}
	}
	if id == "" {
		id = loginIDFor(st, user)
		sealed, err := s.box.Seal(library.LoginSealPath(id, "password"), password)
		if err != nil {
			return err
		}
		def, err := json.Marshal(map[string]any{"name": user, "way": library.WayEAPI, "user": user, "password": sealed})
		if err != nil {
			return err
		}
		if _, err := s.log.Commit(change.SystemActor, reason, change.Op{Kind: change.SetSwitchLogin, Login: id, Value: def}); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(id)
	if err != nil {
		return err
	}
	_, err = s.log.Commit(change.SystemActor, reason, change.Op{Kind: change.Batch, Ops: []change.Op{
		{Kind: change.Set, Tree: change.Locations, Node: n, Values: map[hierarchy.Path]json.RawMessage{change.SwitchesLogin: raw}}, let,
	}})
	return err
}

// nameOf is a node's name, or its ID where it has none.
func nameOf(t *hierarchy.Tree, n hierarchy.NodeID) string {
	if node, ok := t.Node(n); ok && node.Name != "" {
		return node.Name
	}
	return string(n)
}
