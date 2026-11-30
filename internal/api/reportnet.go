package api

import (
	"strings"
)

// What an AP says of its networks' services, and its checks: the RADIUS
// servers that sign clients in, the firewall that holds what clients may
// reach, and the portals.

// reachState is what an AP says of the firewall that holds the clients of
// its networks that reach the internet alone (0370).
type reachState struct {
	Interfaces int  `json:"interfaces"`
	Loaded     bool `json:"loaded"`
}

// portalState is what an AP says of its networks' portals (0371): how many
// networks have one, whether the rules that send clients to it are loaded,
// whether its portal answers on each, and how many clients it holds as let
// on.
type portalState struct {
	Networks int  `json:"networks"`
	Loaded   bool `json:"loaded"`
	Serving  bool `json:"serving"`
	Sessions int  `json:"sessions"`
}

// radiusState is how the RADIUS server one network signs its clients in
// against is doing, from the AP (0114). The prober asks it for its status
// (RFC 5997) every 30 seconds, and reads from hostapd what it answered the
// clients' own sign-ins with, since the network was started. Its verdict is
// up (it answered a status request, or a sign-in, within three asks' time),
// silent (three asks went unanswered, and it used to answer, or a sign-in
// timed out meanwhile: it is down, unreachable, or does not know the AP or
// its secret), unverified (it never answered a status request, and no
// client has needed it lately) or unknown (not asked three times yet).
type radiusState struct {
	Network string `json:"network"`
	Server  string `json:"server"`
	Port    int    `json:"port"`
	Verdict string `json:"verdict"`
	// The network's second server (0376), which the AP turns to when the
	// first does not answer.
	Second      bool     `json:"second,omitempty"`
	RTT         *float64 `json:"rtt_ms"`
	AnsweredAgo *int64   `json:"answered_ago"`
	Requests    int64    `json:"requests"`
	Accepts     int64    `json:"accepts"`
	Rejects     int64    `json:"rejects"`
	Timeouts    int64    `json:"timeouts"`
	Bad         int64    `json:"bad"`
}

var radiusVerdicts = map[string]bool{"up": true, "silent": true, "unverified": true, "unknown": true}

// check holds one RADIUS server's account to what the prober writes.
func (r radiusState) check() error {
	if !networkIDRE.MatchString(r.Network) || len(r.Server) < 1 || len(r.Server) > 253 || !printable(r.Server) || strings.ContainsAny(r.Server, " /") ||
		r.Port < 1 || r.Port > 65535 || !radiusVerdicts[r.Verdict] || (r.RTT != nil && (*r.RTT < 0 || *r.RTT > 60000)) ||
		(r.AnsweredAgo != nil && *r.AnsweredAgo < 0) || r.Requests < 0 || r.Accepts < 0 || r.Rejects < 0 || r.Timeouts < 0 || r.Bad < 0 {
		return badRequest("radius: each is a network, its server and port, a verdict (up, silent, unverified or unknown), a round trip of up to 60000 ms, seconds since it answered, and counts not negative")
	}
	return nil
}
