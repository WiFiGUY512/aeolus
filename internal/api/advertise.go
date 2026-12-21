package api

// The address APs are told to reach the manager at (0455). An AP keeps the
// URL its installer was given, and every call it makes after is to that
// URL, its TLS checked against the manager's certificate by name. Without
// an advertised address the installer is given the address the AP fetched
// it at, which is right where the AP and the manager share a network; behind
// NAT, a load balancer or a Kubernetes service, the operator says the one
// APs can reach. It is given only once the certificate served covers it, for
// an AP given a name the certificate does not hold would never be heard from.

import (
	"errors"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// DefaultPort is the port the manager serves APs on, where an advertised
// address names none.
const DefaultPort = "8443"

var dnsName = regexp.MustCompile(`^(?i)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// ParseAdvertise reads an address the manager is told to advertise: a DNS
// name or an IP address, with a port or without (8443). It gives the host
// alone, as the certificate must name it, and host:port, as a URL takes
// it. "" is none.
func ParseAdvertise(s string) (host, hostport string, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", nil
	}
	if strings.Contains(s, "/") {
		return "", "", errors.New("the advertised address is a name or an address, with a port or not, and no scheme or path: aeolus.example.com, 203.0.113.7:8443")
	}
	host, port := s, DefaultPort
	if h, p, err := net.SplitHostPort(s); err == nil {
		host, port = h, p
	} else if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		host = s[1 : len(s)-1]
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", "", errors.New("the advertised address's port is not one: " + s)
	}
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	} else if host = strings.ToLower(strings.TrimSuffix(host, ".")); len(host) > 253 || !dnsName.MatchString(host) {
		return "", "", errors.New("the advertised address is neither a DNS name nor an IP address: " + s)
	}
	return host, net.JoinHostPort(host, port), nil
}

// WithAdvertise gives the server the address APs are told to reach it at,
// host:port as ParseAdvertise gives it; "" for none.
func (s *Server) WithAdvertise(hostport string) *Server {
	s.advertise = hostport
	return s
}

// advertisedHost is the advertised address's host, as the certificate
// names it; "" where none is set.
func (s *Server) advertisedHost() string {
	if s.advertise == "" {
		return ""
	}
	h, _, err := net.SplitHostPort(s.advertise)
	if err != nil {
		return ""
	}
	return h
}

// advertised says whether APs are given the advertised address now: one is
// set, and the certificate served covers it.
func (s *Server) advertised() bool {
	h := s.advertisedHost()
	return h != "" && (s.certs == nil || s.certs.Current().Covers(h))
}

// managerURL is the manager's URL as an AP installing from it by r is
// given it: the advertised one where it may be, else the one it fetched
// the installer at.
func (s *Server) managerURL(r *http.Request) string {
	if s.advertised() {
		return "https://" + s.advertise
	}
	return "https://" + r.Host
}
