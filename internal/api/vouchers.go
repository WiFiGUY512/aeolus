package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// A portal's vouchers (0372), on a network whose portal is `voucher`: a
// guest types a code a person made, and is let on for the code's minutes.
// A person makes them here, so many at once, and hands them out; the APs
// are sent each one's hash and check a code themselves, the manager
// reached or not; the manager counts a voucher's devices across the APs
// and is where one is revoked.

const (
	// voucherAlphabet is what a code is made of: letters and digits that
	// are not taken for one another, read aloud or printed small.
	voucherAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	// voucherLength is a code's length: eight of those, some forty bits.
	voucherLength = 8
	// vouchersAtOnce is how many a person makes at once, at most.
	vouchersAtOnce = 200
	// vouchersMost is how many a network holds that still let someone on.
	vouchersMost = 5000
)

var voucherID = regexp.MustCompile(`^v[0-9a-f]{10}$`)

// VoucherCode is a code as it is compared: its letters and digits, the
// letters capital, whatever was typed between them.
func VoucherCode(typed string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(typed) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// VoucherHash is what an AP holds of a voucher's code on a network, and
// makes of what a guest types to compare: the AP is not given the codes.
func VoucherHash(network, code string) string {
	sum := sha256.Sum256([]byte("aeolus-voucher:" + network + ":" + VoucherCode(code)))
	return hex.EncodeToString(sum[:])
}

// voucherSent is one voucher as an AP is told it: its ID, its code's hash,
// its minutes and devices, until when it may be first used, when it was,
// if it was, and the MACs that used it.
type voucherSent struct {
	ID      string   `json:"id"`
	Hash    string   `json:"hash"`
	Minutes int      `json:"minutes"`
	Devices int      `json:"devices"`
	Expires int64    `json:"expires"`
	Started int64    `json:"started,omitempty"`
	Used    []string `json:"used"`
}

// vouchersFor is a network's vouchers that still let someone on at now, as
// its APs hold them.
func (s *Server) vouchersFor(folder hierarchy.NodeID, network string, now time.Time) ([]voucherSent, error) {
	all, err := s.conds.PortalVouchers(folder, network)
	if err != nil {
		return nil, err
	}
	out := []voucherSent{}
	for _, v := range all {
		if v.RevokedAt != nil || !v.Ends().After(now) {
			continue
		}
		x := voucherSent{ID: v.ID, Hash: VoucherHash(network, v.Code), Minutes: v.Minutes, Devices: v.Devices, Expires: v.Expires.Unix(), Used: v.Used}
		if v.Started != nil {
			x.Started = v.Started.Unix()
		}
		out = append(out, x)
	}
	return out, nil
}

// voucherState is a voucher in a word: unused, in use, used up (its
// minutes ran out), expired (never used in its time) or revoked.
func voucherState(v conditions.PortalVoucher, now time.Time) string {
	switch {
	case v.RevokedAt != nil:
		return "revoked"
	case v.Started == nil && !v.Expires.After(now):
		return "expired"
	case v.Started == nil:
		return "unused"
	case !v.Ends().After(now):
		return "used up"
	}
	return "in use"
}

// portalVouchers lists a network's vouchers (0372), as the Services folder
// it is defined in has them, the latest made first: each with its state,
// when it lets no one on any longer, and the devices that used it. A viewer
// there may read them; the codes are shown to one who may make them.
func (s *Server) portalVouchers(w http.ResponseWriter, r *http.Request, c call) error {
	network := r.URL.Query().Get("network")
	folder, err := portalFolder(c, r.URL.Query().Get("folder"), network)
	if err != nil {
		return err
	}
	all, err := s.conds.PortalVouchers(folder, network)
	if err != nil {
		return err
	}
	now := time.Now()
	can := may(c, change.Services, c.state.Org.Services, folder, access.Keys)
	type item struct {
		conditions.PortalVoucher
		State string    `json:"state"`
		Ends  time.Time `json:"ends"`
	}
	out := make([]item, 0, len(all))
	usable := 0
	for _, v := range all {
		it := item{PortalVoucher: v, State: voucherState(v, now), Ends: v.Ends()}
		if !can {
			it.Code = ""
		}
		if it.State == "unused" || it.State == "in use" {
			usable++
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, map[string]any{"folder": folder, "network": network, "usable": usable, "vouchers": out, "can_edit": can})
	return nil
}

// portalVouchersMake makes vouchers for a network (0372): count of them,
// each good for minutes from its first use, on so many devices, and usable
// for a first time for valid_days. It answers with them, codes and all,
// for the person to hand out. It needs the keys right at the network's
// folder.
func (s *Server) portalVouchersMake(w http.ResponseWriter, r *http.Request, c call) error {
	var body struct {
		Folder    string `json:"folder"`
		Network   string `json:"network"`
		Count     int    `json:"count"`
		Minutes   int    `json:"minutes"`
		Devices   int    `json:"devices"`
		ValidDays int    `json:"valid_days"`
		Note      string `json:"note"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	folder, err := portalFolder(c, body.Folder, body.Network)
	if err != nil {
		return err
	}
	if !may(c, change.Services, c.state.Org.Services, folder, access.Keys) {
		return &apiError{http.StatusForbidden, "making vouchers needs the keys right at the network's profile (0177)"}
	}
	if body.Devices == 0 {
		body.Devices = 1
	}
	if body.ValidDays == 0 {
		body.ValidDays = 30
	}
	switch {
	case body.Count < 1 || body.Count > vouchersAtOnce:
		return badRequest("count: from 1 to %d at once", vouchersAtOnce)
	case body.Minutes < 5 || body.Minutes > 43200:
		return badRequest("minutes: from 5 to 43200, thirty days")
	case body.Devices < 1 || body.Devices > 32:
		return badRequest("devices: from 1 to 32")
	case body.ValidDays < 1 || body.ValidDays > 365:
		return badRequest("valid_days: from 1 to 365")
	}
	note := strings.TrimSpace(body.Note)
	if err := plainText("note", note, 100); err != nil {
		return err
	}
	have, err := s.conds.PortalVouchers(folder, body.Network)
	if err != nil {
		return err
	}
	now := time.Now()
	taken, usable := map[string]bool{}, 0
	for _, v := range have {
		taken[v.Code] = true
		if st := voucherState(v, now); st == "unused" || st == "in use" {
			usable++
		}
	}
	if usable+body.Count > vouchersMost {
		return badRequest("the network has %d vouchers that still let someone on, of %d at most: revoke some, or let them run out", usable, vouchersMost)
	}
	made := make([]conditions.PortalVoucher, 0, body.Count)
	for len(made) < body.Count {
		code, id, err := newVoucher()
		if err != nil {
			return err
		}
		if taken[code] {
			continue
		}
		taken[code] = true
		made = append(made, conditions.PortalVoucher{ID: id, Folder: folder, Network: body.Network, Code: code, Minutes: body.Minutes, Devices: body.Devices,
			Expires: now.Add(time.Duration(body.ValidDays) * 24 * time.Hour), Note: note, MadeBy: string(c.actor), MadeAt: now, Used: []string{}})
	}
	if err := s.conds.AddVouchers(made); err != nil {
		return err
	}
	s.portalGen.Add(1)
	writeJSON(w, http.StatusOK, map[string]any{"folder": folder, "network": body.Network, "made": made})
	return nil
}

// newVoucher is a new voucher's code and ID, at random.
func newVoucher() (code, id string, err error) {
	b := make([]byte, voucherLength+5)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	var sb strings.Builder
	for _, x := range b[:voucherLength] {
		sb.WriteByte(voucherAlphabet[int(x)%len(voucherAlphabet)])
	}
	return sb.String(), "v" + hex.EncodeToString(b[voucherLength:]), nil
}

// portalVoucherRevoke revokes a voucher now (0372): it lets no one on any
// longer, and those it let on are off every AP within seconds. It needs
// the keys right at the network's folder.
func (s *Server) portalVoucherRevoke(w http.ResponseWriter, r *http.Request, c call) error {
	var body struct {
		Folder  string `json:"folder"`
		Network string `json:"network"`
		ID      string `json:"id"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	folder, err := portalFolder(c, body.Folder, body.Network)
	if err != nil {
		return err
	}
	if !may(c, change.Services, c.state.Org.Services, folder, access.Keys) {
		return &apiError{http.StatusForbidden, "revoking a voucher needs the keys right at the network's profile (0177)"}
	}
	if !voucherID.MatchString(body.ID) {
		return badRequest("id: a voucher's, as the list of them gives it")
	}
	revoked, err := s.conds.RevokeVoucher(folder, body.Network, body.ID, string(c.actor), time.Now())
	if err != nil {
		return err
	}
	if !revoked {
		return errNotFound
	}
	s.portalGen.Add(1)
	writeJSON(w, http.StatusOK, map[string]any{"revoked": body.ID})
	return nil
}
