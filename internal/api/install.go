package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/bundle"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
)

// Installing from the manager (0083): an AP with nothing of Aeolus gets its
// agent from the manager it will join, with one command,
//
//	wget -qO- --no-check-certificate https://<manager>:8443/install | sh
//
// These routes need no token, as enrollment needs none (0033): what they
// hand out is the manager's release of the agent, its LuCI page, and the
// manager's own certificate, none of it secret. The script checks every
// file it fetches against the manifest's SHA-256, over TLS pinned to that
// certificate once its fingerprint is checked.

// Install is what the manager hands out to an AP installing from it.
type Install struct {
	Script  []byte        // the installer, with ManagerPlaceholder where the manager's URL goes
	CertPEM []byte        // the manager's TLS certificate, which the AP pins (0033)
	LuCI    bundle.Bundle // LuCI's page for enrolling by hand
	Files   map[string][]byte
}

// ManagerPlaceholder is replaced, in the script it serves, by the URL the
// AP reached the manager at, or the one it advertises (0455).
const ManagerPlaceholder = "@MANAGER@"

// NowPlaceholder is replaced by the manager's time in Unix seconds: an AP
// whose clock no NTP server has set takes the manager's certificate for one
// not valid yet, so the installer sets such a clock first.
const NowPlaceholder = "@NOW@"

// WithInstall gives the server what it hands out at /install.
func (s *Server) WithInstall(in Install) *Server {
	s.install = &in
	return s
}

// A Host the script may name: a DNS name or an address, and a port. It goes
// into a shell script, so nothing else.
var hostRE = regexp.MustCompile(`^(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9.-]+)(:[0-9]{1,5})?$`)

// installScript answers with the installer, its manager the one it was
// fetched from, or the address the manager advertises (0455).
func (s *Server) installScript(w http.ResponseWriter, r *http.Request) {
	if s.install == nil || s.agents == nil {
		writeError(w, http.StatusNotFound, "this manager hands out no agent (it keeps no agent bundles, or was started without the installer)")
		return
	}
	if !hostRE.MatchString(r.Host) {
		writeError(w, http.StatusBadRequest, "fetch the installer by the manager's name or address")
		return
	}
	script := bytes.ReplaceAll(s.install.Script, []byte(ManagerPlaceholder), []byte(s.managerURL(r)))
	script = bytes.ReplaceAll(script, []byte(NowPlaceholder), strconv.AppendInt(nil, time.Now().Unix(), 10))
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(script)
}

// installCert answers with the manager's certificate.
func (s *Server) installCert(w http.ResponseWriter, _ *http.Request) {
	if s.install == nil || len(s.install.CertPEM) == 0 {
		writeError(w, http.StatusNotFound, "no certificate to hand out")
		return
	}
	// The one served now, where the manager has renewed it since it began
	// (0375).
	pem := s.install.CertPEM
	if s.certs != nil {
		pem = s.certs.Current().PEM
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pem)
}

// installLine is the one line a person runs on an AP, as root, to join it
// to this manager (0463): GET /v1/install/line, for anyone signed in, which
// the New APs page shows. {url, fingerprint, line, advertised}. url is the
// manager's as the AP is given it: the advertised address where it may be,
// else the one the page was reached at, which an AP must be able to reach
// too (advertised says which). The line has the installer check the
// certificate against the fingerprint, so that fetching it unchecked is
// safe. None of it is secret: the script and the certificate are handed out
// with no token. Not found where the manager hands out no agent.
func (s *Server) installLine(w http.ResponseWriter, r *http.Request, _ call) error {
	if s.install == nil || s.agents == nil || !hostRE.MatchString(r.Host) {
		return errNotFound
	}
	fp := s.fingerprint()
	if fp == "" {
		return errNotFound
	}
	url := s.managerURL(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"url":         url,
		"fingerprint": fp,
		"line":        "wget -qO- --no-check-certificate " + url + "/install | sh -s -- -f " + fp,
		"advertised":  s.advertised(),
	})
	return nil
}

// fingerprint is that of the certificate served now, or "" where there is
// none to hand out.
func (s *Server) fingerprint() string {
	if s.certs != nil {
		return s.certs.Current().Fingerprint()
	}
	block, _ := pem.Decode(s.install.CertPEM)
	if block == nil {
		return ""
	}
	sum := sha256.Sum256(block.Bytes)
	return (&managercert.Pair{SHA256: hex.EncodeToString(sum[:])}).Fingerprint()
}

// installManifest answers with what the installer puts on the AP: the
// manager's release of the agent, and LuCI's page.
func (s *Server) installManifest(w http.ResponseWriter, _ *http.Request) {
	if s.install == nil || s.agents == nil {
		writeError(w, http.StatusNotFound, "this manager hands out no agent")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.agent.Version,
		"agent":   s.agent,
		"luci":    s.install.LuCI,
	})
}

// installFile answers with one of those files, by SHA-256.
func (s *Server) installFile(w http.ResponseWriter, r *http.Request) {
	sha := r.PathValue("sha256")
	var data []byte
	switch {
	case s.install == nil || s.agents == nil:
	case bundleHas(s.agent, sha):
		d, err := s.agents.File(sha)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			writeError(w, http.StatusInternalServerError, "reading the agent's file")
			return
		}
		data = d
	case bundleHas(s.install.LuCI, sha):
		data = s.install.Files[sha]
	}
	if data == nil {
		writeError(w, http.StatusNotFound, "no such file")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}
