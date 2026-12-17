package change

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/library"
	"github.com/WiFiGUY512/aeolus/internal/secret"
)

// SwitchesByPrefix is where a site names switches read with a login of
// their own (0440): system.switches.by.<login> is the list of their
// addresses. SwitchesLogin is the login the rest of its switches, those of
// system.switches.addresses, are read with, site-wide.
const (
	SwitchesByPrefix = "system.switches.by."
	SwitchesLogin    = hierarchy.Path("system.switches.login")
)

// loginNamed is the login a field of a site names, by its path and value:
// system.switches.login's value, or system.switches.by.<login>'s key; false
// of any other field.
func loginNamed(p hierarchy.Path, v hierarchy.Value) (string, bool) {
	if p == SwitchesLogin {
		id, ok := v.(string)
		return id, ok
	}
	return SwitchLoginOf(p)
}

// SwitchLoginOf is the login a system.switches.by.<login> path names; false
// of any other path.
func SwitchLoginOf(p hierarchy.Path) (string, bool) {
	id, ok := strings.CutPrefix(string(p), SwitchesByPrefix)
	return id, ok && id != "" && !strings.Contains(id, ".")
}

// LoginPickError is a switch named for a login the Library has not.
type LoginPickError struct {
	Node  hierarchy.NodeID
	Login string
}

func (e *LoginPickError) Error() string {
	return fmt.Sprintf("%s reads switches with login %s, which the Library has not", e.Node, e.Login)
}

// Is makes it ErrNoLogin.
func (e *LoginPickError) Is(target error) bool { return target == library.ErrNoLogin }

// applySwitchLogin makes a change of the Library's switch logins (0440): one
// set, made or replaced, as its definition in Value says, each secret not
// given kept from the one before; or one no switch is read with taken away.
func applySwitchLogin(s *State, op Op) (Effect, error) {
	lib := s.Library
	switch op.Kind {
	case SetSwitchLogin:
		var k library.SwitchLogin
		dec := json.NewDecoder(bytes.NewReader(op.Value))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&k); err != nil {
			return Effect{}, fmt.Errorf("%w: %v", library.ErrBadLogin, err)
		}
		if k.ID != "" && k.ID != op.Login {
			return Effect{}, fmt.Errorf("%w: its ID is the change's, %s, not %s", library.ErrBadLogin, op.Login, k.ID)
		}
		k.ID = op.Login
		if err := k.Check(); err != nil {
			return Effect{}, err
		}
		prev, exists := lib.Login(op.Login)
		needs := k.Needs()
		for _, f := range library.LoginSecrets {
			v := k.Secret(f)
			switch {
			case !slices.Contains(needs, f):
				// What its way does not use is not kept.
				k.SetSecret(f, nil)
				continue
			case len(v) == 0 && exists:
				v = prev.Secret(f) // one not given is kept
				k.SetSecret(f, v)
			}
			if len(v) == 0 {
				return Effect{}, fmt.Errorf("%w: %s needs its %s", library.ErrBadLogin, describeWay(k), strings.ReplaceAll(f, "_", " "))
			}
			var sealed any
			if json.Unmarshal(v, &sealed) != nil || !secret.IsSealed(sealed) {
				return Effect{}, fmt.Errorf("%w: a switch login's %s", ErrPlainSecret, f)
			}
		}
		lib.SetLogin(k)
		eff := Effect{After: LoginView(k)}
		if exists {
			eff.Before = LoginView(prev)
		}
		return eff, nil
	case RemoveSwitchLogin:
		k, ok := lib.Login(op.Login)
		if !ok {
			return Effect{}, fmt.Errorf("%w: %s", library.ErrNoLogin, op.Login)
		}
		if by := loginUsers(s, op.Login); len(by) > 0 {
			return Effect{}, &InUseError{What: "switch login " + k.Name, By: by}
		}
		return Effect{Before: LoginView(k)}, lib.RemoveLogin(op.Login)
	}
	return Effect{}, fmt.Errorf("%w: %q", ErrUnknownKind, op.Kind)
}

// describeWay says how a login reads, in a few words.
func describeWay(k library.SwitchLogin) string {
	if k.Way == library.WayEAPI {
		return "eAPI"
	}
	return "SNMP v" + k.Version
}

// LoginView is a login for an effect or a reader: everything but its
// secrets, which stay sealed in the change itself; each it has is said to
// be set.
func LoginView(k library.SwitchLogin) map[string]any {
	out := map[string]any{"name": k.Name, "way": k.Way}
	for f, v := range map[string]string{"user": k.User, "version": k.Version, "auth": k.Auth, "privacy": k.Privacy} {
		if v != "" {
			out[f] = v
		}
	}
	if k.Port != 0 {
		out["port"] = k.Port
	}
	for _, f := range library.LoginSecrets {
		if len(k.Secret(f)) > 0 {
			out[f] = map[string]any{"sealed": true}
		}
	}
	return out
}

// loginUsers are the sites whose switches are read with a login, each by
// its name and the switches it names for it, or as its site's login.
func loginUsers(s *State, id string) []string {
	var by []string
	t := s.Org.Locations
	s.Org.Locations.EachSet(func(n hierarchy.NodeID, p hierarchy.Path, v hierarchy.Value) {
		l, ok := loginNamed(p, v)
		if !ok || l != id {
			return
		}
		name := string(n)
		if node, ok := t.Node(n); ok && node.Name != "" {
			name = node.Name
		}
		if p == SwitchesLogin {
			by = append(by, name+" (its switches' login)")
			return
		}
		var addrs []string
		if list, ok := v.([]any); ok {
			for _, a := range list {
				addrs = append(addrs, fmt.Sprint(a))
			}
		}
		by = append(by, fmt.Sprintf("%s (%s)", name, strings.Join(addrs, ", ")))
	})
	sort.Strings(by)
	return by
}

// checkSwitchLogins refuses a state where a site names a login the Library
// has not, for its switches or for one of them (0440).
func checkSwitchLogins(s *State) error {
	var errs []error
	s.Org.Locations.EachSet(func(n hierarchy.NodeID, p hierarchy.Path, v hierarchy.Value) {
		if id, ok := loginNamed(p, v); ok {
			if _, ok := s.Library.Login(id); !ok {
				errs = append(errs, &LoginPickError{Node: n, Login: id})
			}
		}
	})
	if len(errs) == 0 {
		return nil
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
	return errs[0]
}
