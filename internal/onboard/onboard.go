// Package onboard brings an OpenWrt AP to the manager from the manager's
// side (0474): it finds the devices on the manager's own networks that look
// like OpenWrt, signs in to one over SSH with a user and password a person
// gives, says what it is, and has it join. The password is used for that
// and kept nowhere.
//
// Nothing is signed in to before its host key has been shown: Find gives
// the key a device answered with, with no user or password sent, and Look
// and Join go on only where it still answers with that one.
package onboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	dialLimit  = 8 * time.Second  // to connect and sign in
	lookLimit  = 20 * time.Second // for an AP to say what it is
	putLimit   = 4 * time.Minute  // for it to fetch the agent's files
	awayLimit  = 4 * time.Minute  // how long it may not answer while it joins
	maxOutput  = 64 << 10
	maxField   = 200
	enrollTool = "/usr/libexec/aeolus-enroll"
)

// pollEvery is how often a join is asked after; a test asks sooner.
var pollEvery = 3 * time.Second

// What went wrong, where the person can do something about it.
var (
	ErrHostKey = errors.New("it answers with another SSH host key than the one shown: look for it again, and make sure it is the AP you mean")
	ErrLogin   = errors.New("it refused that user and password")
)

// NeedPort says the AP cannot tell which of its ports is the uplink.
type NeedPort struct{ Ports []string }

// Error says so, with the ports there are.
func (e *NeedPort) Error() string {
	return "it cannot tell which port is its uplink: pick one of " + strings.Join(e.Ports, ", ")
}

// Target is an AP to sign in to. HostKey is its SSH host key as an
// authorized_keys line, as Find gave it.
type Target struct {
	Addr     netip.AddrPort
	User     string
	Password string
	HostKey  string
}

// Address reads an address a person typed, with or without a port: an AP's
// on a private network, never a name and never one out on the internet,
// since a password is sent to it.
func Address(s string) (netip.AddrPort, error) {
	s = strings.TrimSpace(s)
	ap, err := netip.ParseAddrPort(s)
	if err != nil {
		a, err := netip.ParseAddr(strings.Trim(s, "[]"))
		if err != nil {
			return netip.AddrPort{}, fmt.Errorf("%q is not an IP address", s)
		}
		ap = netip.AddrPortFrom(a, 22)
	}
	a := ap.Addr().Unmap()
	if !a.IsPrivate() || a.Zone() != "" || ap.Port() == 0 {
		return netip.AddrPort{}, fmt.Errorf("%s is not an address on a private network", s)
	}
	return netip.AddrPortFrom(a, ap.Port()), nil
}

// errSeen ends a handshake once the host key is known.
var errSeen = errors.New("seen")

// HostKey is the key the SSH server at addr answers with, as an
// authorized_keys line, and what it calls itself. No user is named to it.
func HostKey(ctx context.Context, addr netip.AddrPort, limit time.Duration) (key, server string, err error) {
	return hostKey(ctx, addr, limit, nil)
}

// hostKey asks for a key of one of the types in algs, or of any.
func hostKey(ctx context.Context, addr netip.AddrPort, limit time.Duration, algs []string) (key, server string, err error) {
	conn, err := dial(ctx, addr, limit)
	if err != nil {
		return "", "", err
	}
	defer conn.Close()
	said := &banner{Conn: conn}
	_, _, _, err = ssh.NewClientConn(said, addr.String(), &ssh.ClientConfig{
		User: "root",
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			key = lineOf(k)
			return errSeen
		},
		HostKeyAlgorithms: algs,
	})
	if key == "" {
		return "", said.line(), fmt.Errorf("no SSH answer: %w", err)
	}
	return key, said.line(), nil
}

// banner keeps the first bytes a server sends: its version line.
type banner struct {
	net.Conn
	first []byte
}

// Read reads on, keeping the first bytes.
func (b *banner) Read(p []byte) (int, error) {
	n, err := b.Conn.Read(p)
	if room := 255 - len(b.first); room > 0 {
		b.first = append(b.first, p[:min(n, room)]...)
	}
	return n, err
}

// line is the server's version line, SSH-2.0-dropbear.
func (b *banner) line() string {
	l, _, _ := bytes.Cut(b.first, []byte("\n"))
	return clean(string(l))
}

func lineOf(k ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

// Fingerprint is a host key's as ssh shows it, SHA256:...; "" for no key.
func Fingerprint(line string) string {
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(k)
}

// dial connects to addr, and ends the connection with ctx or at limit.
func dial(ctx context.Context, addr netip.AddrPort, limit time.Duration) (net.Conn, error) {
	d := net.Dialer{Timeout: limit}
	conn, err := d.DialContext(ctx, "tcp", addr.String())
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(limit))
	return conn, nil
}

// login signs in to t.
func login(ctx context.Context, t Target) (*ssh.Client, error) {
	want, _, _, _, err := ssh.ParseAuthorizedKey([]byte(t.HostKey))
	if err != nil {
		return nil, errors.New("no host key to know it by: look for it first")
	}
	conn, err := dial(ctx, t.Addr, dialLimit)
	if err != nil {
		return nil, fmt.Errorf("no answer from %s", t.Addr)
	}
	other := false
	c, chans, reqs, err := ssh.NewClientConn(conn, t.Addr.String(), &ssh.ClientConfig{
		User: t.User,
		// An AP with no password set lets root in by "none", which is
		// tried before any of these.
		Auth: []ssh.AuthMethod{ssh.Password(t.Password)},
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			if !bytes.Equal(k.Marshal(), want.Marshal()) {
				other = true
				return ErrHostKey
			}
			return nil
		},
		HostKeyAlgorithms: algorithms(want.Type()),
	})
	switch {
	case err == nil:
		_ = conn.SetDeadline(time.Time{})
		return ssh.NewClient(c, chans, reqs), nil
	case other:
		err = ErrHostKey
	case strings.Contains(err.Error(), "unable to authenticate"):
		err = ErrLogin
	default:
		err = fmt.Errorf("SSH to %s: %w", t.Addr, err)
	}
	conn.Close()
	return nil, err
}

// algorithms are those that ask a server for its key of one type: a server
// with several is to answer with the one it was seen with.
func algorithms(keyType string) []string {
	if keyType == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSA}
	}
	return []string{keyType}
}

// capped keeps the last bytes written to it.
type capped struct{ b []byte }

// Write keeps p, and of what was there what still fits.
func (c *capped) Write(p []byte) (int, error) {
	c.b = append(c.b, p...)
	if over := len(c.b) - maxOutput; over > 0 {
		c.b = append(c.b[:0], c.b[over:]...)
	}
	return len(p), nil
}

// run runs a command on the AP, giving it in on its stdin, and returns what
// it printed, stdout and stderr apart.
func run(ctx context.Context, c *ssh.Client, command string, in io.Reader, limit time.Duration) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	// A connection that stopped answering holds NewSession for ever: the
	// time limit covers that too, by closing the client.
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	s, err := c.NewSession()
	if err != nil {
		return "", "", err
	}
	defer s.Close()
	var out, bad capped
	s.Stdin, s.Stdout, s.Stderr = in, &out, &bad
	err = s.Run(command)
	if ctx.Err() != nil {
		err = fmt.Errorf("no answer within %s", limit)
	}
	return string(out.b), string(bad.b), err
}

// AP is what an AP says it is.
type AP struct {
	Board       string `json:"board"`
	Model       string `json:"model"`
	Release     string `json:"release"`
	Description string `json:"description"`
	Revision    string `json:"revision"`
	Target      string `json:"target"`
	Kernel      string `json:"kernel"` // its kernel package's version, which feeds are named by (0171)
	Build       string `json:"build"`  // the port build's tag (0260); "" for OpenWrt's own images
	Manager     string `json:"manager"`
	Enrolled    bool   `json:"enrolled"`
	NoPassword  bool   `json:"no_password"` // root has none
	// MACs are its own addresses, which it enrolls as one of.
	MACs []string `json:"macs"`
	// Stop says why it cannot join as it is; "" where it can.
	Stop string `json:"stop"`
}

// lookScript prints what AP holds, a name=value a line. It only reads.
const lookScript = `
say() { printf '%s=%s\n' "$1" "$(printf %s "$2" | tr '\n\r' '  ')"; }
say uid "$(id -u)"
[ -f /etc/openwrt_release ] || exit 0
. /etc/openwrt_release
say release "$DISTRIB_RELEASE"
say description "$DISTRIB_DESCRIPTION"
say revision "$DISTRIB_REVISION"
say target "$DISTRIB_TARGET"
say board "$(cat /tmp/sysinfo/board_name 2>/dev/null)"
say model "$(cat /tmp/sysinfo/model 2>/dev/null)"
say kernel "$(awk '/^P:kernel$/ { k = 1; next } k && /^V:/ { print substr($0, 3); exit } /^$/ { k = 0 }' /lib/apk/db/installed 2>/dev/null)"
say build "$(sed -n 's/^OPENWRT_RELEASE=.*(arista \(v[0-9][^ )]*\)).*/\1/p' /etc/os-release 2>/dev/null | head -n 1)"
say ucode "$(command -v ucode)"
say manager "$(uci -q get aeolus.agent.url)"
[ -s /etc/aeolus/token ] && say enrolled yes
say macs "$(cat /sys/class/net/*/address 2>/dev/null | sort -u | head -n 64 | tr '\n' ' ')"
grep -q '^root::' /etc/shadow 2>/dev/null && say nopassword yes
exit 0
`

// old is a release before 24.10, whose feeds lack modules the agent needs
// (0083).
var old = regexp.MustCompile(`^(1[0-9]|2[0-3])\.`)

// Look signs in to an AP and reads what it is.
func Look(ctx context.Context, t Target) (AP, error) {
	c, err := login(ctx, t)
	if err != nil {
		return AP{}, err
	}
	defer c.Close()
	return look(ctx, c)
}

func look(ctx context.Context, c *ssh.Client) (AP, error) {
	out, _, err := run(ctx, c, "sh -s", strings.NewReader(lookScript), lookLimit)
	if err != nil {
		return AP{}, fmt.Errorf("it did not say what it is: %w", err)
	}
	f := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			f[k] = clean(v)
			if k == "macs" { // longer than a line of text
				f[k] = v
			}
		}
	}
	ap := AP{Board: f["board"], Model: f["model"], Release: f["release"], Description: f["description"],
		Revision: f["revision"], Target: f["target"],
		Kernel: f["kernel"], Build: f["build"], Manager: f["manager"], Enrolled: f["enrolled"] == "yes", NoPassword: f["nopassword"] == "yes", MACs: macs(f["macs"])}
	switch {
	case ap.Release == "":
		ap.Stop = "it does not run OpenWrt"
	case f["uid"] != "0":
		ap.Stop = "that user is not root on it"
	case old.MatchString(ap.Release):
		ap.Stop = "it runs OpenWrt " + ap.Release + ": Aeolus needs 24.10 or later"
	case f["ucode"] == "":
		ap.Stop = "its OpenWrt has no ucode, which the agent is written in"
	}
	return ap, nil
}

// macs are the addresses in a list an AP gave, those a device can have.
func macs(s string) []string {
	out := []string{}
	for _, m := range strings.Fields(s) {
		if hw, err := net.ParseMAC(m); err == nil && len(hw) == 6 && hw[0]&1 == 0 && m != "00:00:00:00:00:00" && len(out) < 64 {
			out = append(out, hw.String())
		}
	}
	return out
}

// clean is one line an AP said, short and with nothing but text in it.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == '\uFFFD' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if r := []rune(s); len(r) > maxField {
		s = string(r[:maxField])
	}
	return strings.TrimSpace(s)
}

// Manager is what an AP joins: the manager's URL as the AP reaches it, its
// certificate's fingerprint, and the installer it serves (0083).
type Manager struct {
	URL         string
	Fingerprint string
	Script      []byte
}

var (
	urlOK  = regexp.MustCompile(`^https://[A-Za-z0-9.:\[\]-]+$`)
	fpOK   = regexp.MustCompile(`^[0-9A-Fa-f:]{64,95}$`)
	portOK = regexp.MustCompile(`^[A-Za-z0-9._-]{1,15}$`)
)

// enrollStatus is what aeolus-enroll status says.
type enrollStatus struct {
	Job   string `json:"job"`
	Log   string `json:"log"`
	Guess string `json:"guess"`
}

// Join has an AP join m, its uplink port the one named, or the one it finds
// where port is "". The installer puts the agent's files there; then the AP
// joins by itself, so that a connection lost on the way does not stop it,
// and Join follows it, to another address too, which t then has. say is told
// each step, and the AP's own log.
func Join(ctx context.Context, t *Target, m Manager, port string, say func(step, log string)) error {
	if !urlOK.MatchString(m.URL) || !fpOK.MatchString(m.Fingerprint) || (port != "" && !portOK.MatchString(port)) {
		return errors.New("the manager's address, its fingerprint or the port's name is not one")
	}
	say("signing in", "")
	c, err := login(ctx, *t)
	if err != nil {
		return err
	}
	defer func() { c.Close() }()
	ap, err := look(ctx, c)
	switch {
	case err != nil:
		return err
	case ap.Stop != "":
		return errors.New(ap.Stop)
	case ap.Enrolled && ap.Manager != "" && ap.Manager != m.URL:
		return fmt.Errorf("it has joined another manager, %s: take it off that one first, with aeolus-setup remove on the AP", ap.Manager)
	}

	say("installing the agent", "")
	out, bad, err := run(ctx, c, "sh -s -- -n -f "+m.Fingerprint, bytes.NewReader(m.Script), putLimit)
	log := tidy(out + bad)
	if err != nil {
		say("installing the agent", log)
		return fmt.Errorf("the agent could not be installed: %s", lastLine(log, err))
	}

	if port == "" {
		st, err := status(ctx, c)
		if err != nil {
			return err
		}
		if st.Guess == "" {
			return &NeedPort{Ports: ports(ctx, c)}
		}
		port = st.Guess
	}
	say("joining", log)
	if _, bad, err := run(ctx, c, enrollTool+" start "+m.URL+" "+m.Fingerprint+" "+port, nil, lookLimit); err != nil {
		return fmt.Errorf("it did not begin to join: %s", lastLine(tidy(bad), err))
	}
	return follow(ctx, &c, t, func(l string) { say("joining", tidy(log+"\n"+l)) })
}

// follow waits for the AP to have joined, signing in again where the
// connection is lost.
func follow(ctx context.Context, c **ssh.Client, t *Target, say func(log string)) error {
	w := &away{t: t, since: time.Now()}
	for {
		select {
		case <-ctx.Done():
			return errors.New("it did not finish joining in time")
		case <-time.After(pollEvery):
		}
		st, err := status(ctx, *c)
		if err != nil {
			if time.Since(w.since) > awayLimit {
				return errors.New("it stopped answering while it joined")
			}
			(*c).Close()
			again, err := w.login(ctx)
			if errors.Is(err, ErrHostKey) || errors.Is(err, ErrLogin) {
				return err
			}
			if err == nil {
				*c = again
			}
			continue
		}
		w.since = time.Now()
		say(st.Log)
		switch st.Job {
		case "done":
			return nil
		case "failed":
			return fmt.Errorf("it could not join: %s", lastLine(tidy(st.Log), nil))
		case "none":
			return errors.New("it restarted while it joined: try again")
		}
	}
}

func status(ctx context.Context, c *ssh.Client) (enrollStatus, error) {
	var st enrollStatus
	out, _, err := run(ctx, c, enrollTool+" status", nil, lookLimit)
	if err != nil {
		return st, fmt.Errorf("it did not say how the join stands: %w", err)
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		return st, errors.New("it did not say how the join stands")
	}
	return st, nil
}

// ports are the ports an AP says its uplink can be.
func ports(ctx context.Context, c *ssh.Client) []string {
	var said struct {
		Ports []string `json:"ports"`
	}
	out, _, err := run(ctx, c, enrollTool+" ports", nil, lookLimit)
	if err != nil || json.Unmarshal([]byte(out), &said) != nil {
		return nil
	}
	ok := []string{}
	for _, p := range said.Ports {
		if portOK.MatchString(p) && len(ok) < 64 {
			ok = append(ok, p)
		}
	}
	return ok
}

// tidy is an AP's log as a page may show it: its lines, each clean.
func tidy(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = clean(l); l != "" {
			out = append(out, l)
		}
	}
	if len(out) > 60 {
		out = out[len(out)-60:]
	}
	return strings.Join(out, "\n")
}

// lastLine is the last line of a log, where a script says why it stopped;
// err where it said nothing.
func lastLine(log string, err error) string {
	if l := log[strings.LastIndex(log, "\n")+1:]; l != "" {
		return l
	}
	if err != nil {
		return err.Error()
	}
	return "it did not say why"
}

// HostPort is an address as a person reads it: with its port only where
// that is not SSH's own.
func HostPort(a netip.AddrPort) string {
	if a.Port() == 22 {
		return a.Addr().String()
	}
	return net.JoinHostPort(a.Addr().String(), strconv.Itoa(int(a.Port())))
}
