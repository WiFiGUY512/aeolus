package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/changelog"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
)

type paths struct{ dir, db, key, mcp, cert, tlsKey string }

func newPaths(t *testing.T) paths {
	d := t.TempDir()
	return paths{d, filepath.Join(d, "aeolus.db"), filepath.Join(d, "secret.key"), filepath.Join(d, "mcp.token"),
		filepath.Join(d, "tls.crt"), filepath.Join(d, "tls.key")}
}

func initArgs(p paths) []string {
	return []string{"-db", p.db, "-key", p.key, "-org", "example", "-org-name", "Example",
		"-admin", "griff", "-mcp-account", "claude", "-mcp-role", "operator", "-mcp-token", p.mcp}
}

var tokenRE = regexp.MustCompile(`aeolus1\.[0-9a-f]{16}\.[A-Za-z0-9_-]{43}`)

func runInitOK(t *testing.T, p paths) string {
	t.Helper()
	var out, errOut bytes.Buffer
	if err := run(append([]string{"init"}, initArgs(p)...), &out, &errOut); err != nil {
		t.Fatalf("init: %v\n%s", err, errOut.String())
	}
	token := tokenRE.FindString(out.String())
	if token == "" {
		t.Fatalf("no admin token in output:\n%s", out.String())
	}
	return token
}

func TestInit(t *testing.T) {
	p := newPaths(t)
	adminToken := runInitOK(t, p)

	mcpRaw, err := os.ReadFile(p.mcp)
	must(t, err)
	mcpToken := strings.TrimSpace(string(mcpRaw))
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(p.mcp)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("MCP token file mode %v", info.Mode().Perm())
		}
	}

	log, err := changelog.Open(p.db, changelog.Options{})
	must(t, err)
	defer log.Close()
	state := log.Snapshot()
	if who, err := state.Access.Authenticate(adminToken); err != nil || who != "griff" {
		t.Fatalf("admin token: %q, %v", who, err)
	}
	if who, err := state.Access.Authenticate(mcpToken); err != nil || who != "claude" {
		t.Fatalf("MCP token: %q, %v", who, err)
	}
	if r := state.Access.RolesAt("claude", "services", state.Org.Services.Ancestry("example")); !slices.Equal(r, []access.Role{access.Operator}) {
		t.Fatalf("claude's roles = %v", r)
	}
	entries, err := log.Entries(0, 0)
	must(t, err)
	for _, e := range entries {
		if e.Actor != "griff" {
			t.Fatalf("init logged a change under %q", e.Actor)
		}
	}
	must(t, log.Close())

	var out, errOut bytes.Buffer
	if err := run(append([]string{"init"}, initArgs(p)...), &out, &errOut); err == nil {
		t.Fatal("a second init succeeded")
	}
}

func TestInitNeverPrintsTheMCPToken(t *testing.T) {
	p := newPaths(t)
	var out bytes.Buffer
	must(t, run(append([]string{"init"}, initArgs(p)...), &out, &bytes.Buffer{}))
	mcpRaw, err := os.ReadFile(p.mcp)
	must(t, err)
	if strings.Contains(out.String(), strings.TrimSpace(string(mcpRaw))) {
		t.Fatal("the MCP adapter's token was printed")
	}
	if n := len(tokenRE.FindAllString(out.String(), -1)); n != 1 {
		t.Fatalf("%d tokens printed, want 1 (the admin's)", n)
	}
}

func TestEnsureCert(t *testing.T) {
	p := newPaths(t)
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	must(t, ensureCert(p.cert, p.tlsKey, []string{"aeolus.example.com", "192.168.20.60"}, now))
	pemBytes, err := os.ReadFile(p.cert)
	must(t, err)
	block, _ := pem.Decode(pemBytes)
	cert, err := x509.ParseCertificate(block.Bytes)
	must(t, err)
	if err := cert.VerifyHostname("aeolus.example.com"); err != nil {
		t.Fatal(err)
	}
	if err := cert.VerifyHostname("192.168.20.60"); err != nil {
		t.Fatal(err)
	}
	// It is made as the one that renews it is (managercert.Make): for
	// localhost too, and for two years.
	if err := cert.VerifyHostname("localhost"); err != nil {
		t.Fatal(err)
	}
	if !cert.NotAfter.Equal(now.AddDate(2, 0, 0)) || !cert.NotBefore.Equal(now.Add(-time.Hour)) {
		t.Fatalf("good from %v to %v", cert.NotBefore, cert.NotAfter)
	}
	must(t, ensureCert(p.cert, p.tlsKey, nil, now))
	again, _ := os.ReadFile(p.cert)
	if !bytes.Equal(again, pemBytes) {
		t.Fatal("ensureCert replaced an existing certificate")
	}
	must(t, os.Remove(p.tlsKey))
	if err := ensureCert(p.cert, p.tlsKey, nil, now); err == nil {
		t.Fatal("ensureCert accepted a certificate without its key")
	}
}

// aeolus fingerprint prints what LuCI's Aeolus page and aeolus-enroll show
// on an AP (0083): the SHA-256 of the certificate's DER, as browsers write it.
func TestFingerprint(t *testing.T) {
	p := newPaths(t)
	must(t, ensureCert(p.cert, p.tlsKey, []string{"192.168.20.60"}, time.Now()))
	pemBytes, err := os.ReadFile(p.cert)
	must(t, err)
	block, _ := pem.Decode(pemBytes)
	sum := sha256.Sum256(block.Bytes)
	var out, errOut bytes.Buffer
	must(t, run([]string{"fingerprint", "-cert", p.cert}, &out, &errOut))
	got := strings.TrimSpace(out.String())
	if strings.ToLower(strings.ReplaceAll(got, ":", "")) != hex.EncodeToString(sum[:]) || len(got) != 95 || got != strings.ToUpper(got) {
		t.Fatalf("fingerprint %q", got)
	}
	// Whether it names a host, as the installer asks of the advertised
	// address (0455).
	must(t, run([]string{"fingerprint", "-cert", p.cert, "-covers", "192.168.20.60"}, &out, &errOut))
	must(t, run([]string{"fingerprint", "-cert", p.cert, "-covers", "localhost"}, &out, &errOut))
	if err := run([]string{"fingerprint", "-cert", p.cert, "-covers", "wifi.example.net"}, &out, &errOut); err == nil {
		t.Fatal("it covers a name it was not made for")
	}
	must(t, os.WriteFile(p.cert, []byte("no certificate"), 0o644))
	if err := run([]string{"fingerprint", "-cert", p.cert}, &out, &errOut); err == nil {
		t.Fatal("a fingerprint of no certificate")
	}
}

func TestServeRefusesWithoutInitOrKey(t *testing.T) {
	p := newPaths(t)
	if _, _, _, err := newServer([]string{"-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey}, &bytes.Buffer{}); err == nil {
		t.Fatal("serve started without a secret key")
	}
}

func TestServeOverTLS(t *testing.T) {
	p := newPaths(t)
	adminToken := runInitOK(t, p)
	// A build's own module feed, as one is copied in (0171).
	feed := filepath.Join(p.dir, "kmods", "c260-07c5f98")
	must(t, os.MkdirAll(feed, 0o755))
	must(t, os.WriteFile(filepath.Join(feed, "packages.adb"), []byte("index"), 0o644))
	must(t, os.WriteFile(filepath.Join(feed, "kernel-6.12.112~1439aebc-r1.apk"), []byte("kernel"), 0o644))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	srv, _, closeLog, err := newServer([]string{"-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey, "-listen", ln.Addr().String()}, &bytes.Buffer{})
	must(t, err)
	defer closeLog()
	go srv.ServeTLS(ln, "", "")
	defer srv.Close()

	pool := x509.NewCertPool()
	pemBytes, err := os.ReadFile(p.cert)
	must(t, err)
	pool.AppendCertsFromPEM(pemBytes)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}, Timeout: 10 * time.Second}

	req, err := http.NewRequest("GET", "https://"+ln.Addr().String()+"/v1/whoami", nil)
	must(t, err)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	resp, err := client.Do(req)
	must(t, err)
	defer resp.Body.Close()
	var body map[string]any
	must(t, json.NewDecoder(resp.Body).Decode(&body))
	if resp.StatusCode != 200 || body["account"] != "griff" {
		t.Fatalf("whoami over TLS = %d %v", resp.StatusCode, body)
	}

	// The feed cache answers without a token, and only for OpenWrt's tree
	// (0069); this path never reaches the internet.
	resp, err = client.Get("https://" + ln.Addr().String() + "/feeds/.hidden")
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("feed cache: %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(p.dir, "feeds")); err != nil {
		t.Fatalf("no feed cache beside the log: %v", err)
	}

	// The module feeds beside it answer by kernel, without a token too.
	resp, err = client.Get("https://" + ln.Addr().String() + "/feeds/kmods/6.12.112~1439aebc-r1/packages.adb")
	must(t, err)
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(got) != "index" {
		t.Fatalf("module feed: %d %q", resp.StatusCode, got)
	}
}

// The viewing listener (0464): plain HTTP beside the manager's own, every
// caller it answers a viewer; told who may call it, or the manager does
// not start.
func TestServeTheViewingListener(t *testing.T) {
	p := newPaths(t)
	adminToken := runInitOK(t, p)
	args := []string{"-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey, "-relay-listen", "off", "-knock-listen", "off", "-mdns", "off"}
	free := func() string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		must(t, err)
		defer ln.Close()
		return ln.Addr().String()
	}
	for _, bad := range [][]string{{"-viewing", free()}, {"-viewing", free(), "-viewing-from", "the supervisor"}, {"-viewing-from", "172.30.32.2"}} {
		if _, _, _, err := newServer(append(append([]string{}, args...), bad...), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "-viewing") {
			t.Fatalf("%v: %v", bad, err)
		}
	}
	ask := func(addr, method, path string) (int, map[string]any, http.Header) {
		t.Helper()
		req, err := http.NewRequest(method, "http://"+addr+path, strings.NewReader("{}"))
		must(t, err)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		var resp *http.Response
		for i := 0; i < 50; i++ {
			if resp, err = (&http.Client{Timeout: 5 * time.Second}).Do(req); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		must(t, err)
		defer resp.Body.Close()
		var body map[string]any
		json.NewDecoder(resp.Body).Decode(&body)
		return resp.StatusCode, body, resp.Header
	}
	for from, want := range map[string]int{"127.0.0.1": 200, "172.30.32.2": 403} {
		addr := free()
		_, start, closeAll, err := newServer(append(append([]string{}, args...), "-viewing", addr, "-viewing-from", from), &bytes.Buffer{})
		must(t, err)
		start()
		code, who, _ := ask(addr, "GET", "/v1/whoami")
		if code != want || (want == 200 && (who["account"] != "(viewing)" || who["viewing"] == nil)) {
			t.Fatalf("from %s: whoami = %d %v", from, code, who)
		}
		if want == 200 {
			if code, _, _ := ask(addr, "POST", "/v1/changes"); code != 405 {
				t.Fatalf("a change through it: %d", code)
			}
			if code, _, _ := ask(addr, "GET", "/install"); code != 404 {
				t.Fatalf("the installer through it: %d", code)
			}
			req, _ := http.NewRequest("GET", "http://"+addr+"/", nil)
			req.Header.Set("Accept", "text/html")
			resp, err := http.DefaultClient.Do(req)
			must(t, err)
			page, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if !strings.Contains(string(page), `src="ui/app.js"`) || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
				t.Fatalf("its page: %q\n%s", resp.Header.Get("Content-Security-Policy"), page)
			}
		}
		must(t, closeAll())
		// Closed with the manager: nothing answers there any more.
		if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			conn.Close()
			t.Fatalf("the viewing listener at %s outlived the manager", addr)
		}
	}
}

func TestServeAddsBuiltInFoldersOnce(t *testing.T) {
	p := newPaths(t)
	runInitOK(t, p)
	args := []string{"-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey}
	for i := 0; i < 2; i++ {
		_, _, closeLog, err := newServer(args, &bytes.Buffer{})
		must(t, err)
		must(t, closeLog())
	}
	log, err := changelog.Open(p.db, changelog.Options{})
	must(t, err)
	defer log.Close()
	entries, err := log.Entries(0, 0)
	must(t, err)
	var builtins []changelog.Entry
	for _, e := range entries {
		if e.Op.Kind == "add-builtins" {
			builtins = append(builtins, e)
		}
	}
	if len(builtins) != 1 || builtins[0].Actor != "aeolus" {
		t.Fatalf("add-builtins entries = %+v", builtins)
	}
	lz, ok := log.Snapshot().Org.Locations.Node("landing-zone")
	if !ok || !lz.Isolated {
		t.Fatalf("Landing Zone = %+v, %v", lz, ok)
	}
	// No Sandbox, in either tree (0333).
	if _, ok := log.Snapshot().Org.Locations.Node("sandbox"); ok {
		t.Fatal("a Sandbox was made in Locations")
	}
	if _, ok := log.Snapshot().Org.Services.Node("sandbox"); ok {
		t.Fatal("a Sandbox was made in Services")
	}
}

func TestServeKeepsConditionsBesideTheLog(t *testing.T) {
	p := newPaths(t)
	runInitOK(t, p)
	args := []string{"-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey}
	_, _, closeAll, err := newServer(args, &bytes.Buffer{})
	must(t, err)
	must(t, closeAll())
	if _, err := os.Stat(filepath.Join(filepath.Dir(p.db), "conditions.db")); err != nil {
		t.Fatalf("conditions database: %v", err)
	}
	if _, _, _, err := newServer(append(args, "-keep-state-days", "0"), &bytes.Buffer{}); err == nil {
		t.Fatal("serve accepted keeping state reports for 0 days")
	}
	// The name it answers to by multicast DNS is one name (0151).
	if _, _, _, err := newServer(append(args, "-mdns", "aeolus.example.com"), &bytes.Buffer{}); err == nil {
		t.Fatal("serve accepted a name with a domain to answer to under .local")
	}
	t.Setenv("AEOLUS_KEEP_STATE_DAYS", "90")
	if n := defaultKeepDays(); n != 90 {
		t.Fatalf("keep days from the environment = %d", n)
	}
}

// The address APs are told to use (0455) is checked, and a certificate
// made at the first start names it; the environment can say it, as
// serve.env does.
func TestServeAdvertises(t *testing.T) {
	p := newPaths(t)
	runInitOK(t, p)
	args := []string{"-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey, "-mdns", "off", "-find-aps", "off", "-relay-listen", "off", "-knock-listen", "off"}
	for _, bad := range []string{"https://wifi.example.net", "wifi.example.net:0", "x'$(reboot)'"} {
		if _, _, _, err := newServer(append(args, "-advertise", bad), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "-advertise") {
			t.Fatalf("-advertise %q: %v", bad, err)
		}
	}
	t.Setenv("AEOLUS_ADVERTISE", "wifi.example.net:30443")
	_, _, closeAll, err := newServer(args, &bytes.Buffer{})
	must(t, err)
	must(t, closeAll())
	book, err := managercert.Open(p.cert, p.tlsKey)
	must(t, err)
	if !book.Current().Covers("wifi.example.net") {
		t.Fatalf("the certificate made names %v", book.Current().Names())
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A lost token is replaced on the host, and the old one revoked (0043).
func TestToken(t *testing.T) {
	p := newPaths(t)
	lost := runInitOK(t, p)

	var out, errOut bytes.Buffer
	if err := run([]string{"token", "-db", p.db, "-account", "griff", "-revoke-others"}, &out, &errOut); err != nil {
		t.Fatalf("token: %v\n%s", err, errOut.String())
	}
	fresh := tokenRE.FindString(out.String())
	if fresh == "" || fresh == lost || !strings.Contains(out.String(), "Revoked 1 other token(s)") {
		t.Fatalf("output:\n%s", out.String())
	}
	log, err := changelog.Open(p.db, changelog.Options{})
	must(t, err)
	defer log.Close()
	state := log.Snapshot()
	if who, err := state.Access.Authenticate(fresh); err != nil || who != "griff" {
		t.Fatalf("new token: %q, %v", who, err)
	}
	if _, err := state.Access.Authenticate(lost); err == nil {
		t.Fatal("the lost token still works")
	}
	entries, err := log.Entries(0, 0)
	must(t, err)
	last := entries[len(entries)-1]
	if last.Actor != "griff" || !strings.Contains(last.Reason, "manager host") {
		t.Fatalf("logged as %q: %q", last.Actor, last.Reason)
	}
	// claude's token is untouched.
	mcp, _ := os.ReadFile(p.mcp)
	if _, err := state.Access.Authenticate(strings.TrimSpace(string(mcp))); err != nil {
		t.Fatalf("another account's token was revoked: %v", err)
	}
	must(t, log.Close())

	for name, args := range map[string][]string{
		"no account":      {"token", "-db", p.db},
		"unknown account": {"token", "-db", p.db, "-account", "mallory"},
	} {
		if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// aeolus password sets a temporary password on the manager host (0176):
// shown once, kept as a hash, logged as the account itself, to be changed at
// the next sign-in.
func TestPassword(t *testing.T) {
	p := newPaths(t)
	runInitOK(t, p)
	var out, errOut bytes.Buffer
	if err := run([]string{"password", "-db", p.db, "-account", "griff"}, &out, &errOut); err != nil {
		t.Fatalf("password: %v\n%s", err, errOut.String())
	}
	temp := regexp.MustCompile(`[a-z2-9]{4}(-[a-z2-9]{4}){3}`).FindString(out.String())
	if temp == "" {
		t.Fatalf("output:\n%s", out.String())
	}
	log, err := changelog.Open(p.db, changelog.Options{})
	must(t, err)
	defer log.Close()
	acc, _ := log.Snapshot().Access.Account("griff")
	if !access.VerifyPassword(acc.Password, temp) || !acc.MustChange || strings.Contains(acc.Password, temp) {
		t.Fatalf("kept: must_change=%v", acc.MustChange)
	}
	entries, err := log.Entries(0, 0)
	must(t, err)
	if last := entries[len(entries)-1]; last.Actor != "griff" || last.Op.Kind != change.SetPassword || !strings.Contains(last.Reason, "manager host") {
		t.Fatalf("logged as %q, %s: %q", last.Actor, last.Op.Kind, last.Reason)
	}
	must(t, log.Close())
	for name, args := range map[string][]string{
		"no account":      {"password", "-db", p.db},
		"unknown account": {"password", "-db", p.db, "-account", "mallory"},
	} {
		if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// While the service has the change log open, nothing else may write it.
func TestTokenWaitsForTheServiceToStop(t *testing.T) {
	p := newPaths(t)
	runInitOK(t, p)
	_, _, closeAll, err := newServer([]string{"-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey}, &bytes.Buffer{})
	must(t, err)
	defer closeAll()
	err = run([]string{"token", "-db", p.db, "-account", "griff"}, &bytes.Buffer{}, &bytes.Buffer{})
	if !errors.Is(err, changelog.ErrInUse) {
		t.Fatalf("token while serving: %v", err)
	}
}

// The DHCP listeners start with serve, and what they hear is saved when it
// stops (0068).
func TestServeListensForRelaysAndKnocks(t *testing.T) {
	p := newPaths(t)
	runInitOK(t, p)
	free := func(network string) string {
		if network == "udp" {
			pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
			must(t, err)
			defer pc.Close()
			return pc.LocalAddr().String()
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		must(t, err)
		defer ln.Close()
		return ln.Addr().String()
	}
	relay, knock := free("udp"), free("tcp")
	_, start, closeAll, err := newServer([]string{"-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey,
		"-relay-listen", relay, "-knock-listen", knock, "-mdns", "off", "-find-aps", "off"}, &bytes.Buffer{})
	must(t, err)
	start()

	// A relayed discover from 7e:2a:ea:04:b1:8f on the subnet 192.168.50.1 relays for.
	pkt := make([]byte, 240)
	pkt[0], pkt[1], pkt[2], pkt[3] = 1, 1, 6, 1
	copy(pkt[24:28], []byte{192, 168, 50, 1})
	copy(pkt[28:34], []byte{0x7e, 0x2a, 0xea, 0x04, 0xb1, 0x8f})
	copy(pkt[236:240], []byte{99, 130, 83, 99})
	pkt = append(pkt, 53, 1, 1, 255)
	out, err := net.Dial("udp", relay)
	must(t, err)
	_, err = out.Write(pkt)
	must(t, err)
	out.Close()
	conn, err := tls.Dial("tcp", knock, &tls.Config{ServerName: "aeolus.example.com", InsecureSkipVerify: true})
	must(t, err)
	conn.Close()
	time.Sleep(300 * time.Millisecond)
	must(t, closeAll())

	conds, err := conditions.Open(filepath.Join(p.dir, "conditions.db"), nil)
	must(t, err)
	defer conds.Close()
	cs, err := conds.RelayClients()
	must(t, err)
	ks, err := conds.Knocks()
	must(t, err)
	if len(cs) != 1 || cs[0].MAC != "7e:2a:ea:04:b1:8f" || cs[0].Subnet != "192.168.50.1" || len(ks) != 1 || ks[0].SNI != "aeolus.example.com" {
		t.Fatalf("clients %+v, knocks %+v", cs, ks)
	}
}

// With -password-stdin, init sets the first admin's password and prints no
// token unless -token asks; a password that won't do leaves no Org (0176).
func TestInitWithAPassword(t *testing.T) {
	defer func(r io.Reader) { stdin = r }(stdin)
	p := newPaths(t)
	args := []string{"init", "-db", p.db, "-key", p.key, "-org", "example", "-admin", "griff", "-password-stdin"}

	stdin = strings.NewReader("too short\n")
	if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("init took a short password")
	}
	log, err := changelog.Open(p.db, changelog.Options{})
	must(t, err)
	if log.Snapshot() != nil {
		t.Fatal("a refused password left an Org")
	}
	must(t, log.Close())

	stdin = strings.NewReader("a long enough password\r\n")
	var out bytes.Buffer
	must(t, run(args, &out, &bytes.Buffer{}))
	if tokenRE.MatchString(out.String()) || !strings.Contains(out.String(), "Sign in as griff") {
		t.Fatalf("init said:\n%s", out.String())
	}
	log, err = changelog.Open(p.db, changelog.Options{})
	must(t, err)
	acc, _ := log.Snapshot().Access.Account("griff")
	if !acc.Owner || acc.MustChange || !access.VerifyPassword(acc.Password, "a long enough password") || len(log.Snapshot().Access.TokensOf("griff")) != 0 {
		t.Fatalf("the first admin: %+v", acc)
	}
	must(t, log.Close())

	// -token prints one as well.
	q := newPaths(t)
	stdin = strings.NewReader("a long enough password\n")
	out.Reset()
	must(t, run([]string{"init", "-db", q.db, "-key", q.key, "-org", "example", "-admin", "griff", "-password-stdin", "-token"}, &out, &bytes.Buffer{}))
	if !tokenRE.MatchString(out.String()) {
		t.Fatalf("-token printed none:\n%s", out.String())
	}
}
