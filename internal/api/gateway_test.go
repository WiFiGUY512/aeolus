package api

import (
	"encoding/json"
	"strings"
	"testing"
)

// An internet gateway's state (0470), as the agent's own test prints it, is
// kept; one the manager cannot take is left out, and the rest is not.
func TestGatewayReported(t *testing.T) {
	f := newFixture(t)
	ap, token, version := f.adopted()
	const state = `{"running":true,"online":true,"active":"starlink","since":220,"address":"192.168.1.5/24","router":"192.168.1.1",
		"connections":[{"id":"fiber","port":"lan2","state":"overlap","ago":80,"link":false,"address":"192.168.1.77/24"},
			{"id":"cell","port":"rmnet_data0","state":"no-address","ago":9,"link":true,"why":"CALL_FAILED","says":"the carrier does not know the APN","again":590},
			{"id":"starlink","port":"lan3","state":"up","ago":250,"link":true,"address":"100.64.0.2/10","router":"100.64.0.1","good":250}],
		"moves":[{"ago":220,"from":"fiber","to":"starlink","why":"no-link"}]}`
	send := func(gw string) (kept map[string]any, leftOut any) {
		t.Helper()
		code, _, body := f.apDo("POST", "/v1/ap/state", token, map[string]any{"version": version, "uptime": 60, "openwrt": "25.12.5", "gateway": json.RawMessage(gw)}, nil)
		if code != 200 {
			t.Fatalf("refused: %d %v", code, body)
		}
		_, cfg := f.do("GET", "/v1/aps/"+ap+"/config", "griff", nil)
		rep := cfg["condition"].(map[string]any)["state"].(map[string]any)["report"].(map[string]any)
		if rep["openwrt"] != "25.12.5" {
			t.Fatalf("the rest was not kept: %v", rep)
		}
		kept, _ = rep["gateway"].(map[string]any)
		return kept, body["left_out"]
	}
	if g, left := send(state); g["active"] != "starlink" || len(g["connections"].([]any)) != 3 || len(g["moves"].([]any)) != 1 || left != nil {
		t.Fatalf("kept %v, left out %v", g, left)
	}
	for _, c := range [][2]string{
		{`"state":"up"`, `"state":"fine"`}, {`"id":"fiber"`, `"id":"Fiber <b>"`}, {`"port":"lan2"`, `"port":"../x"`}, {`"ago":80`, `"ago":-1`},
		{`"address":"100.64.0.2/10"`, `"address":"x"`}, {`"router":"100.64.0.1"`, `"router":"x"`}, {`"why":"no-link"`, `"why":"because"`},
		{`"why":"CALL_FAILED"`, `"why":"call failed"`}, {`the carrier does`, `the\ncarrier does`}, {`"again":590`, `"again":-1`}, {`"again":590`, `"again":590.5`},
	} {
		if !strings.Contains(state, c[0]) {
			t.Fatalf("%s is not in the state", c[0])
		}
		if g, left := send(strings.Replace(state, c[0], c[1], 1)); g != nil || left == nil {
			t.Errorf("%s: kept %v, left out %v", c[1], g, left)
		}
	}
	// And an AP is asked to go back to its best connection as to do
	// anything else.
	if code, body := f.do("POST", "/v1/aps/"+ap+"/actions", "griff", map[string]any{"kind": "best-connection"}); code/100 != 2 {
		t.Errorf("best-connection: %d %v", code, body)
	}
}

// A list of APs says how each gateway's internet does, and nothing of an AP
// that is none.
func TestGatewayBrief(t *testing.T) {
	doc := map[string]any{"gateway": map[string]any{"enabled": true, "connections": map[string]any{"a": map[string]any{"name": "A", "order": float64(1), "port": "wan"}}}}
	for _, c := range []struct {
		doc          map[string]any
		report, want string
	}{
		{map[string]any{}, `{"gateway":{"running":true,"online":true}}`, ""},
		{doc, ``, "unknown"},
		{doc, `{}`, "unknown"},
		{doc, `{"gateway":{"running":false,"online":true}}`, "unknown"},
		{doc, `{"gateway":{"running":true,"online":true}}`, "working"},
		{doc, `{"gateway":{"running":true,"online":false}}`, "down"},
	} {
		if got := gatewayBrief(c.doc, json.RawMessage(c.report)); got != c.want {
			t.Errorf("%s: %q, want %q", c.report, got, c.want)
		}
	}
}
