package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/backup"
	"github.com/WiFiGUY512/aeolus/internal/changelog"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
)

// beforeRestore ends the name a file is kept under when a restore takes
// its place.
const beforeRestore = ".before-restore"

// runRestore puts one of the manager's backups of itself back (0374), on
// the manager's host, with the service stopped: its change log, its
// sign-ins, its secret key, its TLS certificate and key, and, where the
// backup holds them, what it has recorded of the APs. The backup is read
// to its end and checked before anything is touched. A manager's files
// that are there already are refused, or with -force kept beside, their
// names ending .before-restore.
func runRestore(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "the backup to put back")
	passFile := fs.String("passphrase-file", "", "a file whose first line is the backup's passphrase, for a sealed one; - reads it from standard input")
	db := fs.String("db", "/var/lib/aeolus/aeolus.db", "change log database")
	keyPath := fs.String("key", "/etc/aeolus/secret.key", "secret key file")
	certPath := fs.String("cert", "/etc/aeolus/tls.crt", "TLS certificate")
	tlsKeyPath := fs.String("tls-key", "/etc/aeolus/tls.key", "TLS private key")
	condsPath := fs.String("conditions", "", "conditions database (default: conditions.db beside the change log)")
	sessionsPath := fs.String("sessions", "", "sign-in sessions (default: sessions.db beside the change log)")
	list := fs.Bool("list", false, "say what the backup holds, check that it is whole, and put nothing back")
	oldCert := fs.Bool("old-certificate", false, "put the backup's certificate back though the one here is newer: the APs that hold the newer one alone then no longer know the manager")
	force := fs.Bool("force", false, "take the place of a manager's files that are there, kept beside as *"+beforeRestore+"; and put back a backup a newer release made")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *from == "" {
		return errors.New("restore needs -from, the backup to put back")
	}
	if *condsPath == "" {
		*condsPath = filepath.Join(filepath.Dir(*db), "conditions.db")
	}
	if *sessionsPath == "" {
		*sessionsPath = filepath.Join(filepath.Dir(*db), "sessions.db")
	}
	places := map[string]string{"aeolus.db": *db, "sessions.db": *sessionsPath, "conditions.db": *condsPath,
		"secret.key": *keyPath, "tls.crt": *certPath, "tls.key": *tlsKeyPath,
		// The certificate's renewal, as far as it was (0375).
		"tls.next.crt": managercert.Beside(*certPath, "next"), "tls.next.key": managercert.Beside(*tlsKeyPath, "next"),
		"tls.prev.crt": managercert.Beside(*certPath, "prev")}
	certNames := []string{"tls.crt", "tls.key", "tls.next.crt", "tls.next.key", "tls.prev.crt"}

	passphrase := ""
	if *passFile != "" {
		var in io.Reader = os.Stdin
		if *passFile != "-" {
			f, err := os.Open(*passFile)
			if err != nil {
				return err
			}
			defer f.Close()
			in = f
		}
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && line == "" {
			return fmt.Errorf("the passphrase: %w", err)
		}
		passphrase = strings.TrimRight(line, "\r\n")
	}
	f, err := os.Open(*from)
	if err != nil {
		return err
	}
	defer f.Close()

	// All of it is read and checked before anything is touched; its
	// certificate is taken out as it is, to be held against the one here.
	scratch, err := os.MkdirTemp("", "aeolus-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	m, _, err := backup.Restore(f, passphrase, func(name string) (string, bool) {
		return filepath.Join(scratch, name), name == "tls.crt"
	})
	switch {
	case errors.Is(err, backup.ErrSealed):
		return errors.New("the backup is sealed: give its passphrase with -passphrase-file")
	case err != nil:
		return err
	}
	// A certificate here that is newer than the backup's is the one the
	// APs know the manager by now (0375): it is kept, with its key and
	// what there is of its renewal, unless told otherwise.
	if here, err := managercert.Load(*certPath, *tlsKeyPath); err == nil && !*oldCert {
		if was, err := managercert.LoadCert(filepath.Join(scratch, "tls.crt")); err == nil && here.Leaf.NotBefore.After(was.Leaf.NotBefore) {
			fmt.Fprintf(stdout, "the certificate here is newer than the backup's (of %s, the backup's of %s): it is kept, as the one the APs know the manager by\n",
				here.Leaf.NotBefore.UTC().Format("2006-01-02"), was.Leaf.NotBefore.UTC().Format("2006-01-02"))
			for _, n := range certNames {
				delete(places, n)
			}
		}
	}
	fmt.Fprintf(stdout, "backup of %s, made by Aeolus %s\n", m.Made.Format("2006-01-02 15:04:05 UTC"), orUnknown(m.Version))
	for _, e := range m.Files {
		to, ok := places[e.Name]
		if !ok {
			to = "not put back"
		}
		fmt.Fprintf(stdout, "  %-14s %12d bytes  -> %s\n", e.Name, e.Size, to)
	}
	if !m.Full {
		fmt.Fprintln(stdout, "  it holds none of what the manager recorded of the APs and clients: that begins again, or stays as it is here")
	}
	if *list {
		fmt.Fprintln(stdout, "the backup is whole; nothing was put back (-list)")
		return nil
	}
	if olderThan(version, m.Version) && !*force {
		return fmt.Errorf("the backup was made by Aeolus %s, newer than this one (%s): install that release or a newer one first, or -force", m.Version, version)
	}
	if err := checkOwner(*db); err != nil {
		return err
	}
	if changelog.InUse(*db) {
		return changelog.ErrInUse
	}
	var there []string
	for _, e := range m.Files {
		if p, ok := places[e.Name]; ok {
			if _, err := os.Lstat(p); err == nil {
				there = append(there, p)
			}
		}
	}
	if len(there) > 0 && !*force {
		return fmt.Errorf("a manager's files are here already (%s): -force puts the backup in their place and keeps them beside, their names ending %s",
			strings.Join(there, ", "), beforeRestore)
	}
	// Records a newer release left, which this backup holds none to replace,
	// are set aside too: left here, this release would not start on them.
	aside := make([]string, 0, len(m.Files)+1)
	holds := false
	for _, e := range m.Files {
		aside = append(aside, e.Name)
		holds = holds || e.Name == "conditions.db"
	}
	tooNew := false
	if !holds {
		if tooNew, err = conditions.TooNew(*condsPath); err != nil {
			return fmt.Errorf("the records here: %w", err)
		}
		if tooNew && !*force {
			return fmt.Errorf("a newer release left the records here (%s), and this one cannot read them: -force keeps them beside, their names ending %s, and begins them again",
				*condsPath, beforeRestore)
		}
		if tooNew {
			aside = append(aside, "conditions.db")
		}
	}
	// What is there is kept beside, a database with its write-ahead log.
	// One left in place would be read into the database put back.
	for _, name := range aside {
		p, ok := places[name]
		if !ok {
			continue
		}
		for _, tail := range []string{"", "-wal", "-shm"} {
			if _, err := os.Lstat(p + tail); err != nil {
				continue
			}
			if tail != "" && !strings.HasSuffix(name, ".db") {
				continue
			}
			if err := os.Rename(p+tail, p+beforeRestore+tail); err != nil {
				return err
			}
		}
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, put, err := backup.Restore(f, passphrase, func(name string) (string, bool) {
		p, ok := places[name]
		return p, ok
	})
	if err != nil {
		return fmt.Errorf("%w; what was here is beside, as *%s", err, beforeRestore)
	}
	fmt.Fprintf(stdout, "put back: %s\n", strings.Join(put, ", "))
	// An AP may run the config of a change made since the backup: the log
	// put back numbers its next change past any such (0374).
	if _, err := os.Stat(*db); err == nil {
		if err := changelog.Skip(*db, changelog.RestoreGap); err != nil {
			return fmt.Errorf("the change log put back: %w", err)
		}
	}
	if tooNew {
		fmt.Fprintln(stdout, "a newer release left what was recorded of the APs and clients, and this one cannot read it: it is set aside, and that begins again")
	}
	if len(there) > 0 || tooNew {
		fmt.Fprintf(stdout, "what was here is kept beside, as *%s\n", beforeRestore)
	}
	fmt.Fprintln(stdout, "start the manager: the APs know it by the certificate put back, at the name or address they have for it")
	return nil
}

// orUnknown is a release's name, or words for one that is not known.
func orUnknown(s string) string {
	if s == "" {
		return "of an unknown release"
	}
	return s
}

var releaseRE = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)`)

// olderThan says whether release a is older than b, both as tags name them
// (vX.Y.Z, and anything after); false where either is not one, as a build
// of one's own.
func olderThan(a, b string) bool {
	x, y := releaseRE.FindStringSubmatch(a), releaseRE.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if p != q {
			return p < q
		}
	}
	return false
}
