package main

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/WiFiGUY512/aeolus/internal/api"
	"github.com/WiFiGUY512/aeolus/internal/secret"
)

// The manager's SSH key is written into its directory whole, the private
// half for the manager's user alone, and a second start leaves the same two
// files and nothing beside them.
func TestWriteSSHKey(t *testing.T) {
	dir := t.TempDir()
	box, err := secret.LoadOrCreate(filepath.Join(dir, "secret.key"))
	must(t, err)
	a := api.New(nil, nil, box, nil)
	_, public, err := a.ManagerSSHFiles()
	must(t, err)
	want, err := ssh.NewPublicKey(a.ManagerSSHKey().Public().(ed25519.PublicKey))
	must(t, err)

	sshDir := filepath.Join(dir, "ssh")
	for start := 1; start <= 2; start++ {
		got, err := writeSSHKey(a, sshDir)
		if err != nil || got != sshDir {
			t.Fatalf("start %d: writeSSHKey = %q, %v; want %q", start, got, err, sshDir)
		}
		raw, err := os.ReadFile(filepath.Join(sshDir, sshKeyFile))
		must(t, err)
		signer, err := ssh.ParsePrivateKey(raw)
		if err != nil {
			t.Fatalf("start %d: the private key does not read: %v", start, err)
		}
		if !bytes.Equal(signer.PublicKey().Marshal(), want.Marshal()) {
			t.Errorf("start %d: the private key written is not the manager's", start)
		}
		if got, _ := os.ReadFile(filepath.Join(sshDir, sshKeyFile+".pub")); !bytes.Equal(got, public) {
			t.Errorf("start %d: the public key written is %q, want %q", start, got, public)
		}
		// Windows keeps no more of a mode than whether a file may be written.
		if runtime.GOOS != "windows" {
			for name, mode := range map[string]os.FileMode{sshKeyFile: 0o600, sshKeyFile + ".pub": 0o644} {
				st, err := os.Stat(filepath.Join(sshDir, name))
				must(t, err)
				if st.Mode().Perm() != mode {
					t.Errorf("start %d: %s has mode %v, want %v", start, name, st.Mode().Perm(), mode)
				}
			}
		}
		es, err := os.ReadDir(sshDir)
		must(t, err)
		var names []string
		for _, e := range es {
			names = append(names, e.Name())
		}
		if !slices.Equal(names, []string{sshKeyFile, sshKeyFile + ".pub"}) {
			t.Errorf("start %d: the directory holds %v, want the two halves alone", start, names)
		}
	}
}
