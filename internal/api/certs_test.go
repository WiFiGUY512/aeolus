package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/managercert"
)

// certified gives the fixture's manager a certificate of its own to
// renew, made at made.
func (f *fixture) certified(made time.Time) *managercert.Book {
	f.t.Helper()
	cert, key := filepath.Join(f.dir, "tls.crt"), filepath.Join(f.dir, "tls.key")
	must(f.t, managercert.Make(cert, key, []string{"aeolus.example.com"}, []net.IP{net.ParseIP("192.0.2.10")}, made))
	b, err := managercert.Open(cert, key)
	must(f.t, err)
	f.api.WithCerts(b)
	return b
}

// polled is what the manager says of its certificates on an AP's poll.
func (f *fixture) polled(token string) string {
	f.t.Helper()
	code, head, _ := f.apDo("GET", "/v1/ap/config", token, nil, nil)
	if code != 200 {
		f.t.Fatalf("poll: %d", code)
	}
	return head.Get(CertsHeader)
}

// holds has an AP say, in a state report, which certificates it holds.
func (f *fixture) holds(token string, version float64, sums ...string) {
	f.t.Helper()
	if code, _, b := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60, "manager_certs": sums}, nil); code != 200 {
		f.t.Fatalf("state: %d %v", code, b)
	}
}

// The renewal of the manager's certificate, by hand (0375): the next one
// made, the APs told of it and handed it, its switch refused while an AP
// that calls does not hold it, and the one before held after.
func TestCertificateRenewedByHand(t *testing.T) {
	f := newFixture(t)
	_, token, version := f.adopted()
	book := f.certified(time.Now())
	first := book.Current().SHA256

	if code, _ := f.do("GET", "/v1/system/certificate", "claude", nil); code != 404 {
		t.Errorf("an operator reads the certificate: %d", code)
	}
	code, view := f.do("GET", "/v1/system/certificate", "griff", nil)
	cur, _ := view["current"].(map[string]any)
	if code != 200 || cur["sha256"] != first || view["next"] != nil || len(cur["fingerprint"].(string)) != 95 {
		t.Fatalf("as made: %d %v", code, view)
	}
	if got := f.polled(token); got != "cur:"+first {
		t.Errorf("the AP is told %q", got)
	}
	if code, _ := f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "switch"}); code != 409 {
		t.Errorf("a switch with no next: %d", code)
	}
	if code, _ := f.do("POST", "/v1/system/certificate", "claude", map[string]any{"action": "renew"}); code != 404 {
		t.Errorf("an operator renews: %d", code)
	}

	code, view = f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "renew"})
	next, _ := view["next"].(map[string]any)
	if code != 200 || next == nil || next["sha256"] == first || view["aps"] != float64(1) || view["hold"] != float64(0) || len(view["lacking"].([]any)) != 1 {
		t.Fatalf("renewed: %d %v", code, view)
	}
	second := next["sha256"].(string)
	if got := f.polled(token); got != "cur:"+first+",next:"+second {
		t.Errorf("the AP is told %q", got)
	}
	// The AP is handed the next one, and it is the one named.
	req, _ := http.NewRequest("GET", f.url+"/v1/ap/cert/"+second, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	must(t, err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	block, _ := pem.Decode(body)
	if resp.StatusCode != 200 || block == nil {
		t.Fatalf("the next one, fetched: %d %s", resp.StatusCode, body)
	}
	if sum := sha256.Sum256(block.Bytes); hex.EncodeToString(sum[:]) != second {
		t.Error("what is handed out is not the one named")
	}
	for _, other := range []string{strings.Repeat("0", 64), "x", first[:60]} {
		if code, _, _ := f.apDo("GET", "/v1/ap/cert/"+other, token, nil, nil); code != 404 {
			t.Errorf("a certificate there is none of (%s): %d", other, code)
		}
	}
	if code, _, _ := f.apDo("GET", "/v1/ap/cert/"+second, "", nil, nil); code == 200 {
		t.Error("handed out to no AP")
	}

	// The AP does not hold it yet: no switch, unless forced.
	code, refused := f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "switch"})
	if code != 409 || !strings.Contains(refused["error"].(string), "do not hold the next certificate") {
		t.Errorf("a switch an AP is not ready for: %d %v", code, refused)
	}
	f.holds(token, version, first)
	if code, _ := f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "switch"}); code != 409 {
		t.Errorf("a switch while the AP holds the current one alone: %d", code)
	}
	f.holds(token, version, first, second)
	code, view = f.do("GET", "/v1/system/certificate", "griff", nil)
	if code != 200 || view["hold"] != float64(1) || len(view["lacking"].([]any)) != 0 {
		t.Fatalf("held: %d %v", code, view)
	}
	code, view = f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "switch"})
	cur, _ = view["current"].(map[string]any)
	prev, _ := view["previous"].(map[string]any)
	if code != 200 || cur["sha256"] != second || view["next"] != nil || prev == nil || prev["sha256"] != first {
		t.Fatalf("switched: %d %v", code, view)
	}
	if got := f.polled(token); got != "cur:"+second+",prev:"+first {
		t.Errorf("the AP is told %q", got)
	}
	if code, _ := f.raw("/v1/ap/cert/"+first, token); code != 200 {
		t.Errorf("the one before is not handed out: %d", code)
	}

	// The one before forgotten, the APs let go of it.
	if code, _ := f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "forget"}); code != 200 {
		t.Errorf("forget: %d", code)
	}
	if got := f.polled(token); got != "cur:"+second {
		t.Errorf("the AP is told %q", got)
	}
	// A next one dropped.
	f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "renew"})
	if code, view := f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "discard"}); code != 200 || view["next"] != nil {
		t.Errorf("discard: %d %v", code, view)
	}
	if code, _ := f.do("POST", "/v1/system/certificate", "griff", map[string]any{"action": "burn"}); code != 400 {
		t.Errorf("an action there is none of: %d", code)
	}
}

// By itself (0375): the next one made half a year before the current one
// ends; served a month before, once every AP that calls holds it; and the
// alert while one does not.
func TestCertificateRenewedByItself(t *testing.T) {
	f := newFixture(t)
	_, token, version := f.adopted()
	// One that ends in 20 days.
	book := f.certified(time.Now().AddDate(-2, 0, 20))
	first := book.Current().SHA256
	look := func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		f.api.Certificates(ctx, time.Hour)
	}
	alert := func(as string) map[string]any {
		_, body := f.do("GET", "/v1/alerts", as, nil)
		for _, a := range body["alerts"].([]any) {
			if m := a.(map[string]any); m["kind"] == "certificate-ends" {
				return m
			}
		}
		return nil
	}
	// Not made yet, and it ends within the month: said.
	if a := alert("griff"); a == nil || a["severity"] != "warning" || !strings.Contains(a["message"].(string), "the next one is not made") {
		t.Errorf("before the first look: %v", a)
	}
	look()
	next := book.Next()
	if next == nil || book.Current().SHA256 != first {
		t.Fatal("the next one is not made by itself")
	}
	// The AP does not hold it: not served, and said, to the admin alone.
	look()
	if book.Current().SHA256 != first {
		t.Fatal("served before the AP held it")
	}
	if a := alert("griff"); a == nil || a["ap"] != "example" || !strings.Contains(a["message"].(string), "do not hold the next one yet") {
		t.Errorf("while the AP lacks it: %v", a)
	}
	if a := alert("claude"); a != nil {
		t.Errorf("an operator is told of the manager's certificate: %v", a)
	}
	f.holds(token, version, first, next.SHA256)
	if a := alert("griff"); a != nil {
		t.Errorf("once every AP holds it: %v", a)
	}
	look()
	if book.Current().SHA256 != next.SHA256 || book.Next() != nil {
		t.Fatal("not served once every AP held it")
	}
	if got := f.polled(token); got != "cur:"+next.SHA256+",prev:"+first {
		t.Errorf("the AP is told %q", got)
	}
	// A certificate with years left: nothing by itself, and no alert.
	g := newFixture(t)
	fresh := g.certified(time.Now())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g.api.Certificates(ctx, time.Hour)
	if fresh.Next() != nil {
		t.Error("a certificate with two years left was renewed")
	}
}
