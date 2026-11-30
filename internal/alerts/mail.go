package alerts

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Mail is the mail server the manager sends alerts through (0369): the
// site's own, so an alert by email depends on nothing beyond it.
type Mail struct {
	Host string
	Port int // 587 unless set
	// Security is how the line to it is kept: starttls, unless set, which
	// begins in the clear and must be upgraded before anything is said;
	// tls, which is so from the first byte; or none.
	Security string
	User     string
	Password string
	From     string
}

// Set says whether there is a server to send through, and an address to
// send from.
func (m Mail) Set() bool { return m.Host != "" && m.From != "" }

// mailLimit is how long one message may take, from the first connection to
// the server's last word.
const mailLimit = 30 * time.Second

// oneLine is s as one line of a header: what would begin another is taken
// out.
func oneLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' {
			return ' '
		}
		return r
	}, s))
}

// SendMail sends one message through m to each of to. Errors name the
// server by its host alone, never what it was signed in with.
func SendMail(ctx context.Context, m Mail, to []string, subject, body string) error {
	if !m.Set() {
		return errors.New("no mail server is set to send through (system.mail.host and system.mail.from)")
	}
	if len(to) == 0 {
		return errors.New("no address to send to")
	}
	port := m.Port
	if port == 0 {
		port = 587
	}
	fail := func(what string, err error) error { return fmt.Errorf("mail server %s: %s: %w", m.Host, what, err) }
	ctx, cancel := context.WithTimeout(ctx, mailLimit)
	defer cancel()
	addr := net.JoinHostPort(m.Host, strconv.Itoa(port))
	d := &net.Dialer{}
	var conn net.Conn
	var err error
	cfg := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}
	if m.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: d, Config: cfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fail("cannot be reached", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return fail("did not greet", err)
	}
	defer c.Close()
	if m.Security == "" || m.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("mail server %s offers no STARTTLS: nothing was sent in the clear. Set system.mail.security to tls or none if that is how it is reached", m.Host)
		}
		if err := c.StartTLS(cfg); err != nil {
			return fail("STARTTLS", err)
		}
	}
	// Over a line in the clear no one is signed in: a password is not said
	// where anyone on the way could read it.
	if m.User != "" && m.Security != "none" {
		if err := c.Auth(smtp.PlainAuth("", m.User, m.Password, m.Host)); err != nil {
			return fail("did not take the sign-in", err)
		}
	}
	if err := c.Mail(oneLine(m.From)); err != nil {
		return fail("did not take the sender", err)
	}
	var said []string
	for _, a := range to {
		a = oneLine(a)
		if err := c.Rcpt(a); err != nil {
			return fail("did not take "+a, err)
		}
		said = append(said, a)
	}
	w, err := c.Data()
	if err != nil {
		return fail("did not take the message", err)
	}
	now := time.Now()
	msg := "From: Aeolus <" + oneLine(m.From) + ">\r\n" +
		"To: " + strings.Join(said, ", ") + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("utf-8", oneLine(subject)) + "\r\n" +
		"Date: " + now.Format(time.RFC1123Z) + "\r\n" +
		"Message-ID: <" + strconv.FormatInt(now.UnixNano(), 36) + "@aeolus>\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n" +
		"Auto-Submitted: auto-generated\r\n\r\n" +
		strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n") + "\r\n"
	if _, err := w.Write([]byte(msg)); err != nil {
		return fail("the message was cut short", err)
	}
	if err := w.Close(); err != nil {
		return fail("did not take the message", err)
	}
	// The message is the server's now; how it says goodbye changes nothing.
	_ = c.Quit()
	return nil
}
