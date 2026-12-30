package onboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	knockLimit = 900 * time.Millisecond // for a device on the same network to answer
	keyLimit   = 5 * time.Second        // for it to give its host key: a slow AP takes a second or two
	atOnce     = 128
	widest     = 22   // the largest network searched whole, 1,022 addresses
	mostHosts  = 4096 // the most searched at once, of all networks
)

// Found is a device that may be an OpenWrt AP.
type Found struct {
	Address     string `json:"address"`
	HostKey     string `json:"host_key"`
	Fingerprint string `json:"fingerprint"`
	Server      string `json:"server"`  // what its SSH server calls itself
	OpenWrt     bool   `json:"openwrt"` // its web page is OpenWrt's; else only its SSH server is the one OpenWrt has
}

// Networks are the manager's own private IPv4 networks, each at most a /22:
// of a larger one, the /24 the manager is in; and the /24 of each of aps, the
// APs it has, where that is private too: a new AP is often put beside them,
// on a network the manager reaches but is not on. Where told is given it
// stands for the manager's own: in a container those are the container
// host's private ones, with no AP on them.
func Networks(told []netip.Prefix, aps []netip.Addr) []netip.Prefix {
	if len(told) > 0 {
		return searched(told, aps)
	}
	addrs, _ := net.InterfaceAddrs() // with none to be had, the APs' stand
	var ps []netip.Prefix
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			ps = append(ps, p)
		}
	}
	return searched(ps, aps)
}

// Told reads the networks to search in place of the manager's own, comma
// between, each as a network or as a host's address on it: 192.168.1.0/24 or
// 192.168.1.5/24. What is no private IPv4 network is passed over later, as
// one of the manager's own is.
func Told(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, fmt.Errorf("%q: a network is written as 192.168.5.0/24", f)
		}
		out = append(out, p)
	}
	return out, nil
}

func searched(ps []netip.Prefix, aps []netip.Addr) []netip.Prefix {
	var out []netip.Prefix
	seen := map[netip.Prefix]bool{}
	for _, a := range aps {
		ps = append(ps[:len(ps):len(ps)], netip.PrefixFrom(a.Unmap(), 24))
	}
	for _, p := range ps {
		if !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() > 30 {
			continue
		}
		if p.Bits() < widest {
			p = netip.PrefixFrom(p.Addr(), 24)
		}
		p = p.Masked()
		if slices.ContainsFunc(out, func(o netip.Prefix) bool { return o.Bits() < p.Bits() && o.Contains(p.Addr()) }) {
			continue // a part of one searched already
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// Network reads a network a person names to be searched, such as
// 192.168.5.0/24: a private IPv4 one, of a /22 at most.
func Network(s string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(s))
	if err != nil || !p.Addr().Is4() {
		return netip.Prefix{}, errors.New("a network is written as 192.168.5.0/24")
	}
	if p = p.Masked(); !p.Addr().IsPrivate() {
		return netip.Prefix{}, errors.New("only a private network is searched: one in 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16")
	}
	if p.Bits() < widest || p.Bits() > 30 {
		return netip.Prefix{}, fmt.Errorf("a network of /%d to /30 is searched, not a /%d", widest, p.Bits())
	}
	return p, nil
}

// hosts are the addresses of the networks, without each one's first and
// last.
func hosts(ps []netip.Prefix) []netip.AddrPort {
	var out []netip.AddrPort
	for _, p := range ps {
		for a := p.Addr().Next(); p.Contains(a.Next()) && len(out) < mostHosts; a = a.Next() {
			out = append(out, netip.AddrPortFrom(a, 22))
		}
	}
	return out
}

// Search looks through networks for devices whose SSH server is the one
// OpenWrt has, and gives each one's host key. It signs in to none.
func Search(ctx context.Context, ps []netip.Prefix) []Found {
	return ask(ctx, hosts(ps), knockLimit, func(f Found) bool {
		return f.OpenWrt || strings.Contains(f.Server, "dropbear")
	})
}

// At is the device at one address a person named, whatever it seems to be.
func At(ctx context.Context, addr netip.AddrPort) (Found, bool) {
	fs := ask(ctx, []netip.AddrPort{addr}, keyLimit, func(Found) bool { return true })
	if len(fs) == 0 {
		return Found{}, false
	}
	return fs[0], true
}

func ask(ctx context.Context, at []netip.AddrPort, knock time.Duration, keep func(Found) bool) []Found {
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		out  = []Found{}
		slot = make(chan struct{}, atOnce)
	)
	for _, a := range at {
		if ctx.Err() != nil {
			break
		}
		slot <- struct{}{}
		wg.Go(func() {
			defer func() { <-slot }()
			conn, err := dial(ctx, a, knock)
			if err != nil {
				return
			}
			conn.Close()
			key, server, err := HostKey(ctx, a, keyLimit)
			if err != nil {
				return
			}
			f := Found{Address: HostPort(a), HostKey: key, Fingerprint: Fingerprint(key), Server: server, OpenWrt: luci(ctx, a.Addr())}
			if keep(f) {
				mu.Lock()
				out = append(out, f)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	Sort(out)
	return out
}

// Sort puts devices in the order of their addresses.
func Sort(out []Found) {
	sort.Slice(out, func(i, j int) bool {
		a, _ := Address(out[i].Address)
		b, _ := Address(out[j].Address)
		return a.Compare(b) < 0
	})
}

// web asks a device for its page, following it nowhere.
var web = &http.Client{
	Timeout:       3 * time.Second,
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// luci says whether the page at a is the one OpenWrt's web server has.
func luci(ctx context.Context, a netip.Addr) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+netip.AddrPortFrom(a, 80).String()+"/", nil)
	if err != nil {
		return false
	}
	resp, err := web.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	return strings.Contains(string(b), "cgi-bin/luci")
}
