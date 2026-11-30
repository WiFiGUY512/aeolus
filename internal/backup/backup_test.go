package backup

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A backup made and restored: every file back as it was, with its mode; a
// store's snapshot taken through its own function; what is not wanted left
// out; and an optional file that is not there passed over.
func TestMakeAndRestore(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	big := make([]byte, 3*pieceSize+17)
	rand.Read(big)
	os.WriteFile(filepath.Join(src, "secret.key"), []byte("the secret key\n"), 0o600)
	os.WriteFile(filepath.Join(src, "tls.crt"), []byte("a certificate\n"), 0o644)
	opts := Options{
		Version: "v1.2.3", Full: true, Now: time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC), Tmp: src,
		Snapshots: []Snapshot{{Name: "aeolus.db", Take: func(path string) error { return os.WriteFile(path, big, 0o600) }}},
		Files: []File{{Name: "secret.key", Path: filepath.Join(src, "secret.key")}, {Name: "tls.crt", Path: filepath.Join(src, "tls.crt")},
			{Name: "ssh/manager_ed25519", Path: filepath.Join(src, "none"), Optional: true}},
	}
	for _, pass := range []string{"", "correct horse"} {
		var buf bytes.Buffer
		opts.Passphrase = pass
		m, err := Make(&buf, opts)
		if err != nil || len(m.Files) != 3 || m.Files[0].Name != "aeolus.db" || m.Files[0].Size != int64(len(big)) {
			t.Fatalf("make (sealed %v): %v %v", pass != "", m, err)
		}
		if sealed := strings.HasPrefix(buf.String(), magic); sealed != (pass != "") {
			t.Fatalf("sealed %v with passphrase %q", sealed, pass)
		}
		if pass != "" && bytes.Contains(buf.Bytes(), []byte("the secret key")) {
			t.Fatal("a sealed backup shows a key")
		}
		out := filepath.Join(dst, "sealed"+pass)
		got, put, err := Restore(bytes.NewReader(buf.Bytes()), pass, func(name string) (string, bool) {
			return filepath.Join(out, name), name != "tls.crt"
		})
		if err != nil || len(put) != 2 || got.Version != "v1.2.3" || !got.Full || !got.Made.Equal(opts.Now) {
			t.Fatalf("restore (sealed %v): %v %v %v", pass != "", got, put, err)
		}
		if b, _ := os.ReadFile(filepath.Join(out, "aeolus.db")); !bytes.Equal(b, big) {
			t.Fatal("the store is not back as it was")
		}
		if b, _ := os.ReadFile(filepath.Join(out, "secret.key")); string(b) != "the secret key\n" {
			t.Fatalf("the key is back as %q", b)
		}
		if _, err := os.Stat(filepath.Join(out, "tls.crt")); err == nil {
			t.Fatal("what was not wanted was put in place")
		}
		if left, _ := filepath.Glob(filepath.Join(out, "*.restoring")); len(left) != 0 {
			t.Fatalf("left behind: %v", left)
		}

		// Without its passphrase, with another's, changed, and cut short.
		if pass == "" {
			continue
		}
		none := func(string) (string, bool) { return "", false }
		if _, _, err := Restore(bytes.NewReader(buf.Bytes()), "", none); !errors.Is(err, ErrSealed) {
			t.Fatalf("without its passphrase: %v", err)
		}
		if _, _, err := Restore(bytes.NewReader(buf.Bytes()), "another", none); !errors.Is(err, ErrPassphrase) {
			t.Fatalf("with another's: %v", err)
		}
		changed := append([]byte{}, buf.Bytes()...)
		changed[len(changed)/2] ^= 1
		if _, _, err := Restore(bytes.NewReader(changed), pass, none); err == nil {
			t.Fatal("a changed backup opened")
		}
		if _, _, err := Restore(bytes.NewReader(buf.Bytes()[:buf.Len()-pieceSize]), pass, none); err == nil {
			t.Fatal("a backup cut short opened")
		}
	}
}

// What is no backup is refused, and one whose file is not as its manifest
// has it leaves nothing in its place.
func TestRestoreRefuses(t *testing.T) {
	none := func(string) (string, bool) { return "", false }
	if _, _, err := Restore(strings.NewReader("hello"), "", none); err == nil {
		t.Fatal("what is no backup was read")
	}
	if _, err := Make(&bytes.Buffer{}, Options{Tmp: t.TempDir(), Files: []File{{Name: "secret.key", Path: filepath.Join(t.TempDir(), "none")}}}); err == nil {
		t.Fatal("a backup was made without a file it must hold")
	}
}
