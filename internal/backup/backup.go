// Package backup makes and reads the manager's backups (0374): one archive
// that holds what a manager on a new disk needs to be the same manager
// again. Its change log, with the Org and everyone's rights in it; its
// sign-ins; the keys it is known by, the secret key that opens what it
// sealed, its TLS certificate and key, which the APs pin, and the SSH key
// the APs let in; and, where asked, what it has recorded of the APs.
//
// An archive is a gzipped tar: manifest.json first, which names each file
// with its size and SHA-256, then the files. Sealed with a passphrase, the
// whole of it is encrypted, in pieces, so that it is written and read as it
// goes and a piece changed, lost or out of its place is refused.
package backup

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"golang.org/x/crypto/scrypt"
)

// Entry is one file of a backup: its name in the archive, its size, its
// SHA-256 and the mode it is restored with.
type Entry struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Mode   uint32 `json:"mode"`
}

// Manifest says what a backup is: when it was made, by which release, that
// it holds the APs' records too (Full), and its files.
type Manifest struct {
	Made    time.Time `json:"made"`
	Version string    `json:"version"`
	Full    bool      `json:"full"`
	Files   []Entry   `json:"files"`
}

// Snapshot is a store that writes a whole and consistent copy of itself to
// a path there is nothing at, while it goes on being used.
type Snapshot struct {
	Name string
	Take func(path string) error
}

// File is a file copied as it is: a key, a certificate.
type File struct {
	Name string
	Path string
	// Optional says the backup is made without it where it is not there.
	Optional bool
}

// Options are what a backup is made of.
type Options struct {
	Version   string
	Full      bool
	Now       time.Time
	Snapshots []Snapshot
	Files     []File
	// Passphrase seals the archive; empty, it is written in the clear, and
	// holds the manager's keys so.
	Passphrase string
	// Tmp is a directory the snapshots are made in before they are packed:
	// on the disk the stores are on, or one with room for them.
	Tmp string
}

// Make writes a backup to w and returns its manifest.
func Make(w io.Writer, o Options) (Manifest, error) {
	m := Manifest{Made: o.Now.UTC().Truncate(time.Second), Version: o.Version, Full: o.Full}
	dir, err := os.MkdirTemp(o.Tmp, ".making-")
	if err != nil {
		return m, err
	}
	defer os.RemoveAll(dir)
	type packed struct {
		Entry
		path string
	}
	var files []packed
	add := func(name, path string, mode uint32) error {
		sum, size, err := hashFile(path)
		if err != nil {
			return err
		}
		files = append(files, packed{Entry{Name: name, Size: size, SHA256: sum, Mode: mode}, path})
		return nil
	}
	for i, s := range o.Snapshots {
		path := filepath.Join(dir, fmt.Sprintf("%d.db", i))
		if err := s.Take(path); err != nil {
			return m, fmt.Errorf("%s: %w", s.Name, err)
		}
		if err := add(s.Name, path, 0o600); err != nil {
			return m, fmt.Errorf("%s: %w", s.Name, err)
		}
	}
	for _, f := range o.Files {
		st, err := os.Stat(f.Path)
		if errors.Is(err, os.ErrNotExist) && f.Optional {
			continue
		}
		if err != nil {
			return m, fmt.Errorf("%s: %w", f.Name, err)
		}
		if err := add(f.Name, f.Path, uint32(st.Mode().Perm())); err != nil {
			return m, fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	for _, f := range files {
		m.Files = append(m.Files, f.Entry)
	}

	out := w
	var sealed io.WriteCloser
	if o.Passphrase != "" {
		if sealed, err = seal(w, o.Passphrase); err != nil {
			return m, err
		}
		out = sealed
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	head, _ := json.MarshalIndent(m, "", "\t")
	if err := tw.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0o600, Size: int64(len(head)), ModTime: m.Made}); err != nil {
		return m, err
	}
	if _, err := tw.Write(head); err != nil {
		return m, err
	}
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f.Name, Mode: int64(f.Mode), Size: f.Size, ModTime: m.Made}); err != nil {
			return m, err
		}
		in, err := os.Open(f.path)
		if err != nil {
			return m, err
		}
		_, err = io.Copy(tw, in)
		in.Close()
		if err != nil {
			return m, fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	if err := tw.Close(); err != nil {
		return m, err
	}
	if err := gz.Close(); err != nil {
		return m, err
	}
	if sealed != nil {
		return m, sealed.Close()
	}
	return m, nil
}

// hashFile is a file's SHA-256, in hex, and how many bytes it is.
func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// ErrSealed is a sealed backup read without its passphrase; ErrPassphrase,
// one read with another's, or one that was changed.
var (
	ErrSealed     = errors.New("the backup is sealed: it takes its passphrase")
	ErrPassphrase = errors.New("the backup does not open: not its passphrase, or it was changed")
)

// Restore reads a backup and puts each of its files where place says: the
// path, and whether it is wanted at all. Each file is written beside its
// place, and all are moved there together once the whole backup was read
// and every size and SHA-256 is the manifest's: a backup that does not read
// to its end changes nothing. It returns the manifest and the names it put
// in place.
func Restore(r io.Reader, passphrase string, place func(name string) (path string, ok bool)) (Manifest, []string, error) {
	var m Manifest
	br := bufio.NewReader(r)
	in, err := unseal(br, passphrase)
	if err != nil {
		return m, nil, err
	}
	gz, err := gzip.NewReader(in)
	if err != nil {
		if passphrase != "" {
			return m, nil, ErrPassphrase
		}
		return m, nil, fmt.Errorf("not a backup: %w", err)
	}
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Name != "manifest.json" || h.Size > 1<<20 {
		return m, nil, errors.New("not a backup: it does not begin with its manifest")
	}
	if err := json.NewDecoder(tr).Decode(&m); err != nil {
		return m, nil, fmt.Errorf("the backup's manifest: %w", err)
	}
	want := map[string]Entry{}
	for _, e := range m.Files {
		want[e.Name] = e
	}
	type staged struct{ name, tmp, path string }
	var ready []staged
	fail := func(err error) (Manifest, []string, error) {
		for _, s := range ready {
			os.Remove(s.tmp)
		}
		return m, nil, err
	}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fail(err)
		}
		e, ok := want[h.Name]
		if !ok {
			return fail(fmt.Errorf("the backup holds %q, which its manifest does not name", h.Name))
		}
		delete(want, h.Name)
		path, wanted := place(h.Name)
		if !wanted {
			// Read all the same, so that what is said of the backup is said
			// of all of it.
			sum := sha256.New()
			n, err := io.Copy(sum, tr)
			if err != nil {
				return fail(err)
			}
			if n != e.Size || hex.EncodeToString(sum.Sum(nil)) != e.SHA256 {
				return fail(fmt.Errorf("%s is not as the backup's manifest has it", h.Name))
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fail(err)
		}
		tmp := path + ".restoring"
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(e.Mode).Perm())
		if err != nil {
			return fail(err)
		}
		ready = append(ready, staged{h.Name, tmp, path})
		sum := sha256.New()
		n, err := io.Copy(io.MultiWriter(f, sum), tr)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil && (n != e.Size || hex.EncodeToString(sum.Sum(nil)) != e.SHA256) {
			err = fmt.Errorf("%s is not as the backup's manifest has it", h.Name)
		}
		if err != nil {
			return fail(err)
		}
	}
	if len(want) > 0 {
		var missing []string
		for name := range want {
			missing = append(missing, name)
		}
		sort.Strings(missing)
		return fail(fmt.Errorf("the backup ends without %v, which its manifest names", missing))
	}
	// A sealed backup says it is whole at its last piece alone: read to it.
	if _, err := io.Copy(io.Discard, in); err != nil {
		return fail(err)
	}
	var put []string
	for i, s := range ready {
		if err := os.Rename(s.tmp, s.path); err != nil {
			for _, rest := range ready[i:] {
				os.Remove(rest.tmp)
			}
			return m, put, err
		}
		put = append(put, s.name)
	}
	return m, put, nil
}

// Read reads a backup to its end, checks every file in it against its
// manifest, and puts nothing anywhere: what a backup is, and that it is
// whole.
func Read(r io.Reader, passphrase string) (Manifest, error) {
	m, _, err := Restore(r, passphrase, func(string) (string, bool) { return "", false })
	return m, err
}

// A sealed backup: the magic, a salt, and then pieces. A piece is its
// length and that many bytes, sealed with AES-256-GCM under a key scrypt
// makes of the passphrase and the salt; its nonce is its number, and what
// is sealed with it says whether it is the last, so a backup cut short or
// with its pieces moved does not open.
const (
	magic     = "AEOLUS-BACKUP-1\n"
	saltSize  = 16
	pieceSize = 64 << 10
)

// sealKey is the cipher a passphrase and a salt give: a key by scrypt, for
// AES-256 in GCM.
func sealKey(passphrase string, salt []byte) (cipher.AEAD, error) {
	key, err := scrypt.Key([]byte(passphrase), salt, 1<<15, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// nonce is the nonce of a backup's nth piece: its number, so no two pieces share one.
func nonce(n uint64) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint64(b[4:], n)
	return b
}

type sealer struct {
	w    io.Writer
	aead cipher.AEAD
	buf  []byte
	n    uint64
}

// seal is a writer that seals what is written through it under a
// passphrase, a piece at a time. Closing it writes the last piece.
func seal(w io.Writer, passphrase string) (io.WriteCloser, error) {
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	aead, err := sealKey(passphrase, salt)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(append([]byte(magic), salt...)); err != nil {
		return nil, err
	}
	return &sealer{w: w, aead: aead}, nil
}

// piece seals what is gathered as one piece and writes it, its length
// before it. The last says that it is, so a backup cut short is known.
func (s *sealer) piece(last bool) error {
	flag := []byte{0}
	if last {
		flag[0] = 1
	}
	out := s.aead.Seal(nil, nonce(s.n), s.buf, flag)
	s.n++
	s.buf = s.buf[:0]
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(out)))
	if _, err := s.w.Write(size[:]); err != nil {
		return err
	}
	_, err := s.w.Write(out)
	return err
}

// Write gathers what it is given into pieces of pieceSize, and writes a
// full one once more follows it.
func (s *sealer) Write(p []byte) (int, error) {
	done := 0
	for len(p) > 0 {
		// A full piece is written when more follows it: the last is
		// Close's to write, and to say it is the last.
		if len(s.buf) == pieceSize {
			if err := s.piece(false); err != nil {
				return done, err
			}
		}
		n := min(pieceSize-len(s.buf), len(p))
		s.buf = append(s.buf, p[:n]...)
		p, done = p[n:], done+n
	}
	return done, nil
}

// Close writes the last piece.
func (s *sealer) Close() error { return s.piece(true) }

type unsealer struct {
	r    io.Reader
	aead cipher.AEAD
	buf  []byte
	n    uint64
	last bool
}

// unseal reads a sealed backup's pieces in the clear, or r itself where it
// is not sealed.
func unseal(r *bufio.Reader, passphrase string) (io.Reader, error) {
	// What is not sealed is read as it is, a passphrase given or not.
	if head, err := r.Peek(len(magic)); err != nil || string(head) != magic {
		return r, nil
	}
	if passphrase == "" {
		return nil, ErrSealed
	}
	if _, err := r.Discard(len(magic)); err != nil {
		return nil, err
	}
	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(r, salt); err != nil {
		return nil, ErrPassphrase
	}
	aead, err := sealKey(passphrase, salt)
	if err != nil {
		return nil, err
	}
	return &unsealer{r: r, aead: aead}, nil
}

// Read gives what was sealed, a piece at a time. A piece that does not
// open, or a backup cut short before its last, is ErrPassphrase.
func (u *unsealer) Read(p []byte) (int, error) {
	for len(u.buf) == 0 {
		if u.last {
			return 0, io.EOF
		}
		var size [4]byte
		if _, err := io.ReadFull(u.r, size[:]); err != nil {
			return 0, ErrPassphrase // cut short before its last piece
		}
		n := binary.BigEndian.Uint32(size[:])
		if n > pieceSize+64 {
			return 0, ErrPassphrase
		}
		sealed := make([]byte, n)
		if _, err := io.ReadFull(u.r, sealed); err != nil {
			return 0, ErrPassphrase
		}
		plain, err := u.aead.Open(nil, nonce(u.n), sealed, []byte{0})
		if err != nil {
			if plain, err = u.aead.Open(nil, nonce(u.n), sealed, []byte{1}); err != nil {
				return 0, ErrPassphrase
			}
			u.last = true
		}
		u.n++
		u.buf = plain
	}
	n := copy(p, u.buf)
	u.buf = u.buf[n:]
	return n, nil
}
