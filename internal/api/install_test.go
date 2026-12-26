package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/bundle"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
)

// fetch GETs a path with no token, as an AP that has none yet, by the Host
// given, or the fixture's own.
func (f *fixture) fetch(path, host string) (int, string) {
	f.t.Helper()
	req, err := http.NewRequest("GET", f.url+path, nil)
	must(f.t, err)
	if host != "" {
		req.Host = host
	}
	resp, err := http.DefaultClient.Do(req)
	must(f.t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	must(f.t, err)
	return resp.StatusCode, string(body)
}

// Installing from the manager (0083): the script names the manager it was
// fetched from, and nothing a Host header could put in a shell script; the
// certificate, the manifest and its files need no token; a file is handed
// out only by a SHA-256 the manifest names.
func TestInstallFromTheManager(t *testing.T) {
	f := newFixture(t)
	if code, _ := f.fetch("/install", ""); code != 404 {
		t.Fatalf("a manager without the installer: %d", code)
	}
	old, cur := f.agents()
	page := fstest.MapFS{
		"luci/www/luci-static/resources/view/aeolus/enroll.js": {Data: []byte("'use strict';\n")},
		"luci/usr/share/luci/menu.d/luci-app-aeolus.json":      {Data: []byte("{}\n")},
	}
	luci, files, err := bundle.FromFSChecked(page, "luci", cur.Version, bundle.LuCIPathOK)
	must(t, err)
	pem := "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"
	f.api.WithInstall(Install{Script: []byte("#!/bin/sh\nMANAGER='" + ManagerPlaceholder + "'\n"), CertPEM: []byte(pem), LuCI: luci, Files: files})

	host := strings.TrimPrefix(f.url, "http://")
	code, body := f.fetch("/install", "")
	if code != 200 || body != "#!/bin/sh\nMANAGER='https://"+host+"'\n" {
		t.Fatalf("the script: %d %q", code, body)
	}
	// It carries the manager's time, for an AP whose clock is not set.
	f.api.WithInstall(Install{Script: []byte("NOW='" + NowPlaceholder + "'\n"), CertPEM: []byte(pem), LuCI: luci, Files: files})
	_, body = f.fetch("/install", "")
	var at int64
	if _, err := fmt.Sscanf(body, "NOW='%d'\n", &at); err != nil || at < time.Now().Unix()-60 || at > time.Now().Unix()+1 {
		t.Fatalf("the script's time: %q %v", body, err)
	}
	f.api.WithInstall(Install{Script: []byte("#!/bin/sh\nMANAGER='" + ManagerPlaceholder + "'\n"), CertPEM: []byte(pem), LuCI: luci, Files: files})

	code, body = f.fetch("/install", "aeolus.example.com:8443")
	if code != 200 || !strings.Contains(body, "MANAGER='https://aeolus.example.com:8443'") {
		t.Fatalf("the script, by name: %d %q", code, body)
	}
	for _, h := range []string{"x'$(reboot)'", "a;b", "[fd00::1]x"} {
		if code, body := f.fetch("/install", h); code != 400 || strings.Contains(body, "reboot") {
			t.Fatalf("Host %q: %d %q", h, code, body)
		}
	}
	if code, body := f.fetch("/install", "[fd00::60]:8443"); code != 200 || !strings.Contains(body, "https://[fd00::60]:8443'") {
		t.Fatalf("an IPv6 Host: %d %q", code, body)
	}

	if code, body := f.fetch("/install/manager.crt", ""); code != 200 || body != pem {
		t.Fatalf("the certificate: %d %q", code, body)
	}

	code, body = f.fetch("/install/manifest", "")
	var m struct {
		Version string        `json:"version"`
		Agent   bundle.Bundle `json:"agent"`
		LuCI    bundle.Bundle `json:"luci"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &m) != nil {
		t.Fatalf("the manifest: %d %s", code, body)
	}
	if m.Version != cur.Version || m.Agent.Hash != cur.Hash || len(m.LuCI.Files) != 2 {
		t.Fatalf("the manifest: %+v", m)
	}

	// The manager's own agent, and the page; not an older release's file,
	// nor one that isn't there.
	if code, body := f.fetch("/install/files/"+fileOf(cur, "/usr/sbin/aeolus-agent"), ""); code != 200 || body != "the new agent" {
		t.Fatalf("the agent: %d %q", code, body)
	}
	if code, body := f.fetch("/install/files/"+fileOf(luci, "/usr/share/luci/menu.d/luci-app-aeolus.json"), ""); code != 200 || body != "{}\n" {
		t.Fatalf("the menu: %d %q", code, body)
	}
	for _, sha := range []string{fileOf(old, "/usr/sbin/aeolus-agent"), strings.Repeat("0", 64), "x"} {
		if code, _ := f.fetch("/install/files/"+sha, ""); code != 404 {
			t.Fatalf("file %s: %d", sha, code)
		}
	}
}

// The line that joins an AP (0463): anyone signed in is given it, with the
// address an AP is to reach the manager at and the fingerprint of the
// certificate served; nobody else is; and a manager that hands out no agent
// has none to give.
func TestTheLineThatJoinsAnAP(t *testing.T) {
	f := newFixture(t)
	if code, _ := f.do("GET", "/v1/install/line", "griff", nil); code != 404 {
		t.Fatalf("a manager without the installer: %d", code)
	}
	f.agents()
	cert, key := filepath.Join(f.dir, "one.crt"), filepath.Join(f.dir, "one.key")
	must(t, managercert.Make(cert, key, []string{"aeolus.example.com"}, []net.IP{net.ParseIP("192.0.2.10")}, time.Now()))
	pair, err := managercert.LoadCert(cert)
	must(t, err)
	f.api.WithInstall(Install{Script: []byte("#!/bin/sh\n"), CertPEM: pair.PEM})

	if code, _ := f.do("GET", "/v1/install/line", "", nil); code != 401 {
		t.Fatalf("with no token: %d", code)
	}
	host := strings.TrimPrefix(f.url, "http://")
	want := "wget -qO- --no-check-certificate https://" + host + "/install | sh -s -- -f " + pair.Fingerprint()
	for _, who := range []string{"griff", "tenant"} {
		code, said := f.do("GET", "/v1/install/line", who, nil)
		if code != 200 || said["line"] != want || said["url"] != "https://"+host || said["fingerprint"] != pair.Fingerprint() || said["advertised"] != false {
			t.Fatalf("%s is given: %d %v", who, code, said)
		}
	}
	if !regexp.MustCompile(`^([0-9A-F]{2}:){31}[0-9A-F]{2}$`).MatchString(pair.Fingerprint()) {
		t.Fatalf("the fingerprint: %q", pair.Fingerprint())
	}

	// A certificate of its own to renew: the one it serves now is named, and
	// an advertised address it covers is the one in the line.
	book := f.certified(time.Now())
	f.api.WithAdvertise("aeolus.example.com:8443")
	code, said := f.do("GET", "/v1/install/line", "griff", nil)
	served := book.Current().Fingerprint()
	if code != 200 || served == pair.Fingerprint() || said["advertised"] != true ||
		said["line"] != "wget -qO- --no-check-certificate https://aeolus.example.com:8443/install | sh -s -- -f "+served {
		t.Fatalf("with an advertised address: %d %v", code, said)
	}
	// One it does not cover is not given, as the installer is not given it.
	f.api.WithAdvertise("wifi.example.net:8443")
	if _, said := f.do("GET", "/v1/install/line", "griff", nil); said["url"] != "https://"+host || said["advertised"] != false {
		t.Fatalf("an address the certificate does not cover: %v", said)
	}
}
