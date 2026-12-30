package onboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// An AP's firmware, brought up to what it is to run before it joins (0474):
// the image goes to it over the connection it is signed in to on, is checked
// there as a flash asked of an adopted AP is (0361), and is written. The AP
// restarts once, for that, and what follows, its agent, packages and config,
// needs no restart.

const (
	imageAt    = "/tmp/aeolus-image.bin"
	sendLimit  = 10 * time.Minute // for the image to go to it
	checkLimit = 2 * time.Minute  // for it to check the image
	spareKB    = 4096             // room /tmp keeps beside the image
)

// backLimit is how long it may take to write the image and come back;
// stayLimit how long it may still run as before, until it is said not to
// have flashed. A test waits less.
var (
	backLimit = 10 * time.Minute
	stayLimit = 5 * time.Minute
)

// Image is a sysupgrade image to write: its bytes, and what they are to be.
type Image struct {
	R       io.Reader
	Size    int64
	SHA256  string
	Release string // what it is called, for a person
}

var sumOK = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Flash writes img on the AP, keeping its settings, and returns once it has
// restarted and answers again, with the host key it had, at its address or
// at another, which t then has. Everything that can
// be checked is checked before anything is written.
func Flash(ctx context.Context, t *Target, img Image, say func(step, log string)) error {
	if !sumOK.MatchString(img.SHA256) || img.Size <= 0 {
		return errors.New("the image has no size or no hash to know it by")
	}
	say("signing in", "")
	c, err := login(ctx, *t)
	if err != nil {
		return err
	}
	defer func() { c.Close() }()
	before, err := bootID(ctx, c)
	if err != nil {
		return err
	}
	need := img.Size/1024 + spareKB
	room, _, err := run(ctx, c, "rm -f "+imageAt+"; df -Pk /tmp | awk 'NR == 2 { print $4 }'", nil, lookLimit)
	if err != nil {
		return fmt.Errorf("it did not say what room it has for the firmware: %w", err)
	}
	var free int64
	if _, err := fmt.Sscan(room, &free); err != nil || free < need {
		return fmt.Errorf("it has too little memory for the firmware: %d MB wanted, %d MB free", need/1024, free/1024)
	}
	say("sending it "+img.Release, "")
	if _, bad, err := run(ctx, c, "cat >"+imageAt, img.R, sendLimit); err != nil {
		return fmt.Errorf("the firmware did not reach it: %s", lastLine(tidy(bad), err))
	}
	say("checking the firmware", "")
	sum, _, err := run(ctx, c, "sha256sum "+imageAt, nil, checkLimit)
	if err != nil || !strings.HasPrefix(sum, img.SHA256+" ") {
		_, _, _ = run(ctx, c, "rm -f "+imageAt, nil, lookLimit)
		return errors.New("the firmware did not reach it whole: nothing was written")
	}
	if out, bad, err := run(ctx, c, "sysupgrade -T "+imageAt, nil, checkLimit); err != nil {
		_, _, _ = run(ctx, c, "rm -f "+imageAt, nil, lookLimit)
		return fmt.Errorf("it does not take that firmware, and nothing was written: %s", lastLine(tidy(out+bad), err))
	}
	say("updating to "+img.Release+", and restarting", "")
	// Apart from this connection, which the flash ends.
	if _, _, err := run(ctx, c, "setsid sysupgrade "+imageAt+" </dev/null >/tmp/aeolus-flash.log 2>&1 &", nil, lookLimit); err != nil {
		return fmt.Errorf("the update did not begin: %w", err)
	}
	return back(ctx, &c, t, before)
}

// back waits for the AP to have restarted, by its boot ID.
func back(ctx context.Context, c **ssh.Client, t *Target, before string) error {
	began := time.Now()
	w := &away{t: t, since: began}
	for time.Since(began) < backLimit {
		select {
		case <-ctx.Done():
			return errors.New("it did not come back in time after the update")
		case <-time.After(pollEvery):
		}
		(*c).Close()
		again, err := w.login(ctx)
		if errors.Is(err, ErrHostKey) || errors.Is(err, ErrLogin) {
			return fmt.Errorf("after the update: %w", err)
		}
		if err != nil {
			continue
		}
		*c, w.since = again, time.Now()
		id, err := bootID(ctx, again)
		if err == nil && id != before {
			return nil
		}
		if err == nil && time.Since(began) > stayLimit {
			out, _, _ := run(ctx, again, "tail -n 3 /tmp/aeolus-flash.log", nil, lookLimit)
			return fmt.Errorf("it did not flash itself: %s", lastLine(tidy(out), errors.New("it does not say why")))
		}
	}
	return errors.New("it has not come back after the update: it may be on another network now, so look for it again")
}

// bootID is what the kernel calls this start of it.
func bootID(ctx context.Context, c *ssh.Client) (string, error) {
	out, _, err := run(ctx, c, "cat /proc/sys/kernel/random/boot_id", nil, lookLimit)
	if id := strings.TrimSpace(out); err == nil && len(id) == 36 {
		return id, nil
	}
	return "", errors.New("it did not say since when it runs")
}
