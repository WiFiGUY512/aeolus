package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
)

// SwitchLogin is how the manager signs in to a switch it reads (0440): by
// Arista's eAPI, with a user and password, or by SNMP, v2c with a community
// or v3 with a user and its auth and privacy. Made once in the Library and
// picked for each switch. Its secrets are sealed, each under SealPath.
type SwitchLogin struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Way  string `json:"way"`
	// eAPI, and SNMP v3's user.
	User     string          `json:"user,omitempty"`
	Password json.RawMessage `json:"password,omitempty"`
	// SNMP.
	Version         string          `json:"version,omitempty"`
	Community       json.RawMessage `json:"community,omitempty"`
	Auth            string          `json:"auth,omitempty"`
	AuthPassword    json.RawMessage `json:"auth_password,omitempty"`
	Privacy         string          `json:"privacy,omitempty"`
	PrivacyPassword json.RawMessage `json:"privacy_password,omitempty"`
	Port            int             `json:"port,omitempty"`
}

// The ways a switch is read, and SNMP's versions, auth and privacy.
const (
	WayEAPI = "eapi"
	WaySNMP = "snmp"
)

var (
	SNMPVersions = []string{"2c", "3"}
	SNMPAuths    = []string{"none", "md5", "sha", "sha224", "sha256", "sha384", "sha512"}
	SNMPPrivacy  = []string{"none", "des", "aes", "aes192", "aes256"}
)

// LoginSecrets are a login's sealed fields, by their JSON names.
var LoginSecrets = []string{"password", "community", "auth_password", "privacy_password"}

var (
	ErrNoLogin  = errors.New("no such switch login in the library")
	ErrBadLogin = errors.New("switch login")
	// A login's ID is one segment of a field path, system.switches.by.<id>:
	// no dot.
	loginID   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	loginUser = regexp.MustCompile(`^[A-Za-z0-9._@-]{1,64}$`)
)

// LoginSealPath is the path a login's secret is sealed under: it opens
// under no other, so a sealed value is not moved to another login or field.
func LoginSealPath(id, field string) string { return "switch_logins." + id + "." + field }

// Secret is a login's sealed value of field, by its JSON name.
func (k *SwitchLogin) Secret(field string) json.RawMessage {
	switch field {
	case "password":
		return k.Password
	case "community":
		return k.Community
	case "auth_password":
		return k.AuthPassword
	case "privacy_password":
		return k.PrivacyPassword
	}
	return nil
}

// SetSecret sets a login's sealed value of field.
func (k *SwitchLogin) SetSecret(field string, v json.RawMessage) {
	switch field {
	case "password":
		k.Password = v
	case "community":
		k.Community = v
	case "auth_password":
		k.AuthPassword = v
	case "privacy_password":
		k.PrivacyPassword = v
	}
}

// Needs is the secrets a login of its way, version, auth and privacy must
// have, by their JSON names.
func (k *SwitchLogin) Needs() []string {
	switch {
	case k.Way == WayEAPI:
		return []string{"password"}
	case k.Version == "2c":
		return []string{"community"}
	}
	var out []string
	if k.Auth != "" && k.Auth != "none" {
		out = append(out, "auth_password")
	}
	if k.Privacy != "" && k.Privacy != "none" {
		out = append(out, "privacy_password")
	}
	return out
}

// Check says what is wrong with a login, its secrets aside: whether each
// it Needs is there is the caller's to say, once those kept are merged.
func (k *SwitchLogin) Check() error {
	bad := func(f string, a ...any) error { return fmt.Errorf("%w: %s", ErrBadLogin, fmt.Sprintf(f, a...)) }
	switch {
	case !loginID.MatchString(k.ID):
		return bad("an ID is lower-case letters, digits and dashes, up to 32, not %q", k.ID)
	case k.Name == "" || len(k.Name) > 64:
		return bad("a name is 1 to 64 characters")
	case k.Port < 0 || k.Port > 65535:
		return bad("a port is 1 to 65535")
	}
	switch k.Way {
	case WayEAPI:
		if !loginUser.MatchString(k.User) {
			return bad("eAPI needs a user: letters, digits and . _ @ -, up to 64")
		}
		if k.Version != "" || k.Auth != "" || k.Privacy != "" {
			return bad("eAPI takes a user and a password, no SNMP version, auth or privacy")
		}
	case WaySNMP:
		switch k.Version {
		case "2c":
			if k.User != "" || k.Auth != "" || k.Privacy != "" {
				return bad("SNMP v2c takes a community alone")
			}
		case "3":
			if !loginUser.MatchString(k.User) {
				return bad("SNMP v3 needs a user: letters, digits and . _ @ -, up to 64")
			}
			if k.Auth == "" {
				k.Auth = "none"
			}
			if k.Privacy == "" {
				k.Privacy = "none"
			}
			if !slices.Contains(SNMPAuths, k.Auth) {
				return bad("auth is one of %v", SNMPAuths)
			}
			if !slices.Contains(SNMPPrivacy, k.Privacy) {
				return bad("privacy is one of %v", SNMPPrivacy)
			}
			if k.Auth == "none" && k.Privacy != "none" {
				return bad("privacy needs auth")
			}
		default:
			return bad("SNMP's version is 2c or 3")
		}
	default:
		return bad("a switch is read by eapi or snmp, not %q", k.Way)
	}
	return nil
}

// copyLogin is a copy of a login that shares nothing with it.
func copyLogin(k *SwitchLogin) *SwitchLogin {
	cp := *k
	for _, f := range LoginSecrets {
		if v := k.Secret(f); v != nil {
			cp.SetSecret(f, append(json.RawMessage(nil), v...))
		}
	}
	return &cp
}

// Login returns a copy of a switch login.
func (l *Library) Login(id string) (SwitchLogin, bool) {
	k, ok := l.logins[id]
	if !ok {
		return SwitchLogin{}, false
	}
	return *copyLogin(k), true
}

// Logins returns copies of every switch login, by name, then ID.
func (l *Library) Logins() []SwitchLogin {
	out := make([]SwitchLogin, 0, len(l.logins))
	for _, k := range l.logins {
		out = append(out, *copyLogin(k))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// SetLogin makes a switch login or replaces one: it returns the one before,
// if any. The caller has checked it and merged what it keeps.
func (l *Library) SetLogin(k SwitchLogin) *SwitchLogin {
	prev, existed := l.logins[k.ID]
	l.logins[k.ID] = copyLogin(&k)
	if !existed {
		return nil
	}
	return copyLogin(prev)
}

// RemoveLogin takes a switch login away. The caller checks no switch is
// read with it.
func (l *Library) RemoveLogin(id string) error {
	if _, ok := l.logins[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNoLogin, id)
	}
	delete(l.logins, id)
	return nil
}
