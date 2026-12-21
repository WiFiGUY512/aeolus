package api

import (
	"strings"
	"testing"
	"time"
)

// An advertised address is a name or an IP address, with a port or
// without, and nothing a shell script or a URL could be led astray by
// (0455).
func TestParseAdvertise(t *testing.T) {
	for in, want := range map[string][2]string{
		"":                        {"", ""},
		"wifi.example.net":        {"wifi.example.net", "wifi.example.net:8443"},
		" WiFi.Example.NET.:443 ": {"wifi.example.net", "wifi.example.net:443"},
		"203.0.113.7":             {"203.0.113.7", "203.0.113.7:8443"},
		"203.0.113.7:30443":       {"203.0.113.7", "203.0.113.7:30443"},
		"2001:db8::7":             {"2001:db8::7", "[2001:db8::7]:8443"},
		"[2001:db8::7]":           {"2001:db8::7", "[2001:db8::7]:8443"},
		"[2001:db8::7]:9443":      {"2001:db8::7", "[2001:db8::7]:9443"},
		"aeolus":                  {"aeolus", "aeolus:8443"},
	} {
		host, hostport, err := ParseAdvertise(in)
		if err != nil || host != want[0] || hostport != want[1] {
			t.Errorf("%q: %q %q %v, want %q %q", in, host, hostport, err, want[0], want[1])
		}
		if hostport != "" && !hostRE.MatchString(hostport) {
			t.Errorf("%q: %q is not a Host the installer may name", in, hostport)
		}
	}
	for _, in := range []string{"https://wifi.example.net", "wifi.example.net/x", "wifi.example.net:0", "wifi.example.net:70000",
		"wifi.example.net:", "-wifi.example.net", "wifi_example.net", "x'$(reboot)'", "a;b", "[2001:db8::7", "wifi..example.net"} {
		if host, hostport, err := ParseAdvertise(in); err == nil {
			t.Errorf("%q: taken as %q %q", in, host, hostport)
		}
	}
}

// The installer names the advertised address once the certificate served
// covers it, and the one it was fetched at until then; renewed, the next
// certificate covers it (0455).
func TestAdvertisedAddress(t *testing.T) {
	f := newFixture(t)
	f.agents()
	f.api.WithInstall(Install{Script: []byte("#!/bin/sh\nMANAGER='" + ManagerPlaceholder + "'\n")})
	book := f.certified(time.Now())
	host := strings.TrimPrefix(f.url, "http://")
	script := func() string {
		t.Helper()
		code, body := f.fetch("/install", "")
		if code != 200 {
			t.Fatalf("the script: %d %q", code, body)
		}
		return body
	}

	// None set: the address it was fetched at, and nothing said of it.
	if got := script(); !strings.Contains(got, "MANAGER='https://"+host+"'") {
		t.Fatalf("with none advertised: %q", got)
	}
	_, view := f.do("GET", "/v1/system/certificate", "griff", nil)
	if cur := view["current"].(map[string]any); view["advertise"] != nil || cur["covers"] != nil {
		t.Errorf("with none advertised, the view: %v", view)
	}

	// One the certificate covers is given straight away.
	f.api.WithAdvertise("aeolus.example.com:443")
	if got := script(); !strings.Contains(got, "MANAGER='https://aeolus.example.com:443'") {
		t.Fatalf("a covered one: %q", got)
	}

	// One it does not cover waits for a certificate that does.
	f.api.WithAdvertise("wifi.example.net:8443")
	if got := script(); !strings.Contains(got, "MANAGER='https://"+host+"'") {
		t.Fatalf("one not covered is given: %q", got)
	}
	_, view = f.do("GET", "/v1/system/certificate", "griff", nil)
	if cur := view["current"].(map[string]any); view["advertise"] != "wifi.example.net:8443" || cur["covers"] != false {
		t.Errorf("one not covered, the view: %v", view)
	}
	code, view := f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "renew"})
	next, _ := view["next"].(map[string]any)
	if code != 200 || next == nil || next["covers"] != true || !strings.Contains(strings.Join(anyStrings(next["names"]), ","), "wifi.example.net") {
		t.Fatalf("renewed: %d %v", code, view)
	}
	if got := script(); !strings.Contains(got, "MANAGER='https://"+host+"'") {
		t.Fatalf("before the next is served: %q", got)
	}
	if code, view = f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "switch"}); code != 200 {
		t.Fatalf("served: %d %v", code, view)
	}
	if !book.Current().Covers("wifi.example.net") {
		t.Fatal("the certificate served does not cover it")
	}
	if got := script(); !strings.Contains(got, "MANAGER='https://wifi.example.net:8443'") {
		t.Fatalf("once covered: %q", got)
	}
}

// anyStrings is a JSON list of strings as Go strings.
func anyStrings(v any) []string {
	l, _ := v.([]any)
	out := make([]string, 0, len(l))
	for _, x := range l {
		s, _ := x.(string)
		out = append(out, s)
	}
	return out
}
