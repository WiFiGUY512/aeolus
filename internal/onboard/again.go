package onboard

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// An AP signed in to again after it was away: it restarted with another
// firmware, or its network began anew. DHCP may have given it another
// address by then, as a build that names itself to DHCP in another way than
// the one before gets; so where it does not answer at the address it had, it
// is looked for on the /24 around that by its host key, which it keeps. No
// user or password is given to a device that has another key.

// seekAfter is how long it may not answer before it is looked for elsewhere,
// and seekEvery how often after that. A test waits less.
var (
	seekAfter = 30 * time.Second
	seekEvery = 15 * time.Second
)

// near are the addresses an AP that was at a may be at now.
var near = func(a netip.Addr) []netip.AddrPort {
	if a = a.Unmap(); !a.Is4() || !a.IsPrivate() {
		return nil
	}
	return hosts([]netip.Prefix{netip.PrefixFrom(a, 24).Masked()})
}

// away is an AP that is waited for.
type away struct {
	t      *Target   // where it is; its address is changed where it is found at another
	since  time.Time // when it last answered
	sought time.Time // when it was last looked for elsewhere
}

// login signs in to the AP, wherever it is now.
func (w *away) login(ctx context.Context) (*ssh.Client, error) {
	c, err := login(ctx, *w.t)
	if err == nil || errors.Is(err, ErrLogin) {
		return c, err
	}
	now := time.Now()
	// Another device at its address is no reason to wait.
	if !errors.Is(err, ErrHostKey) && now.Sub(w.since) < seekAfter || now.Sub(w.sought) < seekEvery {
		return nil, err
	}
	at, ok := withKey(ctx, near(w.t.Addr.Addr()), w.t.HostKey)
	w.sought = time.Now()
	if !ok {
		return nil, err
	}
	w.t.Addr = at
	return login(ctx, *w.t)
}

// withKey is the one of at that answers with a host key.
func withKey(ctx context.Context, at []netip.AddrPort, key string) (netip.AddrPort, bool) {
	want, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key))
	if err != nil {
		return netip.AddrPort{}, false
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		found netip.AddrPort
		slot  = make(chan struct{}, atOnce)
	)
	for _, a := range at {
		slot <- struct{}{}
		wg.Go(func() {
			defer func() { <-slot }()
			conn, err := dial(ctx, a, knockLimit)
			if err != nil {
				return
			}
			conn.Close()
			if k, _, err := hostKey(ctx, a, keyLimit, algorithms(want.Type())); err == nil && k == lineOf(want) {
				mu.Lock()
				found = a
				mu.Unlock()
				stop()
			}
		})
	}
	wg.Wait()
	return found, found.IsValid()
}
