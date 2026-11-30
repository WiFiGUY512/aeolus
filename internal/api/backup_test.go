package api

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/backup"
	"github.com/WiFiGUY512/aeolus/internal/changelog"
	"github.com/WiFiGUY512/aeolus/internal/schema"
	"github.com/WiFiGUY512/aeolus/internal/secret"
)

// backing gives the fixture's manager a directory to keep backups of
// itself in, and a certificate and key to put in them.
func (f *fixture) backing() string {
	f.t.Helper()
	dir := filepath.Join(f.dir, "backups")
	must(f.t, os.WriteFile(filepath.Join(f.dir, "tls.crt"), []byte("a certificate"), 0o644))
	must(f.t, os.WriteFile(filepath.Join(f.dir, "tls.key"), []byte("its key"), 0o600))
	f.api.WithBackups(Backups{Dir: dir, Key: filepath.Join(f.dir, "secret.key"), Cert: filepath.Join(f.dir, "tls.crt"), TLSKey: filepath.Join(f.dir, "tls.key")})
	return dir
}

func (f *fixture) setAtOrg(values map[string]any) {
	f.t.Helper()
	if code, b := f.change("griff", map[string]any{"kind": "set", "tree": "locations", "node": "example", "values": values}); code != 200 {
		f.t.Fatalf("set %v: %d %v", values, code, b)
	}
}

// The manager's backups of itself (0374): an admin at the Org lists them
// and asks for one; it holds the change log, the sign-ins and the keys,
// and what it holds opens as the manager it was made of. One that is not
// sealed stays on the host; with a passphrase set, the next is sealed and
// can be taken away.
func TestBackups(t *testing.T) {
	f := newFixture(t)
	dir := f.backing()

	if code, _ := f.do("GET", "/v1/backups", "claude", nil); code != 404 {
		t.Errorf("an operator reads the backups: %d", code)
	}
	if code, _ := f.do("POST", "/v1/backups", "claude", map[string]any{}); code != 404 {
		t.Errorf("an operator makes a backup: %d", code)
	}
	code, list := f.do("GET", "/v1/backups", "griff", nil)
	if code != 200 || list["kept"] != true || list["every"] != float64(24) || list["keep"] != float64(7) || list["sealed"] != false || len(list["backups"].([]any)) != 0 {
		t.Fatalf("before any: %d %v", code, list)
	}

	code, made := f.do("POST", "/v1/backups", "griff", map[string]any{})
	if code != 201 || made["sealed"] != false || made["records"] != false || made["size"].(float64) <= 0 {
		t.Fatalf("a backup: %d %v", code, made)
	}
	name := made["name"].(string)
	if !backupName.MatchString(name) {
		t.Fatalf("its name: %q", name)
	}
	// In the clear, it stays on the host.
	if code, _, body := f.file("/v1/backups/"+name, "griff"); code != 409 || !strings.Contains(string(body), "not sealed") {
		t.Errorf("an unsealed backup handed out: %d %s", code, body)
	}

	// What it holds is the manager: its change log replays to the same
	// Org, and its key opens what it sealed.
	out := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	must(t, err)
	m, put, err := backup.Restore(bytes.NewReader(raw), "", func(n string) (string, bool) { return filepath.Join(out, n), true })
	must(t, err)
	if strings.Join(put, " ") != "aeolus.db secret.key sessions.db tls.crt tls.key" || m.Full {
		t.Fatalf("it holds %v (full %v)", put, m.Full)
	}
	sch, err := schema.V1()
	must(t, err)
	again, err := changelog.Open(filepath.Join(out, "aeolus.db"), changelog.Options{Check: Check(sch)})
	must(t, err)
	defer again.Close()
	state := again.Snapshot()
	if state == nil || state.Org.Locations.Root() != "example" {
		t.Fatalf("the log put back holds no Org")
	}
	box, err := secret.Load(filepath.Join(out, "secret.key"))
	must(t, err)
	r, ok := state.Org.Services.Resolve("household", "network.sweet.passphrase")
	if !ok {
		t.Fatal("the passphrase is not in the log put back")
	}
	if v, err := box.Open("network.sweet.passphrase", r.Value); err != nil || v != passphrase {
		t.Errorf("the key put back opens the passphrase as %v (%v)", v, err)
	}

	// A passphrase: an admin's to set, and the next backup is sealed with
	// it.
	if code, _ := f.change("claude", map[string]any{"kind": "set", "tree": "locations", "node": "example", "values": map[string]any{"system.backup.keep": 3}}); code == 200 {
		t.Error("an operator set how many backups are kept")
	}
	f.setAtOrg(map[string]any{"system.backup.passphrase": "correct horse battery", "system.backup.keep": 2})
	// A name is of its second: the next is made in another.
	time.Sleep(1100 * time.Millisecond)
	code, sealed := f.do("POST", "/v1/backups", "griff", map[string]any{})
	if code != 201 || sealed["sealed"] != true {
		t.Fatalf("a sealed backup: %d %v", code, sealed)
	}
	code, head, body := f.file("/v1/backups/"+sealed["name"].(string), "griff")
	if code != 200 || !strings.Contains(head.Get("Content-Disposition"), sealed["name"].(string)) {
		t.Fatalf("a sealed backup handed out: %d %v", code, head)
	}
	if _, err := backup.Read(bytes.NewReader(body), ""); err != backup.ErrSealed {
		t.Errorf("read without its passphrase: %v", err)
	}
	if m, err := backup.Read(bytes.NewReader(body), "correct horse battery"); err != nil || len(m.Files) != 5 {
		t.Errorf("read with its passphrase: %v %v", m, err)
	}
	if code, _, _ := f.file("/v1/backups/"+sealed["name"].(string), "claude"); code != 404 {
		t.Errorf("an operator takes a backup: %d", code)
	}
	if code, _, _ := f.file("/v1/backups/..%2Fsecret.key", "griff"); code != 404 {
		t.Errorf("a name that is no backup's: %d", code)
	}

	// Two are kept: a third lets go of the first.
	time.Sleep(1100 * time.Millisecond)
	if code, b := f.do("POST", "/v1/backups", "griff", map[string]any{}); code != 201 {
		t.Fatalf("a third: %d %v", code, b)
	}
	_, list = f.do("GET", "/v1/backups", "griff", nil)
	kept := list["backups"].([]any)
	if len(kept) != 2 || list["sealed"] != true || list["keep"] != float64(2) {
		t.Fatalf("kept: %v", list)
	}
	for _, k := range kept {
		if k.(map[string]any)["name"] == name {
			t.Errorf("the first is still kept")
		}
	}
	// And one is let go of by hand.
	last := kept[1].(map[string]any)["name"].(string)
	if code, _ := f.do("DELETE", "/v1/backups/"+last, "griff", nil); code != 200 {
		t.Errorf("letting go of one: %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, last)); !os.IsNotExist(err) {
		t.Errorf("it is still there: %v", err)
	}
}

// With the APs' records it is made as the request returns, and holds them.
func TestBackupWithRecords(t *testing.T) {
	f := newFixture(t)
	dir := f.backing()
	if code, b := f.do("POST", "/v1/backups", "griff", map[string]any{"records": true}); code != 202 || b["making"] != true {
		t.Fatalf("asked: %d %v", code, b)
	}
	var kept []backupKept
	for i := 0; i < 100 && len(kept) == 0; i++ {
		time.Sleep(50 * time.Millisecond)
		kept = backupsKept(dir)
	}
	if len(kept) != 1 || !kept[0].Records {
		t.Fatalf("kept: %+v", kept)
	}
	raw, err := os.ReadFile(filepath.Join(dir, kept[0].Name))
	must(t, err)
	m, err := backup.Read(bytes.NewReader(raw), "")
	if err != nil || !m.Full || len(m.Files) != 6 {
		t.Errorf("it holds %+v (%v)", m, err)
	}
}

// By itself (0374): one where there is none, none more while the newest is
// young, none at all where the Org says 0; and what a backup stopped half
// made left is cleared away.
func TestBackupsByThemselves(t *testing.T) {
	f := newFixture(t)
	dir := f.backing()
	must(t, os.MkdirAll(dir, 0o700))
	must(t, os.WriteFile(filepath.Join(dir, backupHalf+"123"), []byte("half"), 0o600))
	once := func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		f.api.Backups(ctx, time.Hour)
	}
	once()
	if kept := backupsKept(dir); len(kept) != 1 {
		t.Fatalf("after the first look: %+v", kept)
	}
	if _, err := os.Stat(filepath.Join(dir, backupHalf+"123")); !os.IsNotExist(err) {
		t.Errorf("the half-made one is still there")
	}
	once()
	if kept := backupsKept(dir); len(kept) != 1 {
		t.Fatalf("after the second look: %+v", kept)
	}
	// An old one alone: another is due.
	first := backupsKept(dir)[0].Name
	old := "aeolus-backup-" + time.Now().Add(-25*time.Hour).UTC().Format(backupStamp) + ".tar.gz"
	must(t, os.Rename(filepath.Join(dir, first), filepath.Join(dir, old)))
	once()
	if kept := backupsKept(dir); len(kept) != 2 || kept[1].Name != old {
		t.Fatalf("with an old one: %+v", kept)
	}
	// Set to none, none is made.
	for _, k := range backupsKept(dir) {
		must(t, os.Remove(filepath.Join(dir, k.Name)))
	}
	f.setAtOrg(map[string]any{"system.backup.every": 0})
	once()
	if kept := backupsKept(dir); len(kept) != 0 {
		t.Fatalf("with every 0: %+v", kept)
	}
}

// A backup that was due and not made is an alert of the Org's, an admin's
// to see (0374).
func TestBackupAlert(t *testing.T) {
	f := newFixture(t)
	// A directory that cannot be: a file is in its place.
	blocked := filepath.Join(f.dir, "blocked")
	must(t, os.WriteFile(blocked, []byte("x"), 0o600))
	f.api.WithBackups(Backups{Dir: filepath.Join(blocked, "backups"), Key: filepath.Join(f.dir, "secret.key")})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.api.Backups(ctx, time.Hour)

	has := func(as, under string) bool {
		path := "/v1/alerts"
		if under != "" {
			path += "?under=" + under
		}
		code, body := f.do("GET", path, as, nil)
		if code != 200 {
			t.Fatalf("alerts as %s: %d %v", as, code, body)
		}
		for _, a := range body["alerts"].([]any) {
			if m := a.(map[string]any); m["kind"] == "backup-failed" {
				if m["ap"] != "example" || m["severity"] != "warning" || !strings.Contains(m["message"].(string), "it has none") {
					t.Errorf("the alert: %v", m)
				}
				return true
			}
		}
		return false
	}
	if !has("griff", "") || !has("griff", "example") {
		t.Error("the admin is not told the backup failed")
	}
	if has("griff", "house") {
		t.Error("the alert is shown below the Org")
	}
	if has("claude", "") {
		t.Error("an operator is told of the manager's backups")
	}
	code, list := f.do("GET", "/v1/backups", "griff", nil)
	if code != 200 || list["error"] == "" {
		t.Errorf("the list does not say why: %d %v", code, list)
	}
}

// The backups' settings are the manager's own (0374): no AP is sent them,
// their passphrase least of all, and setting them gives no AP a new
// version.
func TestBackupSettingsReachNoAP(t *testing.T) {
	f := newFixture(t)
	_, token, version := f.adopted()
	f.setAtOrg(map[string]any{"system.backup.passphrase": "correct horse battery", "system.backup.every": 12, "system.backup.records": true})
	code, _, cfg := f.apDo("GET", "/v1/ap/config", token, nil, nil)
	b, _ := json.Marshal(cfg)
	if code != 200 || strings.Contains(string(b), "backup") || strings.Contains(string(b), "correct horse") {
		t.Errorf("the AP's config has the backups in it: %d %s", code, b)
	}
	if cfg["version"] != version {
		t.Errorf("the AP's version went from %v to %v", version, cfg["version"])
	}
	// And no one is told the passphrase.
	_, page := f.do("GET", "/v1/trees/locations/nodes/example", "griff", nil)
	b, _ = json.Marshal(page)
	if strings.Contains(string(b), "correct horse") || !strings.Contains(string(b), "system.backup.passphrase") {
		t.Errorf("the Org's page: the passphrase is told, or not there")
	}
}
