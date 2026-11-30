package alerts

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// mailServer is a mail server of the test's: it takes what it is sent in
// the clear, signs anyone in, and keeps each message.
type mailServer struct {
	Host string
	Port int

	mu   sync.Mutex
	Said []string // each line it was sent, but for the messages
	Got  []string // each message, headers and all
}

func newMailServer(t *testing.T) *mailServer {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	host, port, _ := net.SplitHostPort(l.Addr().String())
	m := &mailServer{Host: host}
	m.Port, _ = strconv.Atoi(port)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go m.serve(c)
		}
	}()
	return m
}

func (m *mailServer) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	say := func(s string) { c.Write([]byte(s + "\r\n")) }
	say("220 mail.test ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		m.mu.Lock()
		m.Said = append(m.Said, line)
		m.mu.Unlock()
		switch cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); cmd {
		case "EHLO", "HELO":
			say("250-mail.test")
			say("250 AUTH PLAIN")
		case "AUTH":
			say("235 signed in")
		case "DATA":
			say("354 go on")
			var msg strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				msg.WriteString(l)
			}
			m.mu.Lock()
			m.Got = append(m.Got, msg.String())
			m.mu.Unlock()
			say("250 kept")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (m *mailServer) messages() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string{}, m.Got...)
}

// The table of kinds has each kind once, in a group there is.
func TestAlertKindsTable(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range AlertKinds {
		if seen[k.Kind] {
			t.Errorf("%s is there twice", k.Kind)
		}
		seen[k.Kind] = true
		if GroupOf(k.Kind) != k.Group || k.What == "" {
			t.Errorf("%s: group %q, what %q", k.Kind, k.Group, k.What)
		}
		ok := false
		for _, g := range Groups {
			ok = ok || g == k.Group
		}
		if !ok {
			t.Errorf("%s is of a group there is none of: %s", k.Kind, k.Group)
		}
	}
	if !KnownKind("offline") || KnownKind("alert") || KnownKind("") || GroupOf("rogue") != GroupSecurity || GroupOf("nonsense") != "" {
		t.Error("the table does not answer for a kind as it should")
	}
}

// An alert goes where its kind says (0369): nowhere where its kind is
// muted or its group is off, to its group's own place where that has one,
// and otherwise where the rest go. One a person acknowledged is not sent.
func TestAlertsGoByKind(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	al := func(kind, sev string) Alert {
		return Alert{AP: "ap-1", Name: "Hall", Kind: kind, Key: kind, Severity: sev, Message: kind}
	}
	target := Target{Ntfy: "https://ntfy.example/all", Email: []string{"it@example.com"}, Least: Warning, Resolved: true,
		Mute: map[string]bool{"clock-zone": true},
		Groups: map[string]GroupDest{
			GroupSecurity: {Dest: Dest{Email: []string{"security@example.com"}}},
			GroupClients:  {Off: true},
		}}
	if d := target.dest(al("offline", Critical)); d.Ntfy != "https://ntfy.example/all" || len(d.Email) != 1 || d.Email[0] != "it@example.com" {
		t.Errorf("an AP's alert goes to %+v", d)
	}
	if d := target.dest(al("rogue", Warning)); d.Ntfy != "" || len(d.Email) != 1 || d.Email[0] != "security@example.com" {
		t.Errorf("a rogue goes to %+v", d)
	}
	for _, kind := range []string{"clock-zone", "rejoins", "struggling"} {
		if d := target.dest(al(kind, Warning)); d.any() || target.Takes(al(kind, Warning)) {
			t.Errorf("%s goes to %+v", kind, d)
		}
	}
	// What is sent, of five alerts that last: the muted kind and the group
	// that is off are not; nor the one acknowledged.
	acked := al("tunnel-down", Warning)
	acked.Acknowledged = &Ack{By: "griff", At: now}
	n := NewNotifier()
	to := func(Alert) Target { return target }
	n.Step(now, nil, to)
	current := []Alert{al("offline", Critical), al("rogue", Warning), al("clock-zone", Warning), al("rejoins", Warning), acked}
	n.Step(now.Add(time.Minute), current, to)
	var sent []string
	for _, e := range n.Step(now.Add(4*time.Minute), current, to) {
		sent = append(sent, e.Kind+":"+e.Alert.Kind)
	}
	if got := strings.Join(sent, " "); got != "alert:offline alert:rogue" {
		t.Errorf("sent: %s", got)
	}
	// Its acknowledgement taken back, it is sent; acknowledged after it was
	// sent, its end is still said.
	current[4].Acknowledged = nil
	n.Step(now.Add(5*time.Minute), current, to)
	sent = nil
	for _, e := range n.Step(now.Add(8*time.Minute), current, to) {
		sent = append(sent, e.Kind+":"+e.Alert.Kind)
	}
	if got := strings.Join(sent, " "); got != "alert:tunnel-down" {
		t.Errorf("once its acknowledgement was taken back: %s", got)
	}
	current[0].Acknowledged = &Ack{By: "griff", At: now}
	sent = nil
	for _, e := range n.Step(now.Add(9*time.Minute), current[1:], to) {
		sent = append(sent, e.Kind+":"+e.Alert.Kind)
	}
	if got := strings.Join(sent, " "); got != "resolved:offline" {
		t.Errorf("the end of one acknowledged after it was sent: %s", got)
	}
}

// An alert is mailed through the site's server (0369): to each address,
// with what is wrong in the subject and the body; and nothing is said in
// the clear to a server that was to be reached securely.
func TestAlertsByMail(t *testing.T) {
	srv := newMailServer(t)
	since := time.Date(2026, 11, 14, 9, 30, 0, 0, time.UTC)
	mail := Mail{Host: srv.Host, Port: srv.Port, Security: "none", User: "aeolus", Password: "a password", From: "aeolus@example.com"}
	e := Event{Kind: "alert", At: since.Add(2 * time.Minute), Target: Target{Email: []string{"it@example.com", "owner@example.com"}, Mail: mail},
		Alert: Alert{AP: "ap-1", Name: "Hall", Severity: Critical, Kind: "offline", Key: "offline", Short: "offline for 3 minutes", Message: "offline: last heard 3 minutes ago, from 192.0.2.7", Since: &since}}
	if err := Send(context.Background(), http.DefaultClient, e); err != nil {
		t.Fatal(err)
	}
	got := srv.messages()
	if len(got) != 1 {
		t.Fatalf("%d messages", len(got))
	}
	for _, want := range []string{"From: Aeolus <aeolus@example.com>\r\n", "To: it@example.com, owner@example.com\r\n", "Subject: Aeolus: Hall: offline for 3 minutes (critical)\r\n",
		"Content-Type: text/plain; charset=utf-8\r\n", "\r\n\r\noffline: last heard 3 minutes ago, from 192.0.2.7\r\n", "AP: Hall\r\n", "Kind: offline\r\n", "Since: 2026-11-14 09:30 UTC\r\n"} {
		if !strings.Contains(got[0], want) {
			t.Errorf("the message lacks %q:\n%s", want, got[0])
		}
	}
	said := strings.Join(srv.Said, "\n")
	for _, want := range []string{"MAIL FROM:<aeolus@example.com>", "RCPT TO:<it@example.com>", "RCPT TO:<owner@example.com>"} {
		if !strings.Contains(said, want) {
			t.Errorf("the server was not told %q:\n%s", want, said)
		}
	}
	// In the clear, no one is signed in: the password is not said.
	if strings.Contains(said, "AUTH") {
		t.Errorf("a sign-in in the clear:\n%s", said)
	}
	// A subject that would begin another header is one line.
	if err := SendMail(context.Background(), mail, []string{"it@example.com"}, "one\r\nBcc: other@example.com", "body"); err != nil {
		t.Fatal(err)
	}
	if got := srv.messages()[1]; strings.Contains(got, "\r\nBcc:") {
		t.Errorf("a header was made of the subject:\n%s", got)
	}
	// To be reached by STARTTLS, a server that offers none is told nothing.
	before := len(srv.Said)
	mail.Security = ""
	err := SendMail(context.Background(), mail, []string{"it@example.com"}, "s", "b")
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") || strings.Contains(err.Error(), "a password") {
		t.Errorf("without STARTTLS: %v", err)
	}
	for _, line := range srv.Said[before:] {
		if strings.HasPrefix(line, "AUTH") || strings.HasPrefix(line, "MAIL") {
			t.Errorf("said in the clear: %s", line)
		}
	}
	if len(srv.messages()) != 2 {
		t.Error("a message went in the clear")
	}
	// No server, no address: said, not sent.
	if err := SendMail(context.Background(), Mail{}, []string{"it@example.com"}, "s", "b"); err == nil {
		t.Error("sent with no server")
	}
	if err := SendMail(context.Background(), mail, nil, "s", "b"); err == nil {
		t.Error("sent to no one")
	}
	// A server that is not there: the error names it, and nothing else.
	gone := Mail{Host: "127.0.0.1", Port: 1, Security: "none", From: "aeolus@example.com", Password: "a password"}
	if err := SendMail(context.Background(), gone, []string{"it@example.com"}, "s", "b"); err == nil || !strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "a password") {
		t.Errorf("a server that is not there: %v", err)
	}
}
