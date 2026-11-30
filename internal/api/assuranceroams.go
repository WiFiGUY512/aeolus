package api

import (
	"cmp"
	"slices"
	"sort"
	"time"
)

// What the tests' roams came to (0225): each roam a test made, matched to
// the attempt the AP it went to kept of it.

// roamTestSlack is how far from a test's own time the attempt an AP
// recorded of one of its roams may be: the AP's clock, and the test's
// waiting for the scan radio.
const roamTestSlack = time.Minute

// roamsMeasured matches each roam a test made to the attempt the AP it went
// to recorded of the test's client (0225), as the roaming page reads the
// clients' own (0136): how that AP says the client came by its keys, and
// how long from its first authentication there until it was let on. That
// is the roam's own time: the test's own, from its side, takes in the scan
// radio going to the other channel, a third of a second on a C-360's. The
// attempt is on the test's network: the same client tests one network
// after another, a minute or so apart. It gives, for a roam, the kind and
// ms; or none, where the AP has recorded nothing of it, or nothing timed.
func (s *Server) roamsMeasured(c call, list []testRecord, from time.Time, shown func(*testRecord) bool) (func(*testRecord, testRoam) (string, *int64), error) {
	var macs []string
	for i := range list {
		r := &list[i]
		if !r.At.Before(from) && r.ran() && r.detail != nil && len(r.detail.Roams) > 0 && r.detail.Client != "" && shown(r) && !slices.Contains(macs, r.detail.Client) {
			macs = append(macs, r.detail.Client)
		}
	}
	none := func(*testRecord, testRoam) (string, *int64) { return "", nil }
	if len(macs) == 0 {
		return none, nil
	}
	conns, err := s.conds.ConnectionsOfClients(macs, from.Add(-roamTestSlack), roamingMost)
	if err != nil {
		return nil, err
	}
	roams, err := s.roamsAmong(c, conns)
	if err != nil {
		return nil, err
	}
	owners := s.fleetBSSIDs(c.state)
	used := map[int64]bool{}
	return func(r *testRecord, h testRoam) (string, *int64) {
		ap, ok := owners[h.BSSID]
		if !ok {
			return "", nil
		}
		end := r.At.Add(15 * time.Minute)
		if r.DoneAt != nil {
			end = *r.DoneAt
		}
		for _, x := range roams {
			if x.MAC != r.detail.Client || x.AP != ap || x.Network != r.ask.Network || used[x.ID] || x.MS == nil || x.At.Before(r.At.Add(-roamTestSlack)) || x.At.After(end.Add(roamTestSlack)) {
				continue
			}
			used[x.ID] = true
			ms := int64(*x.MS)
			return x.Kind, &ms
		}
		return "", nil
	}, nil
}

// assuranceRoams is what the tests' roams came to (0225), a network and a
// band at a time, of the time asked: how many roams, how many were not let
// on, and each kind's count and typical, least and most ms, as the roaming
// page says the clients' own (0136).
type assuranceRoams struct {
	Network string              `json:"network"`
	SSID    string              `json:"ssid"`
	Band    string              `json:"band"`
	Roams   int                 `json:"roams"`
	Failed  int                 `json:"failed"`
	Kinds   []assuranceRoamKind `json:"kinds"`
}

// assuranceRoamKind is one kind's roams: how many, how many of them the AP
// gone to could not time, and the typical, least and most ms of the rest,
// none where it timed none.
type assuranceRoamKind struct {
	Kind      string `json:"kind"`
	Roams     int    `json:"roams"`
	Untimed   int    `json:"untimed,omitempty"`
	TypicalMS *int64 `json:"typical_ms,omitempty"`
	LowMS     *int64 `json:"low_ms,omitempty"`
	HighMS    *int64 `json:"high_ms,omitempty"`
}

// testRoams is assuranceRoams of the tests since from that shown says the
// caller may see, the network's name first: each roam as measured says the
// AP it went to recorded it. One that AP did not time is counted, of the
// kind the test says, and left out of the times: the test's own clock takes
// in the scan radio going to the other channel, a third of a second. An AP
// times no 802.11r roam on a network that signs clients in by 802.1X, as
// it says nothing of their authentication there (0133). A key held,
// whether the AP says by OKC or PMKSA caching, is one kind, cached.
func testRoams(list []testRecord, from time.Time, shown func(*testRecord) bool, measured func(*testRecord, testRoam) (string, *int64)) []assuranceRoams {
	type key struct{ network, band string }
	got := map[key]*assuranceRoams{}
	ms := map[key]map[string][]int64{}
	untimed := map[key]map[string]int{}
	for i := range list {
		r := &list[i]
		if r.At.Before(from) || !r.ran() || r.detail == nil || len(r.detail.Roams) == 0 || !shown(r) {
			continue
		}
		for _, h := range r.detail.Roams {
			k := key{r.ask.Network, cmp.Or(h.Band, r.detail.Band)}
			if got[k] == nil {
				got[k] = &assuranceRoams{Network: k.network, SSID: r.ask.SSID, Band: k.band, Kinds: []assuranceRoamKind{}}
				ms[k], untimed[k] = map[string][]int64{}, map[string]int{}
			}
			got[k].Roams++
			if !h.OK || h.MS == nil {
				got[k].Failed++
				continue
			}
			kind, took := measured(r, h)
			if took == nil {
				kind = h.Kind
			}
			if kind == roamOKC || kind == roamPMKSA {
				kind = roamCached
			}
			if took == nil {
				untimed[k][kind]++
				continue
			}
			ms[k][kind] = append(ms[k][kind], *took)
		}
	}
	out := []assuranceRoams{}
	for k, v := range got {
		for _, kind := range []string{roamFT, roamCached, roamKeys, roamFull} {
			times, n := ms[k][kind], untimed[k][kind]
			if len(times)+n == 0 {
				continue
			}
			one := assuranceRoamKind{Kind: kind, Roams: len(times) + n, Untimed: n}
			if len(times) > 0 {
				slices.Sort(times)
				one.TypicalMS, one.LowMS, one.HighMS = &times[(len(times)-1)/2], &times[0], &times[len(times)-1]
			}
			v.Kinds = append(v.Kinds, one)
		}
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SSID != out[j].SSID {
			return out[i].SSID < out[j].SSID
		}
		return out[i].Band < out[j].Band
	})
	return out
}
