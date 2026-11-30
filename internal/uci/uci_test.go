package uci

import (
	"reflect"
	"strings"
	"testing"
)

const export = `package wireless

config wifi-device 'radio0'
	option band '5g'
	option channel '36'
	option htmode 'VHT80'

config wifi-iface 'aeolus_sweet_5g'
	option device 'radio0'
	option ssid 'Pat'\''s "Wi-Fi"'
	option key "a\"b"
	list network 'aeolus_sweet'
	list network 'lan'

config wifi-iface
	option ssid 'OpenWrt'   # a comment

package system

config system
	option zonename 'America/Chicago'
`

func TestParse(t *testing.T) {
	c, err := Parse(export)
	if err != nil {
		t.Fatal(err)
	}
	w := c.Package("wireless")
	if len(w.Sections) != 3 || len(w.OfType("wifi-iface")) != 2 {
		t.Fatalf("wireless sections = %d", len(w.Sections))
	}
	iface := w.Named("aeolus_sweet_5g")
	if ssid, _ := iface.Option("ssid"); ssid != `Pat's "Wi-Fi"` {
		t.Errorf("ssid = %q", ssid)
	}
	if key, _ := iface.Option("key"); key != `a"b` {
		t.Errorf("key = %q", key)
	}
	if nets := iface.List("network"); !reflect.DeepEqual(nets, []string{"aeolus_sweet", "lan"}) {
		t.Errorf("network = %v", nets)
	}
	if band := w.Named("radio0").List("band"); !reflect.DeepEqual(band, []string{"5g"}) {
		t.Errorf("an option read as a list = %v", band)
	}
	anon := w.OfType("wifi-iface")[1]
	if anon.Name != "" || anon.Line != 15 {
		t.Errorf("anonymous section = %+v", anon)
	}
	if ssid, _ := anon.Option("ssid"); ssid != "OpenWrt" {
		t.Errorf("value before a comment = %q", ssid)
	}
	if z, _ := c.Package("system").OfType("system")[0].Option("zonename"); z != "America/Chicago" {
		t.Errorf("zonename = %q", z)
	}
	if c.Package("network") != nil || c.Package("network").Named("x") != nil {
		t.Error("a missing package should read as empty")
	}
}

func TestFlag(t *testing.T) {
	c, err := Parse("package p\nconfig t 's'\n\toption a '1'\n\toption b 'on'\n\toption c '0'\n")
	if err != nil {
		t.Fatal(err)
	}
	s := c.Package("p").Named("s")
	if !s.Flag("a") || !s.Flag("b") || s.Flag("c") || s.Flag("missing") {
		t.Fatal("flags read wrong")
	}
}

func TestParseRefuses(t *testing.T) {
	for name, text := range map[string]string{
		"config before package":  "config wifi-iface 'x'",
		"option outside section": "package wireless\noption ssid 'x'",
		"unknown keyword":        "package wireless\nconfig wifi-iface 'x'\n\tset ssid 'x'",
		"unterminated quote":     "package wireless\nconfig wifi-iface 'x",
		"duplicate package":      "package a\npackage a",
		"duplicate section":      "package a\nconfig t 's'\nconfig t 's'",
		"bad section name":       "package a\nconfig t 'a-b'",
		"option set twice":       "package a\nconfig t 's'\n\toption x '1'\n\toption x '2'",
		"option and list":        "package a\nconfig t 's'\n\toption x '1'\n\tlist x '2'",
		"option without value":   "package a\nconfig t 's'\n\toption x",
	} {
		if _, err := Parse(text); err == nil || !strings.HasPrefix(err.Error(), "line ") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRedact(t *testing.T) {
	in := "package wireless\n\nconfig wifi-iface 'a'\n\toption ssid 'Home Wi-Fi'\n\toption key 'it'\\''s-a-secret'\n\toption note 'hunter2-pass'\n\tlist extra 'hunter2-pass'\n\toption broken 'hunter2-pass\n"
	out := Redact(in, map[string]bool{"key": true}, []string{"hunter2-pass", ""})
	for _, gone := range []string{"it'", "hunter2"} {
		if strings.Contains(out, gone) {
			t.Fatalf("secret %q left in:\n%s", gone, out)
		}
	}
	for _, kept := range []string{"package wireless\n", "\toption ssid 'Home Wi-Fi'\n", "\toption key '<secret>'\n", "\tlist extra '<secret>'\n"} {
		if !strings.Contains(out, kept) {
			t.Fatalf("missing %q in:\n%s", kept, out)
		}
	}
	if _, err := Parse(strings.Replace(out, "# <secret>\n", "", 1)); err != nil {
		t.Fatalf("redacted copy does not parse: %v", err)
	}
	// A secret inside a line of hostapd's own kept as a value (0376): by
	// its value, and by its name where the value is not known for one.
	raw := "config wifi-iface 'b'\n\tlist hostapd_bss_options 'auth_server_addr=192.0.2.2'\n\tlist hostapd_bss_options 'auth_server_shared_secret=hunter2-pass'\n" +
		"\tlist hostapd_bss_options 'acct_server_shared_secret=another-one'\n\tlist hostapd_bss_options 'radius_retry_primary_interval=600'\n\toption note 'x=hunter2-pass'\n"
	out = Redact(raw, map[string]bool{"key": true}, []string{"hunter2-pass"})
	for _, gone := range []string{"hunter2", "another-one"} {
		if strings.Contains(out, gone) {
			t.Fatalf("secret %q left in:\n%s", gone, out)
		}
	}
	for _, kept := range []string{"'auth_server_addr=192.0.2.2'", "'auth_server_shared_secret=<secret>'", "'acct_server_shared_secret=<secret>'", "'radius_retry_primary_interval=600'", "option note 'x=<secret>'"} {
		if !strings.Contains(out, kept) {
			t.Fatalf("missing %q in:\n%s", kept, out)
		}
	}
}
