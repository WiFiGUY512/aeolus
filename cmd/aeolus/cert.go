package main

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/managercert"
)

// ensureCert makes a self-signed certificate and key when the files do not
// exist yet, as the one that renews it does (managercert.Make, 0375): for
// the hosts given, the host's own name and localhost. Clients pin it until
// the manager gets a certificate from a CA; how APs trust the manager is
// decided with enrollment (M4).
func ensureCert(certPath, keyPath string, hosts []string, now time.Time) error {
	_, certErr := os.Stat(certPath)
	_, keyErr := os.Stat(keyPath)
	if certErr == nil && keyErr == nil {
		return nil
	}
	if certErr == nil || keyErr == nil {
		return errors.New("only one of the TLS certificate and key exists; remove it or supply both")
	}

	if name, err := os.Hostname(); err == nil {
		hosts = append(hosts, name)
	}
	hosts = append(hosts, "localhost", "127.0.0.1", "::1")
	var names []string
	var addresses []net.IP
	seen := map[string]bool{}
	for _, h := range hosts {
		if seen[h] {
			continue
		}
		seen[h] = true
		if ip := net.ParseIP(h); ip != nil {
			addresses = append(addresses, ip)
		} else {
			names = append(names, h)
		}
	}
	return managercert.Make(certPath, keyPath, names, addresses, now)
}

// fingerprint is a certificate's SHA-256, of its DER, as browsers show it:
// AB:CD:... A person checks it when joining an AP by hand (0083).
func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	var b strings.Builder
	for i, c := range sum {
		if i > 0 {
			b.WriteByte(':')
		}
		fmt.Fprintf(&b, "%02X", c)
	}
	return b.String()
}

// runFingerprint prints the fingerprint of the manager's certificate, the
// one aeolus-enroll and LuCI's Aeolus page show on an AP (0083). With
// -covers, it fails where the certificate does not name that host, as the
// installer asks of the address APs are told to use (0455).
func runFingerprint(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("fingerprint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	certPath := fs.String("cert", "/etc/aeolus/tls.crt", "TLS certificate")
	covers := fs.String("covers", "", "fail where the certificate does not name this host, a DNS name or an IP address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	data, err := os.ReadFile(*certPath)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return fmt.Errorf("%s holds no certificate", *certPath)
	}
	fmt.Fprintln(stdout, fingerprint(block.Bytes))
	if *covers != "" {
		leaf, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return err
		}
		if leaf.VerifyHostname(*covers) != nil {
			return fmt.Errorf("the certificate does not name %s", *covers)
		}
	}
	return nil
}
