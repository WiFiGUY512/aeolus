package library

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

// A switch login is checked for its way: eAPI with a user, SNMP v2c alone,
// SNMP v3 with a user and auth before privacy; each needs the secrets its
// way uses (0440).
func TestSwitchLoginCheck(t *testing.T) {
	for _, c := range []struct {
		k     SwitchLogin
		ok    bool
		needs []string
	}{
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WayEAPI, User: "aeolus"}, true, []string{"password"}},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WayEAPI}, false, nil},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WayEAPI, User: "aeolus", Version: "2c"}, false, nil},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WaySNMP, Version: "2c"}, true, []string{"community"}},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WaySNMP, Version: "2c", User: "x"}, false, nil},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WaySNMP, Version: "3", User: "ro"}, true, nil},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WaySNMP, Version: "3", User: "ro", Auth: "sha256", Privacy: "aes"}, true, []string{"auth_password", "privacy_password"}},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WaySNMP, Version: "3", User: "ro", Privacy: "aes"}, false, nil},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WaySNMP, Version: "3", User: "ro", Auth: "crc"}, false, nil},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WaySNMP, Version: "1"}, false, nil},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: "ssh", User: "x"}, false, nil},
		{SwitchLogin{ID: "Lab.1", Name: "Lab", Way: WayEAPI, User: "x"}, false, nil},
		{SwitchLogin{ID: "lab", Name: "", Way: WayEAPI, User: "x"}, false, nil},
		{SwitchLogin{ID: "lab", Name: "Lab", Way: WayEAPI, User: "x", Port: 70000}, false, nil},
	} {
		err := c.k.Check()
		if (err == nil) != c.ok || err != nil && !errors.Is(err, ErrBadLogin) {
			t.Errorf("%+v: %v", c.k, err)
			continue
		}
		if c.ok && !slices.Equal(c.k.Needs(), c.needs) {
			t.Errorf("%+v needs %v", c.k, c.k.Needs())
		}
	}
}

// What the Library gives is a copy: changing it changes no login, nor does
// a clone's change the Library it came from.
func TestSwitchLoginCopies(t *testing.T) {
	l := New()
	l.SetLogin(SwitchLogin{ID: "lab", Name: "Lab", Way: WayEAPI, User: "aeolus", Password: json.RawMessage(`{"$sealed":"AA"}`)})
	k, _ := l.Login("lab")
	k.Password[2] = 'X'
	c := l.Clone()
	c.SetLogin(SwitchLogin{ID: "lab", Name: "Other", Way: WayEAPI, User: "x"})
	if k2, _ := l.Login("lab"); string(k2.Password) != `{"$sealed":"AA"}` || k2.Name != "Lab" {
		t.Fatalf("changed: %+v", k2)
	}
	if err := c.RemoveLogin("lab"); err != nil || len(l.Logins()) != 1 || len(c.Logins()) != 0 {
		t.Fatalf("remove: %v %d %d", err, len(l.Logins()), len(c.Logins()))
	}
	if err := c.RemoveLogin("lab"); !errors.Is(err, ErrNoLogin) {
		t.Fatalf("removed twice: %v", err)
	}
}
