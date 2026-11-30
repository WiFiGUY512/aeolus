package conditions

import (
	"path/filepath"
	"testing"
	"time"
)

// A portal's vouchers (0372): minutes that run from a first use, so many
// devices, a time to be first used in, and revoking, which takes those it
// let on off.
func TestPortalVouchers(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	s, err := Open(filepath.Join(t.TempDir(), "conditions.db"), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v := func(id, code string, minutes, devices int, valid time.Duration) PortalVoucher {
		return PortalVoucher{ID: id, Folder: "guests", Network: "lobby", Code: code, Minutes: minutes, Devices: devices, Expires: now.Add(valid), MadeBy: "griff", MadeAt: now}
	}
	if err := s.AddVouchers([]PortalVoucher{v("v000000000a", "ABCD2345", 60, 2, 24*time.Hour), v("v000000000b", "STALE234", 60, 1, time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddVouchers([]PortalVoucher{v("v000000000c", "ABCD2345", 60, 1, time.Hour)}); err == nil {
		t.Fatal("a code twice on one network was kept")
	}
	let := func(voucher, mac string, at, until time.Duration, changed, refused bool) {
		t.Helper()
		c, r, err := s.LetOnByVoucher(PortalSession{Folder: "guests", Network: "lobby", MAC: mac, AP: "ap-1", At: now.Add(at), Until: now.Add(until), Voucher: voucher})
		if err != nil || c != changed || r != refused {
			t.Fatalf("LetOnByVoucher %s %s: changed %v, refused %v, %v; want %v, %v", voucher, mac, c, r, err, changed, refused)
		}
	}
	// A first use starts its minutes; a second device is on until the same
	// end, however long its AP said; a third is one too many.
	let("v000000000a", "02:00:00:00:00:01", 5*time.Minute, 65*time.Minute, true, false)
	let("v000000000a", "02:00:00:00:00:02", 30*time.Minute, 9*time.Hour, true, false)
	let("v000000000a", "02:00:00:00:00:03", 31*time.Minute, 65*time.Minute, false, true)
	let("v000000000a", "02:00:00:00:00:01", 40*time.Minute, 65*time.Minute, false, false) // the same again
	live, _ := s.PortalLive("guests", "lobby", now.Add(32*time.Minute))
	if len(live) != 2 || !live[1].Until.Equal(now.Add(65*time.Minute)) || live[1].Voucher != "v000000000a" {
		t.Fatalf("live: %v", live)
	}
	// After its minutes, no one; never used in its time, no one; none such,
	// no one; another network's, no one.
	let("v000000000a", "02:00:00:00:00:01", 70*time.Minute, 3*time.Hour, false, true)
	let("v000000000b", "02:00:00:00:00:04", 2*time.Minute, time.Hour, false, true)
	let("v00000000ff", "02:00:00:00:00:04", time.Minute, time.Hour, false, true)
	if _, r, _ := s.LetOnByVoucher(PortalSession{Folder: "others", Network: "lobby", MAC: "02:00:00:00:00:04", AP: "ap-1", At: now, Until: now.Add(time.Hour), Voucher: "v000000000a"}); !r {
		t.Fatal("another folder's network took the voucher")
	}

	all, err := s.PortalVouchers("guests", "lobby")
	if err != nil || len(all) != 2 {
		t.Fatalf("vouchers: %v %v", all, err)
	}
	var a PortalVoucher
	for _, x := range all {
		if x.ID == "v000000000a" {
			a = x
		}
	}
	if a.Started == nil || !a.Started.Equal(now.Add(5*time.Minute)) || len(a.Used) != 2 || !a.Ends().Equal(now.Add(65*time.Minute)) {
		t.Fatalf("the used voucher: %+v", a)
	}

	// Revoked: it lets no one on, and those it let on are off.
	if ok, err := s.RevokeVoucher("guests", "lobby", "v000000000a", "griff", now.Add(35*time.Minute)); err != nil || !ok {
		t.Fatalf("revoke: %v %v", ok, err)
	}
	if ok, _ := s.RevokeVoucher("guests", "lobby", "v000000000a", "griff", now.Add(36*time.Minute)); ok {
		t.Fatal("revoked twice")
	}
	if live, _ := s.PortalLive("guests", "lobby", now.Add(37*time.Minute)); len(live) != 0 {
		t.Fatalf("after revoking: %v", live)
	}
	let("v000000000a", "02:00:00:00:00:01", 38*time.Minute, 65*time.Minute, false, true)

	if n, err := s.PrunePortalVouchers(now.Add(30 * time.Minute)); err != nil || n != 1 {
		t.Fatalf("prune: %d %v", n, err) // the one never used in its minute
	}
	if n, _ := s.PrunePortalVouchers(now.Add(24 * time.Hour)); n != 1 {
		t.Fatalf("prune later: %d", n)
	}
}
