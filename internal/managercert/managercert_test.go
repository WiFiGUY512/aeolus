package managercert

import (
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func made(t *testing.T, now time.Time) (string, string) {
	t.Helper()
	d := t.TempDir()
	cert, key := filepath.Join(d, "tls.crt"), filepath.Join(d, "tls.key")
	must(t, Make(cert, key, []string{"aeolus.example.com", "aeolus.local"}, []net.IP{net.ParseIP("192.0.2.10")}, now))
	return cert, key
}

// handshake is the certificate a client is shown, by a server that serves
// what the book gets.
func handshake(t *testing.T, b *Book) *x509.Certificate {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{GetCertificate: b.Get})
	must(t, err)
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			c.(*tls.Conn).Handshake()
			c.Close()
		}
	}()
	c, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{InsecureSkipVerify: true})
	must(t, err)
	defer c.Close()
	return c.ConnectionState().PeerCertificates[0]
}

// The next certificate is for the names of the current one, with a key of
// its own; served, the one before it is kept beside (0375).
func TestRenewAndSwitch(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	cert, key := made(t, now)
	b, err := Open(cert, key)
	must(t, err)
	first := b.Current()
	if b.Next() != nil || len(first.SHA256) != 64 || len(first.Fingerprint()) != 95 || !first.Leaf.NotAfter.Equal(now.AddDate(2, 0, 0)) {
		t.Fatalf("as made: %+v", first.Leaf)
	}
	if _, err := b.Switch(); err != ErrNoNext {
		t.Errorf("a switch with no next: %v", err)
	}
	if err := b.Discard(); err != ErrNoNext {
		t.Errorf("a discard with no next: %v", err)
	}

	later := now.AddDate(1, 7, 0)
	next, err := b.Renew(later)
	must(t, err)
	if next.SHA256 == first.SHA256 || !next.Leaf.NotAfter.Equal(later.AddDate(2, 0, 0)) {
		t.Fatalf("the next: %+v", next.Leaf)
	}
	if got, want := next.Names(), first.Names(); len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("its names %v, the current one's %v", got, want)
	}
	if next.Leaf.PublicKey.(interface{ Equal(crypto.PublicKey) bool }).Equal(first.Leaf.PublicKey) {
		t.Error("the next has the current one's key")
	}
	if _, err := b.Renew(later); err != ErrNext {
		t.Errorf("a second next: %v", err)
	}
	if got := handshake(t, b); !got.Equal(first.Leaf) {
		t.Error("the next is served before the switch")
	}
	// Opened again, both are there.
	again, err := Open(cert, key)
	must(t, err)
	if again.Current().SHA256 != first.SHA256 || again.Next() == nil || again.Next().SHA256 != next.SHA256 {
		t.Fatal("opened again, not the same two")
	}

	now2, err := b.Switch()
	must(t, err)
	if now2.SHA256 != next.SHA256 || b.Next() != nil {
		t.Fatal("after the switch")
	}
	if got := handshake(t, b); !got.Equal(next.Leaf) {
		t.Error("the old one is served after the switch")
	}
	prev, err := Load(filepath.Join(filepath.Dir(cert), "tls.prev.crt"), filepath.Join(filepath.Dir(cert), "tls.prev.key"))
	if err != nil || prev.SHA256 != first.SHA256 {
		t.Errorf("the one before is not kept: %v", err)
	}
	// The one before is held until it ends, and no longer; or until it
	// is forgotten.
	if p := b.Prev(later); p == nil || p.SHA256 != first.SHA256 {
		t.Error("the one before is not said while it lasts")
	}
	if b.Prev(first.Leaf.NotAfter) != nil {
		t.Error("the one before is said after its end")
	}
	again, err = Open(cert, key)
	must(t, err)
	if again.Current().SHA256 != next.SHA256 || again.Next() != nil || again.Prev(later) == nil || again.Prev(later).SHA256 != first.SHA256 {
		t.Error("opened after the switch")
	}
	must(t, again.Forget())
	if again.Prev(later) != nil {
		t.Error("the one before is said after it was forgotten")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(cert), "tls.prev.key")); !os.IsNotExist(err) {
		t.Error("the forgotten one's key is still there")
	}

	// A next one dropped is gone.
	third, err := b.Renew(later)
	must(t, err)
	must(t, b.Discard())
	if b.Next() != nil || b.Current().SHA256 == third.SHA256 {
		t.Error("after a discard")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(cert), "tls.next.crt")); !os.IsNotExist(err) {
		t.Error("the dropped one's file is still there")
	}
}

// A switch cut short at any step is finished at the next start, and the
// certificate is never left with another's key.
func TestSwitchCutShort(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	for step := 0; step <= 4; step++ {
		cert, key := made(t, now)
		b, err := Open(cert, key)
		must(t, err)
		next, err := b.Renew(now)
		must(t, err)
		dir := filepath.Dir(cert)
		mv := func(from, to string) { must(t, os.Rename(filepath.Join(dir, from), filepath.Join(dir, to))) }
		// The switch's steps, as far as step.
		must(t, os.WriteFile(cert+".switching", []byte("x"), 0o600))
		if step >= 1 {
			mv("tls.crt", "tls.prev.crt")
		}
		if step >= 2 {
			mv("tls.next.crt", "tls.crt")
		}
		if step >= 3 {
			mv("tls.key", "tls.prev.key")
		}
		if step >= 4 {
			mv("tls.next.key", "tls.key")
		}
		again, err := Open(cert, key)
		if err != nil {
			t.Fatalf("cut short at step %d: %v", step, err)
		}
		if again.Current().SHA256 != next.SHA256 || again.Next() != nil {
			t.Errorf("cut short at step %d: the next is not the one served", step)
		}
		if _, err := os.Stat(cert + ".switching"); !os.IsNotExist(err) {
			t.Errorf("cut short at step %d: the marker is left", step)
		}
	}
}

func TestDue(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, c := range []struct {
		left       time.Duration
		next, held bool
		want       string
	}{
		{400 * day, false, false, ""},
		{180 * day, false, false, "renew"},
		{-3 * day, false, false, "renew"},
		{170 * day, true, true, ""},
		{31 * day, true, true, ""},
		{30 * day, true, true, "switch"},
		{30 * day, true, false, ""},
		{8 * day, true, false, ""},
		{7 * day, true, false, "switch"},
		{-1 * day, true, false, "switch"},
	} {
		if got := Due(now, now.Add(c.left), c.next, c.held); got != c.want {
			t.Errorf("%v left, next %v, held %v: %q, want %q", c.left, c.next, c.held, got, c.want)
		}
	}
}

// The next certificate adds the address APs are told to use where the
// current one does not name it, and nothing it names already (0455).
func TestRenewAddsNames(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	cert, key := made(t, now)
	b, err := Open(cert, key)
	must(t, err)
	cur := b.Current()
	for host, want := range map[string]bool{"aeolus.example.com": true, "192.0.2.10": true, "AEOLUS.example.com": true,
		"wifi.example.net": false, "198.51.100.7": false, "": false} {
		if got := cur.Covers(host); got != want {
			t.Errorf("the current one covers %q: %v, want %v", host, got, want)
		}
	}
	next, err := b.Renew(now, "wifi.example.net", "198.51.100.7", "aeolus.example.com", "192.0.2.10", "")
	must(t, err)
	want := []string{"aeolus.example.com", "aeolus.local", "wifi.example.net", "192.0.2.10", "198.51.100.7"}
	if got := next.Names(); len(got) != len(want) {
		t.Fatalf("the next one's names %v, want %v", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("the next one's names %v, want %v", got, want)
			}
		}
	}
	for _, h := range []string{"wifi.example.net", "198.51.100.7", "aeolus.local"} {
		if !next.Covers(h) {
			t.Errorf("the next one does not cover %s", h)
		}
	}
}
