package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"reflect"
	"testing"
	"time"
)

// certAsItWas is the certificate ensureCert made before it asked
// managercert.Make for it (0375, consolidation S1): its own template,
// signed by a key of its own, as that code wrote it.
func certAsItWas(t *testing.T, hosts []string, now time.Time) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(t, err)
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	must(t, err)
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "aeolus"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(2, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	if name, err := os.Hostname(); err == nil {
		hosts = append(hosts, name)
	}
	hosts = append(hosts, "localhost", "127.0.0.1", "::1")
	seen := map[string]bool{}
	for _, h := range hosts {
		if seen[h] {
			continue
		}
		seen[h] = true
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	must(t, err)
	cert, err := x509.ParseCertificate(der)
	must(t, err)
	return cert
}

// The certificate a first start makes is, in every field but its key, its
// serial and its signature, the one it made before managercert.Make made
// it: the same names and addresses in the same order, the same dates for
// the same moment, the same uses, the same kind of key. Its key is written
// for its owner alone.
func TestEnsureCertIsAsItWas(t *testing.T) {
	now := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	for _, hosts := range [][]string{nil, {"manager.example", "192.0.2.10"}, {"192.0.2.10", "manager.example", "192.0.2.10", "fd00::1", "manager.example"}} {
		p := newPaths(t)
		must(t, ensureCert(p.cert, p.tlsKey, append([]string{}, hosts...), now))
		raw, err := os.ReadFile(p.cert)
		must(t, err)
		block, _ := pem.Decode(raw)
		got, err := x509.ParseCertificate(block.Bytes)
		must(t, err)
		want := certAsItWas(t, append([]string{}, hosts...), now)

		ips := func(c *x509.Certificate) []string {
			var out []string
			for _, ip := range c.IPAddresses {
				out = append(out, ip.String())
			}
			return out
		}
		curve := func(c *x509.Certificate) string {
			k, ok := c.PublicKey.(*ecdsa.PublicKey)
			if !ok {
				return "not ECDSA"
			}
			return k.Curve.Params().Name
		}
		for _, f := range []struct {
			what      string
			got, want any
		}{
			{"version", got.Version, want.Version},
			{"subject", got.Subject.String(), want.Subject.String()},
			{"issuer", got.Issuer.String(), want.Issuer.String()},
			{"not before", got.NotBefore, want.NotBefore},
			{"not after", got.NotAfter, want.NotAfter},
			{"key usage", got.KeyUsage, want.KeyUsage},
			{"extended key usage", got.ExtKeyUsage, want.ExtKeyUsage},
			{"unknown extended key usage", got.UnknownExtKeyUsage, want.UnknownExtKeyUsage},
			{"basic constraints valid", got.BasicConstraintsValid, want.BasicConstraintsValid},
			{"is a CA", got.IsCA, want.IsCA},
			{"path length", []int{got.MaxPathLen, b2i(got.MaxPathLenZero)}, []int{want.MaxPathLen, b2i(want.MaxPathLenZero)}},
			{"DNS names", got.DNSNames, want.DNSNames},
			{"IP addresses", ips(got), ips(want)},
			{"email addresses", got.EmailAddresses, want.EmailAddresses},
			{"URIs", len(got.URIs), len(want.URIs)},
			{"signature algorithm", got.SignatureAlgorithm, want.SignatureAlgorithm},
			{"public key algorithm", got.PublicKeyAlgorithm, want.PublicKeyAlgorithm},
			{"curve", curve(got), curve(want)},
			{"extensions", len(got.Extensions), len(want.Extensions)},
		} {
			if !reflect.DeepEqual(f.got, f.want) {
				t.Errorf("hosts %v: %s is %v, and was %v", hosts, f.what, f.got, f.want)
			}
		}
		if got.SerialNumber.Cmp(want.SerialNumber) == 0 {
			t.Errorf("hosts %v: two certificates have one serial", hosts)
		}
		// Its key is its owner's alone to read, and nothing is left half
		// written beside either file.
		if st, err := os.Stat(p.tlsKey); err != nil || (st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/') {
			t.Errorf("hosts %v: the key: %v, mode %v", hosts, err, st.Mode())
		}
		for _, f := range []string{p.cert, p.tlsKey} {
			if _, err := os.Stat(f + ".new"); err == nil {
				t.Errorf("hosts %v: %s.new is left", hosts, f)
			}
		}
	}
}

// b2i is 1 for true.
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
