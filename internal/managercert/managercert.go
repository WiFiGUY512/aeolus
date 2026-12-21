// Package managercert keeps the manager's TLS certificate, and the one
// after it (0375). The certificate is self-signed and made for two years,
// and every AP pins it: an AP knows the manager by that certificate and no
// other. So before it ends the manager makes the next one, the APs are
// given it over the line the current one keeps, and only then is it
// served. A switch is two files' names changed and one pointer; it is
// finished at the next start where it was cut short.
package managercert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/wholefile"
)

const (
	// RenewBefore is how long before a certificate ends the next one is
	// made: the time the APs have to be given it.
	RenewBefore = 180 * 24 * time.Hour
	// SwitchBefore is how long before the current one ends the next is
	// served, once every AP holds it.
	SwitchBefore = 30 * 24 * time.Hour
	// LastBefore is how long before the current one ends the next is
	// served whoever holds it: an AP without it is lost at the end anyway.
	LastBefore = 7 * 24 * time.Hour
)

// ends is when a certificate made at now ends: two years on, under what
// every client's TLS takes of a certificate no public CA made.
func ends(now time.Time) time.Time { return now.AddDate(2, 0, 0) }

// Pair is a certificate and its key; the one before the current has no
// key here that is used.
type Pair struct {
	TLS    tls.Certificate
	Leaf   *x509.Certificate
	PEM    []byte // the certificate alone
	SHA256 string // of its DER, in hex: what an AP knows it by
}

// Fingerprint is the certificate's SHA-256 as browsers show it: AB:CD:...
func (p *Pair) Fingerprint() string {
	raw, _ := hex.DecodeString(p.SHA256)
	parts := make([]string, len(raw))
	for i, c := range raw {
		parts[i] = fmt.Sprintf("%02X", c)
	}
	return strings.Join(parts, ":")
}

// Names are the names and addresses the certificate is good for.
func (p *Pair) Names() []string {
	out := append([]string{}, p.Leaf.DNSNames...)
	for _, ip := range p.Leaf.IPAddresses {
		out = append(out, ip.String())
	}
	return out
}

// Covers says whether the certificate is good for host, a DNS name or an
// address, as an AP checks it when it calls (0455).
func (p *Pair) Covers(host string) bool {
	return host != "" && p.Leaf.VerifyHostname(host) == nil
}

// Load reads a certificate and its key.
func Load(certPath, keyPath string) (*Pair, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	c, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("%s and %s: %w", certPath, keyPath, err)
	}
	leaf, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		return nil, err
	}
	c.Leaf = leaf
	sum := sha256.Sum256(c.Certificate[0])
	return &Pair{TLS: c, Leaf: leaf, PEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate[0]}), SHA256: hex.EncodeToString(sum[:])}, nil
}

// Make writes a self-signed certificate for names and addresses, and its
// key, good from now for two years.
func Make(certPath, keyPath string, dns []string, ips []net.IP, now time.Time) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "aeolus"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              ends(now),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dns,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := wholefile.Write(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return err
	}
	return wholefile.Write(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

// Due is what a manager does about its certificate by itself at now: "",
// nothing; "renew", make the next one; "switch", serve it. ends is when
// the current one does; next, that there is a next one; held, that every
// AP that calls holds it.
func Due(now, ends time.Time, next, held bool) string {
	left := ends.Sub(now)
	switch {
	case !next && left <= RenewBefore:
		return "renew"
	case next && left <= LastBefore:
		return "switch"
	case next && held && left <= SwitchBefore:
		return "switch"
	}
	return ""
}

// Book is the manager's certificate as it is served, the next one where
// there is one, and the one before it.
type Book struct {
	mu              sync.RWMutex
	cert, key       string
	cur, next, prev *Pair
}

// LoadCert reads a certificate alone, without its key.
func LoadCert(path string) (*Pair, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("%s holds no certificate", path)
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(block.Bytes)
	return &Pair{Leaf: leaf, PEM: pem.EncodeToMemory(block), SHA256: hex.EncodeToString(sum[:])}, nil
}

// Beside is a file's name with a word put before its extension: tls.crt
// and next give tls.next.crt, where the next certificate is kept, as prev
// gives where the one before is.
func Beside(path, word string) string {
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + "." + word + ext
}

// Finish finishes a switch that was cut short, where one was: before
// anything else reads the certificate and its key, which may be one
// without the other until it has.
func Finish(certPath, keyPath string) error {
	b := &Book{cert: certPath, key: keyPath}
	if _, err := os.Stat(b.marker()); err != nil {
		return nil
	}
	if err := b.finish(); err != nil {
		return fmt.Errorf("finishing the certificate's switch: %w", err)
	}
	return nil
}

// Open reads the manager's certificate and key, and the next ones where
// they are; a switch cut short is finished first.
func Open(certPath, keyPath string) (*Book, error) {
	b := &Book{cert: certPath, key: keyPath}
	if err := Finish(certPath, keyPath); err != nil {
		return nil, err
	}
	cur, err := Load(certPath, keyPath)
	if err != nil {
		return nil, err
	}
	b.cur = cur
	if _, err := os.Stat(Beside(certPath, "next")); err == nil {
		next, err := Load(Beside(certPath, "next"), Beside(keyPath, "next"))
		if err != nil {
			return nil, fmt.Errorf("the next certificate: %w", err)
		}
		b.next = next
	}
	// The one before: kept so that a manager put back from a backup made
	// before the switch is still known. One that does not read is none.
	if prev, err := LoadCert(Beside(certPath, "prev")); err == nil && prev.SHA256 != cur.SHA256 {
		b.prev = prev
	}
	return b, nil
}

// marker is the file that says a switch of certificate is under way.
func (b *Book) marker() string { return b.cert + ".switching" }

// Get is the certificate served: tls.Config's GetCertificate.
func (b *Book) Get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return &b.cur.TLS, nil
}

// Current is the certificate served.
func (b *Book) Current() *Pair {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cur
}

// Next is the certificate after it, or nil.
func (b *Book) Next() *Pair {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.next
}

// Prev is the certificate served before the current one, while it has not
// ended, or nil: what the APs go on holding, so that a manager put back
// from a backup made before the switch is still known to them.
func (b *Book) Prev(now time.Time) *Pair {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.prev == nil || !now.Before(b.prev.Leaf.NotAfter) {
		return nil
	}
	return b.prev
}

// Forget drops the certificate served before the current one, and its
// key: the APs then let go of it, as where its key is no longer trusted.
func (b *Book) Forget() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range []string{Beside(b.cert, "prev"), Beside(b.key, "prev")} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	b.prev = nil
	return nil
}

// ErrNext and ErrNoNext refuse a next certificate made twice, and one
// served or dropped that is not there.
var (
	ErrNext   = errors.New("the next certificate is made already")
	ErrNoNext = errors.New("there is no next certificate")
)

// Renew makes the next certificate: for the names and addresses of the
// current one, and each of add it does not name yet (the address APs are
// told to use, 0455), with a key of its own.
func (b *Book) Renew(now time.Time, add ...string) (*Pair, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.next != nil {
		return nil, ErrNext
	}
	dns := append([]string{}, b.cur.Leaf.DNSNames...)
	ips := append([]net.IP{}, b.cur.Leaf.IPAddresses...)
	for _, h := range add {
		if h == "" || b.cur.Covers(h) {
			continue
		}
		if ip := net.ParseIP(h); ip != nil {
			ips = append(ips, ip)
		} else {
			dns = append(dns, h)
		}
	}
	nc, nk := Beside(b.cert, "next"), Beside(b.key, "next")
	if err := Make(nc, nk, dns, ips, now); err != nil {
		return nil, err
	}
	next, err := Load(nc, nk)
	if err != nil {
		return nil, err
	}
	b.next = next
	return next, nil
}

// Discard drops the next certificate, not yet served.
func (b *Book) Discard() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.next == nil {
		return ErrNoNext
	}
	for _, p := range []string{Beside(b.cert, "next"), Beside(b.key, "next")} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	b.next = nil
	return nil
}

// Switch serves the next certificate from now on. The one served until
// now is kept beside, as tls.prev.crt and its key.
func (b *Book) Switch() (*Pair, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.next == nil {
		return nil, ErrNoNext
	}
	// The marker says a switch began: from here to its removal, a start
	// finishes it, so a certificate is never left with another's key.
	if err := os.WriteFile(b.marker(), []byte("the next certificate takes the current one's place\n"), 0o600); err != nil {
		return nil, err
	}
	if err := b.finish(); err != nil {
		return nil, err
	}
	b.prev, b.cur, b.next = b.cur, b.next, nil
	return b.cur, nil
}

// finish does what is left of a switch: the current certificate and key
// kept as prev, the next ones given their names. Each step is done where
// its file is still there, so it may be done again.
func (b *Book) finish() error {
	for _, f := range []string{b.cert, b.key} {
		next := Beside(f, "next")
		if _, err := os.Stat(next); err != nil {
			continue // moved already
		}
		if _, err := os.Stat(f); err == nil {
			if err := os.Rename(f, Beside(f, "prev")); err != nil {
				return err
			}
		}
		if err := os.Rename(next, f); err != nil {
			return err
		}
	}
	return os.Remove(b.marker())
}
