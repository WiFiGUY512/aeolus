package api

import (
	"testing"
	"time"
)

// A network's portal through the API (0371): what an AP says it let on is
// kept and told to the network's APs, a person sees it and ends it, and a
// held request answers when the list changes.
func TestPortalThroughTheAPI(t *testing.T) {
	f := newFixture(t)
	_, token, _ := f.adopted()
	sessions := func(b map[string]any) []any {
		s, _ := b["sessions"].(map[string]any)
		list, _ := s["sweet"].([]any)
		return list
	}

	// An AP none of whose networks has a portal is told of no one, and what
	// it says of a network without one is passed over.
	now := time.Now().Unix()
	said := func(mac string, until, at int64) map[string]any {
		return map[string]any{"network": "sweet", "mac": mac, "until": until, "at": at}
	}
	code, _, got := f.apDo("POST", "/v1/ap/portal", token, map[string]any{"have": "", "said": []any{said("02:00:00:00:00:01", now+3600, now)}}, nil)
	if code != 200 || len(got["sessions"].(map[string]any)) != 0 {
		t.Fatalf("no portal: %d %v", code, got)
	}

	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "services", "node": "household",
		"values": map[string]any{"network.sweet.portal": "click", "network.sweet.portal_title": "Home Wi-Fi", "network.sweet.portal_session": 60}}); code != 200 {
		t.Fatalf("portal: %d %v", code, b)
	}
	for name, v := range map[string]map[string]any{
		"a kind there is none of": {"network.sweet.portal": "sms"},
		"a session too short":     {"network.sweet.portal_session": 1},
		"a garden by name":        {"network.sweet.portal_garden": []string{"printer.local"}},
	} {
		if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "services", "node": "household", "values": v}); code != 400 {
			t.Errorf("%s: %d %v", name, code, b)
		}
	}

	// The AP lets one on, and says so with what is no client and what is
	// another network's: told back at once, the one it let on.
	// As the agent's portal sends it: the version it has, none yet, the
	// networks it serves, and whom it let on.
	code, _, got = f.apDo("POST", "/v1/ap/portal?wait=20", token, map[string]any{"have": nil, "networks": []string{"sweet"}, "said": []any{
		said("02:00:00:00:00:01", now+3600, now), said("nonsense", now+3600, now), said("02:00:00:00:00:02", now-5, now-3600),
		map[string]any{"network": "guest", "mac": "02:00:00:00:00:03", "until": now + 3600, "at": now},
		said("02:00:00:00:00:04", now+400*86400, now),
	}}, nil)
	version, _ := got["version"].(string)
	list := sessions(got)
	if code != 200 || version == "" || len(list) != 2 {
		t.Fatalf("let on: %d %v", code, got)
	}
	first := list[0].(map[string]any)
	long := list[1].(map[string]any)
	if first["mac"] != "02:00:00:00:00:01" || first["until"] != float64(now+3600) || long["mac"] != "02:00:00:00:00:04" ||
		long["until"].(float64) > float64(time.Now().Add(portalLongest).Unix()) {
		t.Fatalf("let on: %v", list)
	}
	// With the list it has, and nothing to say, nothing new.
	if code, _, _ := f.apDo("POST", "/v1/ap/portal?wait=0", token, map[string]any{"have": version}, nil); code != 304 {
		t.Fatalf("unchanged: %d", code)
	}

	// A person sees who is let on; a viewer may read, and not end.
	code, seen := f.do("GET", "/v1/portal/sessions?folder=household&network=sweet", "tenant", nil)
	if code != 200 || seen["live"] != 2.0 || seen["can_end"] != false || len(seen["sessions"].([]any)) != 2 {
		t.Fatalf("list: %d %v", code, seen)
	}
	if code, _ := f.do("GET", "/v1/portal/sessions?folder=guest&network=guest", "tenant", nil); code != 404 {
		t.Fatalf("list where tenant has no role: %d", code)
	}
	end := map[string]any{"folder": "household", "network": "sweet", "mac": "02:00:00:00:00:01"}
	if code, b := f.do("POST", "/v1/portal/sessions/end", "tenant", end); code != 403 {
		t.Fatalf("a viewer ending: %d %v", code, b)
	}

	// A held request answers when a person ends one.
	type answer struct {
		code int
		body map[string]any
	}
	held := make(chan answer, 1)
	go func() {
		code, _, b := f.apDo("POST", "/v1/ap/portal?wait=20", token, map[string]any{"have": version}, nil)
		held <- answer{code, b}
	}()
	time.Sleep(1200 * time.Millisecond)
	if code, b := f.do("POST", "/v1/portal/sessions/end", "griff", end); code != 200 {
		t.Fatalf("end: %d %v", code, b)
	}
	select {
	case a := <-held:
		if a.code != 200 || a.body["version"] == version || len(sessions(a.body)) != 1 {
			t.Fatalf("after ending: %d %v", a.code, a.body)
		}
		version, _ = a.body["version"].(string)
	case <-time.After(10 * time.Second):
		t.Fatal("the held request did not answer")
	}
	if code, b := f.do("POST", "/v1/portal/sessions/end", "griff", end); code != 404 {
		t.Fatalf("ending one that is ended: %d %v", code, b)
	}

	// The AP, still holding the one that was ended, says it again: it stays
	// ended, and the AP is told so. Agreeing anew after that lets it on.
	code, _, got = f.apDo("POST", "/v1/ap/portal", token, map[string]any{"have": version, "said": []any{said("02:00:00:00:00:01", now+3600, now-10)}}, nil)
	if code != 200 || len(sessions(got)) != 1 {
		t.Fatalf("said again after its end: %d %v", code, got)
	}
	later := time.Now().Unix() + 2
	time.Sleep(2100 * time.Millisecond)
	code, _, got = f.apDo("POST", "/v1/ap/portal", token, map[string]any{"have": version, "said": []any{said("02:00:00:00:00:01", later+3600, later)}}, nil)
	if code != 200 || len(sessions(got)) != 2 {
		t.Fatalf("agreed anew: %d %v", code, got)
	}
	_, seen = f.do("GET", "/v1/portal/sessions?folder=household&network=sweet", "griff", nil)
	if seen["live"] != 2.0 || seen["can_end"] != true {
		t.Fatalf("list after: %v", seen)
	}
}
