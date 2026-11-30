package wholefile

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// beside is what is in a file's directory, by name.
func beside(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "record.json")

	// A file that was not there is made, with the mode asked for.
	if err := Write(p, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); string(got) != "one" {
		t.Errorf("a new file holds %q, want %q", got, "one")
	}
	// Windows keeps no more of a mode than whether a file may be written.
	if st, err := os.Stat(p); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("a new file's mode is %v, want 0600", st.Mode().Perm())
	}

	// One that was there is replaced, and takes the mode asked for now.
	if err := Write(p, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); string(got) != "two" {
		t.Errorf("a replaced file holds %q, want %q", got, "two")
	}
	if st, err := os.Stat(p); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm() != 0o644 {
		t.Errorf("a replaced file's mode is %v, want 0644", st.Mode().Perm())
	}
	if got := beside(t, dir); len(got) != 1 || got[0] != "record.json" {
		t.Errorf("after two writes the directory holds %v, want record.json alone", got)
	}
}

// A rename that fails leaves the file as it was, and no .new beside it.
func TestWriteLeavesTheOldFileWhole(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "record.json")
	if err := Write(p, []byte("as it was"), 0o644); err != nil {
		t.Fatal(err)
	}

	failed := errors.New("the rename failed")
	var from, to string
	rename = func(a, b string) error {
		from, to = a, b
		// What was to be renamed is all there by now.
		if got, _ := os.ReadFile(a); string(got) != "the new one" {
			t.Errorf("at the rename %s holds %q, want %q", filepath.Base(a), got, "the new one")
		}
		return failed
	}
	t.Cleanup(func() { rename = os.Rename })

	if err := Write(p, []byte("the new one"), 0o644); !errors.Is(err, failed) {
		t.Fatalf("Write = %v, want the rename's own error", err)
	}
	if from != p+".new" || to != p {
		t.Errorf("renamed %q to %q, want %q to %q", from, to, p+".new", p)
	}
	if got, _ := os.ReadFile(p); string(got) != "as it was" {
		t.Errorf("after a failed rename the file holds %q, want %q", got, "as it was")
	}
	if got := beside(t, dir); len(got) != 1 || got[0] != "record.json" {
		t.Errorf("after a failed rename the directory holds %v, want record.json alone", got)
	}
}

// The same of a rename the system itself refuses: a file cannot be renamed
// over a directory that holds something.
func TestWriteOverADirectory(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "record.json")
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "kept"), []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(p, []byte("the new one"), 0o644); err == nil {
		t.Fatal("Write over a directory = nil, want an error")
	}
	if got, _ := os.ReadFile(filepath.Join(p, "kept")); string(got) != "kept" {
		t.Errorf("what the directory held is now %q, want %q", got, "kept")
	}
	if got := beside(t, dir); len(got) != 1 || got[0] != "record.json" {
		t.Errorf("after a refused rename the directory holds %v, want record.json alone", got)
	}
}

// A file that cannot be written beside leaves nothing either.
func TestWriteWhereThereIsNoDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := Write(filepath.Join(dir, "none", "record.json"), []byte("x"), 0o644); err == nil {
		t.Fatal("Write into no directory = nil, want an error")
	}
	if got := beside(t, dir); len(got) != 0 {
		t.Errorf("the directory holds %v, want nothing", got)
	}
}
