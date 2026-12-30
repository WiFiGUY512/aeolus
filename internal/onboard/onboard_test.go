package onboard

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// fakeAP is an SSH server that answers each command as an AP would. It
// keeps the passwords and commands it was given.
type fakeAP struct {
	addr     netip.AddrPort
	password string // "" lets root in with none
	answer   func(cmd, in string) (out string, code uint32, drop bool)

	mu     sync.Mutex
	tried  []string
	ran    []string
	logins int
}

func serve(t *testing.T, password string, answer func(cmd, in string) (string, uint32, bool)) *fakeAP {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	key, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeAP{password: password, answer: answer}
	cfg := &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-dropbear",
		NoClientAuth:  password == "",
		PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.tried = append(f.tried, string(p))
			if string(p) == f.password {
				return nil, nil
			}
			return nil, errors.New("no")
		},
	}
	cfg.AddHostKey(key)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f.addr = netip.MustParseAddrPort(ln.Addr().String())
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go f.speak(nc, cfg)
		}
	}()
	return f
}

func (f *fakeAP) speak(nc net.Conn, cfg *ssh.ServerConfig) {
	defer nc.Close()
	_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	f.mu.Lock()
	f.logins++
	f.mu.Unlock()
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		ch, creqs, err := nch.Accept()
		if err != nil {
			return
		}
		go func() {
			defer ch.Close()
			for r := range creqs {
				if r.Type != "exec" {
					_ = r.Reply(false, nil)
					continue
				}
				var c struct{ Command string }
				_ = ssh.Unmarshal(r.Payload, &c)
				_ = r.Reply(true, nil)
				in := ""
				if strings.HasPrefix(c.Command, "sh -s") || strings.HasPrefix(c.Command, "cat >") {
					b, _ := io.ReadAll(ch)
					in = string(b)
				}
				f.mu.Lock()
				f.ran = append(f.ran, c.Command)
				f.mu.Unlock()
				out, code, drop := f.answer(c.Command, in)
				if drop {
					nc.Close()
					return
				}
				_, _ = io.WriteString(ch, out)
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{code}))
				return
			}
		}()
	}
}

func (f *fakeAP) target(t *testing.T, password string) Target {
	t.Helper()
	key, server, err := HostKey(context.Background(), f.addr, 5*time.Second)
	if err != nil || server != "SSH-2.0-dropbear" || !strings.HasPrefix(Fingerprint(key), "SHA256:") {
		t.Fatalf("the host key: %q %q %v", key, server, err)
	}
	return Target{Addr: f.addr, User: "root", Password: password, HostKey: key}
}

const fresh = "uid=0\nrelease=SNAPSHOT\ndescription=OpenWrt SNAPSHOT (arista v2026.10.17.1-274-g611f42c)\nboard=arista,c-260\nmodel=Arista C-260\nkernel=6.18.64-r1\nbuild=v2026.10.17.1-274-g611f42c\nucode=/usr/bin/ucode\n"

func TestLook(t *testing.T) {
	said := fresh
	f := serve(t, "right", func(string, string) (string, uint32, bool) { return said, 0, false })
	tg := f.target(t, "right")
	if len(f.tried) != 0 {
		t.Fatalf("a password was sent for the host key: %q", f.tried)
	}
	ap, err := Look(context.Background(), tg)
	if err != nil || ap.Model != "Arista C-260" || ap.Build != "v2026.10.17.1-274-g611f42c" || ap.Stop != "" || ap.Enrolled {
		t.Fatalf("%+v %v", ap, err)
	}
	for _, c := range []struct{ said, stop string }{
		{"uid=0\n", "does not run OpenWrt"},
		{strings.Replace(fresh, "uid=0", "uid=1000", 1), "not root"},
		{strings.Replace(fresh, "SNAPSHOT", "23.05.3", 1), "24.10 or later"},
		{strings.Replace(fresh, "ucode=/usr/bin/ucode", "ucode=", 1), "no ucode"},
	} {
		said = c.said
		if ap, err := Look(context.Background(), tg); err != nil || !strings.Contains(ap.Stop, c.stop) {
			t.Errorf("want %q: %+v %v", c.stop, ap, err)
		}
	}
	tg.Password = "wrong"
	if _, err := Look(context.Background(), tg); !errors.Is(err, ErrLogin) {
		t.Errorf("a wrong password: %v", err)
	}
}

// A device that answers with another key than the one shown is given no
// password.
func TestNoPasswordForAnotherKey(t *testing.T) {
	say := func(string, string) (string, uint32, bool) { return fresh, 0, false }
	a, b := serve(t, "x", say), serve(t, "x", say)
	tg := a.target(t, "secret")
	tg.Addr = b.addr
	if _, err := Look(context.Background(), tg); !errors.Is(err, ErrHostKey) {
		t.Fatalf("%v", err)
	}
	if len(b.tried) != 0 {
		t.Fatalf("it was sent %q", b.tried)
	}
}

func TestJoin(t *testing.T) {
	defer func(d time.Duration) { pollEvery = d }(pollEvery)
	pollEvery = 20 * time.Millisecond
	m := Manager{URL: "https://192.168.1.2:8443", Fingerprint: strings.Repeat("ab", 32), Script: []byte("the installer")}
	type ap struct {
		look, status []string
		install      uint32
	}
	try := func(t *testing.T, password string, a ap, port string) (*fakeAP, error) {
		var mu sync.Mutex
		next := func(l *[]string) string {
			mu.Lock()
			defer mu.Unlock()
			v := (*l)[0]
			if len(*l) > 1 {
				*l = (*l)[1:]
			}
			return v
		}
		f := serve(t, password, func(cmd, in string) (string, uint32, bool) {
			switch {
			case cmd == "sh -s":
				return next(&a.look), 0, false
			case strings.HasPrefix(cmd, "sh -s -- -n -f "):
				if in != "the installer" {
					t.Errorf("the installer it got: %q", in)
				}
				return "aeolus install: it says why\n", a.install, false
			case strings.HasSuffix(cmd, " ports"):
				return `{"ports":["lan1","lan2","$(reboot)"]}`, 0, false
			case strings.HasSuffix(cmd, " status"):
				s := next(&a.status)
				return s, 0, s == "drop"
			}
			return "", 0, false
		})
		at := f.target(t, password)
		return f, Join(context.Background(), &at, m, port, func(string, string) {})
	}
	idle, running, done := `{"job":"none","guess":"lan1"}`, `{"job":"running","log":"joining"}`, `{"job":"done"}`

	t.Run("no password, and the connection lost on the way", func(t *testing.T) {
		f, err := try(t, "", ap{look: []string{fresh}, status: []string{idle, running, "drop", running, done}}, "")
		if err != nil {
			t.Fatal(err)
		}
		if want := enrollTool + " start " + m.URL + " " + m.Fingerprint + " lan1"; !strings.Contains(strings.Join(f.ran, "\n"), want) {
			t.Errorf("it ran %q", f.ran)
		}
		if f.logins != 2 {
			t.Errorf("signed in %d times", f.logins)
		}
	})
	t.Run("which port is not known", func(t *testing.T) {
		_, err := try(t, "x", ap{look: []string{fresh}, status: []string{`{"job":"none","guess":""}`}}, "")
		var need *NeedPort
		if !errors.As(err, &need) || strings.Join(need.Ports, " ") != "lan1 lan2" {
			t.Fatalf("%v", err)
		}
	})
	t.Run("the port named", func(t *testing.T) {
		f, err := try(t, "x", ap{look: []string{fresh}, status: []string{done}}, "lan2")
		if err != nil || !strings.HasSuffix(f.ran[2], " lan2") {
			t.Fatalf("%v %q", err, f.ran)
		}
	})
	t.Run("the join fails", func(t *testing.T) {
		_, err := try(t, "x", ap{look: []string{fresh}, status: []string{idle, `{"job":"failed","log":"one\nno packages"}`}}, "")
		if err == nil || !strings.HasSuffix(err.Error(), "no packages") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("the installer fails", func(t *testing.T) {
		_, err := try(t, "x", ap{look: []string{fresh}, install: 1}, "")
		if err == nil || !strings.HasSuffix(err.Error(), "it says why") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("another manager's", func(t *testing.T) {
		f, err := try(t, "x", ap{look: []string{fresh + "manager=https://192.168.1.9:8443\nenrolled=yes\n"}}, "")
		if err == nil || !strings.Contains(err.Error(), "another manager") || len(f.ran) != 1 {
			t.Fatalf("%v %q", err, f.ran)
		}
	})
	t.Run("a port that is no port's name", func(t *testing.T) {
		if err := Join(context.Background(), &Target{}, m, "lan1;reboot", nil); err == nil {
			t.Fatal("taken")
		}
	})
}

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.20": "192.168.1.20:22", " 10.0.0.5:2222 ": "10.0.0.5:2222", "fd00::5": "[fd00::5]:22", "::ffff:10.0.0.5": "10.0.0.5:22",
		"8.8.8.8": "", "127.0.0.1": "", "ap.lan": "", "192.168.1.20:0": "", "fe80::1%eth0": "", "": "",
	} {
		got, err := Address(in)
		if (err != nil) != (want == "") || (want != "" && got.String() != want) {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
}

func TestNetwork(t *testing.T) {
	for in, want := range map[string]string{
		" 192.168.5.7/24 ": "192.168.5.0/24", "10.1.5.0/22": "10.1.4.0/22", "172.16.0.0/30": "172.16.0.0/30",
		"10.0.0.0/8": "", "10.1.0.0/21": "", "192.168.1.1/32": "", "8.8.8.0/24": "", "fd00::/120": "", "192.168.5/24": "", "": "",
	} {
		got, err := Network(in)
		if (err != nil) != (want == "") || (want != "" && got.String() != want) {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
}

// The networks told stand for the manager's own (0474): in a container its own
// are the container host's, with no AP on them.
func TestTold(t *testing.T) {
	told, err := Told(" 192.168.7.5/24, 10.1.2.3/8,,127.0.0.1/8,fd00::1/64 ")
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, p := range Networks(told, []netip.Addr{netip.MustParseAddr("10.3.0.8")}) {
		s = append(s, p.String())
	}
	if got := strings.Join(s, " "); got != "192.168.7.0/24 10.1.2.0/24 10.3.0.0/24" {
		t.Errorf("%s", got)
	}
	if told, err := Told(""); err != nil || told != nil {
		t.Errorf("none told: %v %v", told, err)
	}
	for _, bad := range []string{"192.168.7.5", "lan", "192.168.7.0/24 10.0.0.0/24"} {
		if _, err := Told(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestSearched(t *testing.T) {
	var ps []netip.Prefix
	for _, s := range []string{"127.0.0.1/8", "192.168.1.2/24", "192.168.1.3/24", "10.1.2.3/8", "172.16.4.1/22", "8.8.8.1/24", "fd00::1/64", "10.9.9.9/32"} {
		ps = append(ps, netip.MustParsePrefix(s))
	}
	var aps []netip.Addr
	// Beside the manager, in a network of its own twice, in the /22 searched
	// already, off any private network, and by IPv6.
	for _, s := range []string{"192.168.1.9", "10.3.0.8", "::ffff:10.3.0.9", "172.16.5.7", "8.8.4.4", "fd00::7"} {
		aps = append(aps, netip.MustParseAddr(s))
	}
	got := searched(ps, aps)
	want := "192.168.1.0/24 10.1.2.0/24 172.16.4.0/22 10.3.0.0/24"
	var s []string
	for _, p := range got {
		s = append(s, p.String())
	}
	if strings.Join(s, " ") != want {
		t.Errorf("%v", s)
	}
	if hs := hosts(got); len(hs) != 254+254+1022+254 || hs[0].String() != "192.168.1.1:22" || hs[253].String() != "192.168.1.254:22" {
		t.Errorf("%d %v", len(hs), hs[0])
	}
}
