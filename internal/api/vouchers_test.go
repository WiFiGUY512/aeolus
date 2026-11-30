package api

import (
	"strings"
	"testing"
	"time"
)

// The hash of a voucher's code is made alike here and on an AP: this one
// is what agent/test/portal.out prints for the same network and code.
func TestVoucherHashAsTheAgentMakesIt(t *testing.T) {
	if got := VoucherHash("lobby", "abcd-2345"); got != "5d217f75ab5f80570424b7c534d18bc5703b914a59270f6ed7693e87d4897f0c" {
		t.Fatalf("hash %s", got)
	}
	if VoucherCode(" ab cd-23/45 ") != "ABCD2345" || VoucherCode("") != "" {
		t.Fatal("a code is not compared as typed")
	}
}

// A portal's vouchers through the API (0372): a person makes them, an AP
// is sent their hashes and says who used one, the manager counts a
// voucher's devices, and a person revokes one.
func TestVouchersThroughTheAPI(t *testing.T) {
	f := newFixture(t)
	_, token, _ := f.adopted()
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "services", "node": "household",
		"values": map[string]any{"network.sweet.portal": "voucher"}}); code != 200 {
		t.Fatalf("portal: %d %v", code, b)
	}

	// Made by one who may; not by a viewer; within bounds.
	make := func(as string, v map[string]any) (int, map[string]any) {
		v["folder"], v["network"] = "household", "sweet"
		return f.do("POST", "/v1/portal/vouchers", as, v)
	}
	if code, b := make("tenant", map[string]any{"count": 1, "minutes": 60}); code != 403 {
		t.Fatalf("a viewer making vouchers: %d %v", code, b)
	}
	for name, v := range map[string]map[string]any{
		"none":             {"count": 0, "minutes": 60},
		"too many":         {"count": 201, "minutes": 60},
		"too short":        {"count": 1, "minutes": 1},
		"too many devices": {"count": 1, "minutes": 60, "devices": 99},
	} {
		if code, b := make("griff", v); code != 400 {
			t.Errorf("%s: %d %v", name, code, b)
		}
	}
	code, got := make("griff", map[string]any{"count": 3, "minutes": 60, "devices": 2, "valid_days": 7, "note": "Front desk"})
	made, _ := got["made"].([]any)
	if code != 200 || len(made) != 3 {
		t.Fatalf("made: %d %v", code, got)
	}
	first := made[0].(map[string]any)
	id, text := first["id"].(string), first["code"].(string)
	if !voucherID.MatchString(id) || len(text) != voucherLength || strings.Trim(text, voucherAlphabet) != "" || first["devices"] != 2.0 || first["note"] != "Front desk" {
		t.Fatalf("a voucher made: %v", first)
	}

	// Listed: with their codes to one who may make them, without to a viewer.
	code, list := f.do("GET", "/v1/portal/vouchers?folder=household&network=sweet", "griff", nil)
	vs := list["vouchers"].([]any)
	if code != 200 || len(vs) != 3 || list["usable"] != 3.0 || list["can_edit"] != true || vs[0].(map[string]any)["state"] != "unused" || !strings.Contains(jsonText(list), text) {
		t.Fatalf("list: %d %v", code, list)
	}
	_, seen := f.do("GET", "/v1/portal/vouchers?folder=household&network=sweet", "tenant", nil)
	if seen["can_edit"] != false || strings.Contains(jsonText(seen), text) || len(seen["vouchers"].([]any)) != 3 {
		t.Fatalf("a viewer's list: %v", seen)
	}

	// The AP is sent their hashes, not their codes.
	code, _, ap := f.apDo("POST", "/v1/ap/portal", token, map[string]any{"have": nil, "networks": []string{"sweet"}, "said": []any{}}, nil)
	sent, _ := ap["vouchers"].(map[string]any)["sweet"].([]any)
	if code != 200 || len(sent) != 3 || strings.Contains(jsonText(ap), text) || !strings.Contains(jsonText(ap), VoucherHash("sweet", text)) {
		t.Fatalf("the AP's vouchers: %d %v", code, ap)
	}

	// It lets two devices on by the voucher; a third is refused, and so is
	// one let on by no voucher, or by one there is none of.
	now := time.Now().Unix()
	said := func(mac, voucher string) map[string]any {
		return map[string]any{"network": "sweet", "mac": mac, "until": now + 9*3600, "at": now, "voucher": voucher}
	}
	code, _, ap = f.apDo("POST", "/v1/ap/portal", token, map[string]any{"have": ap["version"], "said": []any{
		said("02:00:00:00:00:01", id), said("02:00:00:00:00:02", id), said("02:00:00:00:00:03", id),
		said("02:00:00:00:00:04", ""), said("02:00:00:00:00:05", "v00000000ff"),
	}}, nil)
	on, _ := ap["sessions"].(map[string]any)["sweet"].([]any)
	no, _ := ap["refused"].([]any)
	if code != 200 || len(on) != 2 || len(no) != 3 {
		t.Fatalf("let on by voucher: %d %v", code, ap)
	}
	// Each is on until the voucher's minutes end, not the AP's nine hours.
	if u := on[0].(map[string]any)["until"].(float64); u > float64(now+3600+5) || on[0].(map[string]any)["voucher"] != id {
		t.Fatalf("a voucher's client: %v", on[0])
	}
	_, list = f.do("GET", "/v1/portal/vouchers?folder=household&network=sweet", "griff", nil)
	var used map[string]any
	for _, v := range list["vouchers"].([]any) {
		if v.(map[string]any)["id"] == id {
			used = v.(map[string]any)
		}
	}
	if used["state"] != "in use" || len(used["used"].([]any)) != 2 || used["started"] == nil {
		t.Fatalf("the voucher, used: %v", used)
	}

	// Revoked: its clients are off, and the AP is sent it no longer.
	rev := map[string]any{"folder": "household", "network": "sweet", "id": id}
	if code, b := f.do("POST", "/v1/portal/vouchers/revoke", "tenant", rev); code != 403 {
		t.Fatalf("a viewer revoking: %d %v", code, b)
	}
	if code, b := f.do("POST", "/v1/portal/vouchers/revoke", "griff", rev); code != 200 {
		t.Fatalf("revoke: %d %v", code, b)
	}
	if code, b := f.do("POST", "/v1/portal/vouchers/revoke", "griff", rev); code != 404 {
		t.Fatalf("revoking twice: %d %v", code, b)
	}
	_, _, ap = f.apDo("POST", "/v1/ap/portal", token, map[string]any{"have": ap["version"]}, nil)
	if len(ap["sessions"].(map[string]any)["sweet"].([]any)) != 0 || len(ap["vouchers"].(map[string]any)["sweet"].([]any)) != 2 {
		t.Fatalf("after revoking: %v", ap)
	}
}
