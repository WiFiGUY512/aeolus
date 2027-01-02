package main

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/backup"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/changelog"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
)

// backupOf makes a backup of the manager at p, as the manager makes one:
// its change log copied as it runs, and its key.
func backupOf(t *testing.T, p paths, passphrase, version string) string {
	t.Helper()
	log, err := changelog.Open(p.db, changelog.Options{})
	must(t, err)
	defer log.Close()
	name := filepath.Join(t.TempDir(), "aeolus-backup.tar.gz")
	f, err := os.Create(name)
	must(t, err)
	defer f.Close()
	_, err = backup.Make(f, backup.Options{Version: version, Now: time.Now(), Passphrase: passphrase, Tmp: t.TempDir(),
		Snapshots: []backup.Snapshot{{Name: "aeolus.db", Take: log.CopyTo}},
		Files: []backup.File{{Name: "secret.key", Path: p.key}, {Name: "tls.crt", Path: p.cert, Optional: true},
			{Name: "tls.key", Path: p.tlsKey, Optional: true}}})
	must(t, err)
	return name
}

func restoreArgs(p paths, from string, more ...string) []string {
	return append([]string{"restore", "-from", from, "-db", p.db, "-key", p.key, "-cert", p.cert, "-tls-key", p.tlsKey}, more...)
}

// A manager's backup put back on a new disk is that manager (0374): its
// change log, with the Org and its accounts, and its key.
func TestRestore(t *testing.T) {
	old := newPaths(t)
	token := runInitOK(t, old)
	from := backupOf(t, old, "", "v0.1.0")

	fresh := newPaths(t)
	var out, errOut bytes.Buffer
	// What it holds, and that it is whole, with nothing put back.
	if err := run(restoreArgs(fresh, from, "-list"), &out, &errOut); err != nil {
		t.Fatalf("list: %v\n%s", err, errOut.String())
	}
	if _, err := os.Stat(fresh.db); !os.IsNotExist(err) || !strings.Contains(out.String(), "aeolus.db") || !strings.Contains(out.String(), "nothing was put back") {
		t.Fatalf("list put something back, or said nothing:\n%s", out.String())
	}
	out.Reset()
	if err := run(restoreArgs(fresh, from), &out, &errOut); err != nil {
		t.Fatalf("restore: %v\n%s", err, errOut.String())
	}
	if !strings.Contains(out.String(), "put back: aeolus.db, secret.key") {
		t.Errorf("it said:\n%s", out.String())
	}
	log, err := changelog.Open(fresh.db, changelog.Options{})
	must(t, err)
	state := log.Snapshot()
	// Its next change is numbered past any an AP may hold the version of.
	last := log.Seq()
	e, err := log.Commit("griff", "after the restore", change.Op{Kind: change.AddFolder, Tree: change.Locations, Node: "attic", Name: "Attic", Parent: "example"})
	if err != nil || e.Seq != last+changelog.RestoreGap+1 {
		t.Errorf("the first change after: seq %d after %d (%v)", e.Seq, last, err)
	}
	if who, err := state.Access.Authenticate(token); err != nil || who != "griff" {
		t.Errorf("the admin's token on the manager put back: %q, %v", who, err)
	}
	was, _ := os.ReadFile(old.key)
	is, _ := os.ReadFile(fresh.key)
	if !bytes.Equal(was, is) || len(is) == 0 {
		t.Error("the key put back is not the manager's")
	}

	// A manager that runs keeps the restore out.
	if err := run(restoreArgs(fresh, from, "-force"), &out, &errOut); !errors.Is(err, changelog.ErrInUse) {
		t.Errorf("restore over a running manager: %v", err)
	}
	log.Close()

	// One that is there is not replaced unasked; asked, it is kept beside.
	if err := run(restoreArgs(fresh, from), &out, &errOut); err == nil || !strings.Contains(err.Error(), "-force") {
		t.Errorf("restore over a manager's files: %v", err)
	}
	must(t, os.WriteFile(fresh.db+"-wal", []byte("an old log"), 0o600))
	if err := run(restoreArgs(fresh, from, "-force"), &out, &errOut); err != nil {
		t.Fatalf("restore -force: %v\n%s", err, errOut.String())
	}
	for _, kept := range []string{fresh.db + beforeRestore, fresh.key + beforeRestore} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("what was there is not kept: %v", err)
		}
	}
	if _, err := os.Stat(fresh.db + "-wal"); !os.IsNotExist(err) {
		t.Error("the old database's log is left beside the one put back")
	}
	again, err := changelog.Open(fresh.db, changelog.Options{})
	must(t, err)
	again.Close()
}

// Going back to an older release with a backup that holds no records
// (0374): records a newer release left, which this one would not start on,
// are set aside, and those it can read stay.
func TestRestoreSetsNewerRecordsAside(t *testing.T) {
	old := newPaths(t)
	runInitOK(t, old)
	from := backupOf(t, old, "", "v0.1.0")
	conds := filepath.Join(filepath.Dir(old.db), "conditions.db")
	s, err := conditions.Open(conds, nil)
	must(t, err)
	must(t, s.Close())

	var out, errOut bytes.Buffer
	must(t, run(restoreArgs(old, from, "-force"), &out, &errOut))
	if _, err := os.Stat(conds); err != nil {
		t.Fatalf("records this release can read were not left: %v", err)
	}

	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(conds))
	must(t, err)
	_, err = db.Exec(`PRAGMA user_version = 9999`)
	must(t, err)
	must(t, db.Close())
	if err := run(restoreArgs(old, from), &out, &errOut); err == nil {
		t.Error("newer records were set aside unasked")
	}
	out.Reset()
	must(t, run(restoreArgs(old, from, "-force"), &out, &errOut))
	if _, err := os.Stat(conds + beforeRestore); err != nil {
		t.Errorf("the newer records are not kept beside: %v", err)
	}
	if !strings.Contains(out.String(), "it is set aside, and that begins again") {
		t.Errorf("it said:\n%s", out.String())
	}
	s, err = conditions.Open(conds, nil)
	if err != nil {
		t.Fatalf("this release does not start on what is there: %v", err)
	}
	must(t, s.Close())
}

// A sealed backup takes its passphrase, and one a newer release made is
// not put back by an older one.
func TestRestoreRefuses(t *testing.T) {
	old := newPaths(t)
	runInitOK(t, old)
	var out, errOut bytes.Buffer

	sealed := backupOf(t, old, "correct horse battery", "v0.1.0")
	fresh := newPaths(t)
	if err := run(restoreArgs(fresh, sealed), &out, &errOut); err == nil || !strings.Contains(err.Error(), "-passphrase-file") {
		t.Errorf("a sealed backup without its passphrase: %v", err)
	}
	pass := filepath.Join(t.TempDir(), "pass")
	must(t, os.WriteFile(pass, []byte("not it\n"), 0o600))
	if err := run(restoreArgs(fresh, sealed, "-passphrase-file", pass), &out, &errOut); !errors.Is(err, backup.ErrPassphrase) {
		t.Errorf("with another passphrase: %v", err)
	}
	if _, err := os.Stat(fresh.db); !os.IsNotExist(err) {
		t.Error("a backup that did not open put something back")
	}
	must(t, os.WriteFile(pass, []byte("correct horse battery\r\n"), 0o600))
	if err := run(restoreArgs(fresh, sealed, "-passphrase-file", pass), &out, &errOut); err != nil {
		t.Errorf("with its passphrase: %v\n%s", err, errOut.String())
	}

	was := version
	version = "v0.5.0-abc1234"
	defer func() { version = was }()
	newer := backupOf(t, old, "", "v0.6.0-def5678")
	other := newPaths(t)
	if err := run(restoreArgs(other, newer), &out, &errOut); err == nil || !strings.Contains(err.Error(), "newer than this one") {
		t.Errorf("a newer release's backup: %v", err)
	}
	if err := run(restoreArgs(other, newer, "-force"), &out, &errOut); err != nil {
		t.Errorf("and with -force: %v", err)
	}

	// Not a backup at all.
	junk := filepath.Join(t.TempDir(), "junk")
	must(t, os.WriteFile(junk, []byte("not a backup"), 0o600))
	if err := run(restoreArgs(newPaths(t), junk), &out, &errOut); err == nil {
		t.Error("a file that is no backup was put back")
	}
}

// A certificate here that is newer than the backup's is the one the APs
// know the manager by: it is kept, unless told otherwise (0375).
func TestRestoreKeepsANewerCertificate(t *testing.T) {
	made := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	old := newPaths(t)
	runInitOK(t, old)
	must(t, managercert.Make(old.cert, old.tlsKey, []string{"aeolus.example.com"}, nil, made))
	from := backupOf(t, old, "", "v0.1.0")
	was, err := managercert.Load(old.cert, old.tlsKey)
	must(t, err)

	// The host renewed its certificate since.
	here := newPaths(t)
	must(t, managercert.Make(here.cert, here.tlsKey, []string{"aeolus.example.com"}, nil, made.AddDate(1, 7, 0)))
	newer, err := managercert.Load(here.cert, here.tlsKey)
	must(t, err)
	var out, errOut bytes.Buffer
	if err := run(restoreArgs(here, from), &out, &errOut); err != nil {
		t.Fatalf("restore: %v\n%s", err, errOut.String())
	}
	now, err := managercert.Load(here.cert, here.tlsKey)
	must(t, err)
	if now.SHA256 != newer.SHA256 || !strings.Contains(out.String(), "it is kept") || !strings.Contains(out.String(), "put back: aeolus.db, secret.key") {
		t.Errorf("the newer certificate was not kept:\n%s", out.String())
	}
	// Told to, the backup's is put back, and the newer one kept beside.
	out.Reset()
	if err := run(restoreArgs(here, from, "-force", "-old-certificate"), &out, &errOut); err != nil {
		t.Fatalf("restore -old-certificate: %v\n%s", err, errOut.String())
	}
	now, err = managercert.Load(here.cert, here.tlsKey)
	must(t, err)
	if now.SHA256 != was.SHA256 {
		t.Error("the backup's certificate was not put back when told to")
	}
	if kept, err := managercert.Load(here.cert+beforeRestore, here.tlsKey+beforeRestore); err != nil || kept.SHA256 != newer.SHA256 {
		t.Errorf("the newer one is not kept beside: %v", err)
	}
	// A backup's certificate that is the newer one takes the place of an
	// older one here, as any file of the backup's does.
	older := newPaths(t)
	must(t, managercert.Make(older.cert, older.tlsKey, []string{"aeolus.example.com"}, nil, made.AddDate(-1, 0, 0)))
	if err := run(restoreArgs(older, from, "-force"), &out, &errOut); err != nil {
		t.Fatalf("restore over an older certificate: %v\n%s", err, errOut.String())
	}
	if now, err := managercert.Load(older.cert, older.tlsKey); err != nil || now.SHA256 != was.SHA256 {
		t.Errorf("the backup's newer certificate was not put back: %v", err)
	}
}
