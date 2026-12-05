// Package firmware is the sysupgrade images the manager keeps for its APs
// (0361): what each says it is, and which of them fits an AP.
//
// An image says what it is itself. OpenWrt's build appends a block of
// metadata to every sysupgrade image, which the AP's own sysupgrade reads
// before it writes anything: the boards it is for, and the release it is a
// build of. The manager reads the same block, so a person who puts an image
// there never has to say which AP it is for, and a file that has no such
// block is not taken for an image.
//
// A release is the images of one build: OpenWrt 25.12.5 for every board it
// has, or one build of a port for the boards of that port. It is named by
// what its images say, the version and the revision, as 25.12.5-r33051-
// f5dae5ece4; a port's build, by its tag too, which its image's name
// carries (0260, 0427). An AP says the same of what it runs, so the manager
// can tell whether an AP runs a release without a table of its own.
package firmware

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/library"
	"github.com/WiFiGUY512/aeolus/internal/wholefile"
)

// Image is one sysupgrade image the manager keeps, with what it says of
// itself.
type Image struct {
	SHA256 string    `json:"sha256"`
	Size   int64     `json:"size"`
	Name   string    `json:"name"`         // the file's name as it was given
	Added  time.Time `json:"added"`        // when the manager took it
	By     string    `json:"by,omitempty"` // who gave it; empty for one put on the manager's disk
	// What the image says of itself, in its metadata.
	Dist     string   `json:"dist"`     // OpenWrt
	Version  string   `json:"version"`  // 25.12.5, or SNAPSHOT
	Revision string   `json:"revision"` // r33051-f5dae5ece4
	Target   string   `json:"target"`   // ipq806x/generic
	Profile  string   `json:"profile"`  // the board as its build names it: netgear_r7800
	Boards   []string `json:"boards"`   // the boards it is for, as an AP names its own: netgear,r7800
	// Compat is the image's compat version where it is above 1.0, with
	// what the image says of it: an AP whose own is lower refuses the
	// image unless it is forced and its config wiped, which the manager
	// never does.
	Compat        string `json:"compat,omitempty"`
	CompatMessage string `json:"compat_message,omitempty"`
	// Build is a port build's tag, where the file's name carries one
	// (v2026.10.17.1-159-ge6a703e): the image itself does not say it.
	Build string `json:"build,omitempty"`
}

// Release is the name of the build an image is of (0427): its version and
// its revision, and the tag of the port build it is, where it is one.
func (i Image) Release() string { return NameOf(i.Version, i.Revision, i.Build) }

// ReleaseOf names a release by a version and a revision, as an image and an
// AP each say them. Without both it names none.
func ReleaseOf(version, revision string) string {
	if version == "" || revision == "" {
		return ""
	}
	return version + "-" + revision
}

// NameOf names a build (0427): its release, as ReleaseOf, and where it is a
// port's build, a "+" and the build's tag, as SNAPSHOT-r38195-7edc67adad+
// v2026.10.17.1-159-ge6a703e. A port builds many times on one revision of
// OpenWrt; by its tag, each build is a release of its own.
func NameOf(version, revision, build string) string {
	r := ReleaseOf(version, revision)
	if r == "" || !wholeTag.MatchString(build) {
		return r
	}
	return r + "+" + build
}

// SplitName is a release's name as its release and its build's tag, ""
// where it names none. A revision may hold a "+" of its own, as
// r0+1192-a5e96c837ea of a tree with commits of its own: only a tag after
// the last one is a build.
func SplitName(name string) (release, build string) {
	if m := builtRE.FindStringSubmatch(name); m != nil {
		return m[1], m[2]
	}
	return name, ""
}

// Names says whether a release named for APs to run, as a folder names
// one, names the build id (0427): the same build; or, where the name says
// no build, as OpenWrt's own releases say none and every name did before
// 0427, any build of its release.
func Names(name, id string) bool {
	if name == "" || id == "" {
		return false
	}
	if name == id {
		return true
	}
	rel, build := SplitName(name)
	if build != "" {
		return false
	}
	of, _ := SplitName(id)
	return rel == of
}

// Runs says whether an AP that runs the build runs, by its name, runs the
// release named: as Names; and also where the AP says no build, of a
// release named by its build, as an image whose description names none:
// what it runs cannot be told from the build named, and it is not flashed
// again and again for it.
func Runs(name, runs string) bool {
	if Names(name, runs) {
		return true
	}
	rel, _ := SplitName(name)
	of, build := SplitName(runs)
	return runs != "" && build == "" && rel == of
}

// For says whether the image is for a board, as an AP names its own: by
// the names OpenWrt gives boards now (0174), so an image that names a
// board as it was before a rename is for it still (0425).
func (i Image) For(board string) bool {
	if board == "" {
		return false
	}
	board = library.Board(board)
	return slices.ContainsFunc(i.Boards, func(b string) bool { return library.Board(b) == board })
}

// MaxImage is the largest file taken for an image.
const MaxImage = 256 << 20

// ErrNotImage is a file that is not a sysupgrade image the manager can
// read: it has no metadata, or its metadata names no board or no release.
var ErrNotImage = errors.New("not a sysupgrade image: it carries no metadata that names its boards and its release")

// ErrTooLarge is a file over MaxImage.
var ErrTooLarge = fmt.Errorf("larger than an image may be, %d MiB", MaxImage>>20)

// The metadata is the last of the blocks OpenWrt's fwtool appends to an
// image, each closed by a trailer of 16 bytes: a magic, a checksum, the
// block's kind, and its length with the trailer. A signature, where the
// build has one, is a block after it. The metadata's own bytes follow a
// header of 8.
const (
	trailerMagic = 0x46577830 // "FWx0"
	trailerLen   = 16
	kindInfo     = 1
	infoHeader   = 8
	maxBlock     = 1 << 20
)

// metadata is what a sysupgrade image says of itself.
type metadata struct {
	CompatVersion string   `json:"compat_version"`
	CompatMessage string   `json:"compat_message"`
	Supported     []string `json:"supported_devices"`
	// With a compat version above 1.0, the boards are here, and the
	// older list holds a message for a sysupgrade that knows no compat
	// versions.
	NewSupported []string `json:"new_supported_devices"`
	Version      struct {
		Dist     string `json:"dist"`
		Version  string `json:"version"`
		Revision string `json:"revision"`
		Target   string `json:"target"`
		Board    string `json:"board"`
	} `json:"version"`
}

// Each word an image says of itself, held to what a release, a target or a
// board is written with: they go into addresses and settings.
var (
	wordRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	targetRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}/[a-z0-9][a-z0-9_-]{0,31}$`)
	boardRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._,+-]{0,63}$`)
	// buildTag is a port build's tag, as its builder names its output
	// (0260).
	buildTag = regexp.MustCompile(`v[0-9]{4}\.[0-9]{2}\.[0-9]{2}(\.[0-9]+)?-[0-9]+-g[0-9a-f]{7,40}`)
	// wholeTag is a build's tag and nothing else; builtRE, a release's
	// name that ends in one (0427).
	wholeTag = regexp.MustCompile(`^(?:` + buildTag.String() + `)$`)
	builtRE  = regexp.MustCompile(`^(.+)\+(` + buildTag.String() + `)$`)
)

// Read reads what an image of size bytes says of itself, from its end.
func Read(r io.ReaderAt, size int64) (Image, error) {
	end := size
	for end >= trailerLen {
		var t [trailerLen]byte
		if _, err := r.ReadAt(t[:], end-trailerLen); err != nil {
			return Image{}, err
		}
		if binary.BigEndian.Uint32(t[0:4]) != trailerMagic {
			break
		}
		n := int64(binary.BigEndian.Uint32(t[12:16]))
		if n < trailerLen || n > maxBlock || n > end {
			break
		}
		if t[8] != kindInfo {
			end -= n
			continue
		}
		block := make([]byte, n-trailerLen)
		if _, err := r.ReadAt(block, end-n); err != nil {
			return Image{}, err
		}
		if len(block) < infoHeader {
			break
		}
		var m metadata
		if err := json.Unmarshal(block[infoHeader:], &m); err != nil {
			break
		}
		return m.image()
	}
	return Image{}, ErrNotImage
}

// image is the image the metadata describes, or ErrNotImage where it does
// not name its boards and its release in the words those are written with.
func (m metadata) image() (Image, error) {
	i := Image{Dist: m.Version.Dist, Version: m.Version.Version, Revision: m.Version.Revision, Target: m.Version.Target, Profile: m.Version.Board}
	boards := m.Supported
	if len(m.NewSupported) > 0 {
		boards = m.NewSupported
	}
	if m.CompatVersion != "" && m.CompatVersion != "1.0" {
		if !wordRE.MatchString(m.CompatVersion) {
			return Image{}, ErrNotImage
		}
		i.Compat, i.CompatMessage = m.CompatVersion, plain(m.CompatMessage, 200)
	}
	for _, b := range boards {
		if !boardRE.MatchString(b) {
			return Image{}, ErrNotImage
		}
		if !slices.Contains(i.Boards, b) {
			i.Boards = append(i.Boards, b)
		}
	}
	if len(i.Boards) == 0 || len(i.Boards) > 64 || !wordRE.MatchString(i.Dist) || !wordRE.MatchString(i.Version) || !wordRE.MatchString(i.Revision) ||
		!targetRE.MatchString(i.Target) || !wordRE.MatchString(i.Profile) {
		return Image{}, ErrNotImage
	}
	sort.Strings(i.Boards)
	return i, nil
}

// plain is s as plain text of at most n bytes: what an image says in words
// is shown to people.
func plain(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "")
	}
	return strings.TrimSpace(s)
}

// Store keeps images in a directory: each as <sha256>.bin, with what it is
// beside it as <sha256>.json. A sysupgrade image put in the directory under
// any other name, as by a person with a shell on the manager's host, is
// taken in the next time the store is read.
type Store struct {
	dir string
	now func() time.Time

	mu     sync.Mutex
	looked time.Time
	warned map[string]bool
}

// LookEvery is how often, at the most, the directory is looked through for
// files put there by hand.
const LookEvery = time.Minute

// settle is how long a file put there by hand must have been left as it is
// before it is taken in: one being copied in is not read halfway.
const settle = 10 * time.Second

// Open opens the store in dir, making it if need be, and clears what an
// upload cut short left behind.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	parts, _ := filepath.Glob(filepath.Join(dir, ".*.part"))
	for _, p := range parts {
		os.Remove(p)
	}
	return &Store{dir: dir, now: time.Now, warned: map[string]bool{}}, nil
}

var shaRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Add takes an image from r, given under name by a person, and keeps it. An
// image it keeps already is that one, as it was first kept: kept says
// whether this call kept it.
func (s *Store) Add(r io.Reader, name, by string) (img Image, kept bool, err error) {
	return s.AddChecked(r, name, by, "")
}

// ErrNotAsSaid is an image fetched whose hash is not the one its source
// gives for it (0426): it is not kept.
var ErrNotAsSaid = errors.New("the image fetched is not the one its source says it is: its SHA-256 differs")

// AddChecked is Add, keeping the image only where its SHA-256 is want, as
// a source gives it for an image fetched from it (0426); want empty, any.
func (s *Store) AddChecked(r io.Reader, name, by, want string) (img Image, kept bool, err error) {
	tmp, err := os.CreateTemp(s.dir, ".*.part")
	if err != nil {
		return Image{}, false, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, MaxImage+1))
	if err != nil {
		return Image{}, false, err
	}
	if n > MaxImage {
		return Image{}, false, ErrTooLarge
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if want != "" && !strings.EqualFold(sum, want) {
		return Image{}, false, ErrNotAsSaid
	}
	return s.take(tmp, n, sum, name, by)
}

// take keeps the image in f, of n bytes and the given hash, under its hash.
func (s *Store) take(f *os.File, n int64, sum, name, by string) (Image, bool, error) {
	img, err := Read(f, n)
	if err != nil {
		return Image{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, err := s.read(sum); err == nil {
		return old, false, nil
	}
	img.SHA256, img.Size, img.Added, img.By = sum, n, s.now().UTC(), by
	img.Name = plain(filepath.Base(strings.ReplaceAll(name, `\`, "/")), 128)
	img.Build = buildTag.FindString(name)
	if err := f.Close(); err != nil {
		return Image{}, false, err
	}
	if err := os.Chmod(f.Name(), 0o644); err != nil {
		return Image{}, false, err
	}
	if err := os.Rename(f.Name(), s.file(sum)); err != nil {
		return Image{}, false, err
	}
	raw, err := json.MarshalIndent(img, "", "\t")
	if err != nil {
		return Image{}, false, err
	}
	if err := wholefile.Write(s.record(sum), raw, 0o644); err != nil {
		return Image{}, false, err
	}
	return img, true, nil
}

// file is where an image is kept, by its SHA-256; record, where what is known of it is.
func (s *Store) file(sum string) string   { return filepath.Join(s.dir, sum+".bin") }
func (s *Store) record(sum string) string { return filepath.Join(s.dir, sum+".json") }

// read is the image kept under a hash, where both its file and its record
// are there and agree.
func (s *Store) read(sum string) (Image, error) {
	if !shaRE.MatchString(sum) {
		return Image{}, fs.ErrNotExist
	}
	raw, err := os.ReadFile(s.record(sum))
	if err != nil {
		return Image{}, err
	}
	var img Image
	if err := json.Unmarshal(raw, &img); err != nil {
		return Image{}, err
	}
	st, err := os.Stat(s.file(sum))
	if err != nil {
		return Image{}, err
	}
	if img.SHA256 != sum || st.Size() != img.Size {
		return Image{}, fmt.Errorf("image %s: its record is of another file", sum)
	}
	return img, nil
}

// look takes in the sysupgrade images put in the directory by hand, at most
// every LookEvery. A file that is no image is left where it is, and said
// once.
func (s *Store) look() {
	s.mu.Lock()
	if s.now().Sub(s.looked) < LookEvery {
		s.mu.Unlock()
		return
	}
	s.looked = s.now()
	s.mu.Unlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !e.Type().IsRegular() || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".new") ||
			(strings.HasSuffix(name, ".bin") && shaRE.MatchString(strings.TrimSuffix(name, ".bin"))) {
			continue
		}
		info, err := e.Info()
		if err != nil || s.now().Sub(info.ModTime()) < settle {
			continue
		}
		if err := s.takeIn(filepath.Join(s.dir, name), name, info.Size()); err != nil {
			s.mu.Lock()
			said := s.warned[name]
			s.warned[name] = true
			s.mu.Unlock()
			if !said {
				slog.Warn("firmware: a file in the images' directory is not taken in", "file", name, "err", err)
			}
		}
	}
}

// takeIn keeps the file at p, put there by hand under name, as an image.
func (s *Store) takeIn(p, name string, size int64) error {
	if size > MaxImage {
		return ErrTooLarge
	}
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	f.Close()
	if err != nil {
		return err
	}
	// take renames its file into place and closes it: it is given the
	// file as it lies, opened anew.
	g, err := os.Open(p)
	if err != nil {
		return err
	}
	img, kept, err := s.take(g, n, hex.EncodeToString(h.Sum(nil)), name, "")
	g.Close()
	if err != nil {
		return err
	}
	if !kept {
		// Kept already under its hash: the copy goes.
		os.Remove(p)
		return nil
	}
	slog.Info("firmware: an image put in the directory is kept", "file", name, "release", img.Release(), "boards", img.Boards)
	return nil
}

// List is the images kept, a release's together, the newest release first.
func (s *Store) List() ([]Image, error) {
	s.look()
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	out := []Image{}
	for _, e := range entries {
		sum, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !shaRE.MatchString(sum) {
			continue
		}
		img, err := s.read(sum)
		if err != nil {
			if !s.warned[sum] {
				s.warned[sum] = true
				slog.Warn("firmware: an image's record cannot be read", "image", sum, "err", err)
			}
			continue
		}
		out = append(out, img)
	}
	return out, nil
}

// Find is the image kept under a hash.
func (s *Store) Find(sum string) (Image, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	img, err := s.read(sum)
	return img, err == nil
}

// Open opens the image kept under a hash, for reading.
func (s *Store) Open(sum string) (*os.File, Image, error) {
	s.mu.Lock()
	img, err := s.read(sum)
	s.mu.Unlock()
	if err != nil {
		return nil, Image{}, fs.ErrNotExist
	}
	f, err := os.Open(s.file(sum))
	return f, img, err
}

// Remove lets go of the image kept under a hash.
func (s *Store) Remove(sum string) error {
	if !shaRE.MatchString(sum) {
		return fs.ErrNotExist
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(s.record(sum)); err != nil {
		return fs.ErrNotExist
	}
	if err := os.Remove(s.record(sum)); err != nil {
		return err
	}
	if err := os.Remove(s.file(sum)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Release is the images of one build, by the boards they are for.
type Release struct {
	ID       string    `json:"id"` // version-revision, then +build where it is a port's (0427)
	Dist     string    `json:"dist"`
	Version  string    `json:"version"`
	Revision string    `json:"revision"`
	Build    string    `json:"build,omitempty"` // a port build's tag, where its images' names carried one
	Added    time.Time `json:"added"`           // when its newest image was taken
	Images   []Image   `json:"images"`
}

// Releases groups images into the builds they are of, the one whose newest
// image was taken last first; each one's images by target and board.
func Releases(images []Image) []Release {
	by := map[string]*Release{}
	var order []string
	for _, i := range images {
		id := i.Release()
		r := by[id]
		if r == nil {
			r = &Release{ID: id, Dist: i.Dist, Version: i.Version, Revision: i.Revision}
			by[id] = r
			order = append(order, id)
		}
		r.Images = append(r.Images, i)
		if i.Added.After(r.Added) {
			r.Added = i.Added
		}
		if r.Build == "" {
			r.Build = i.Build
		}
	}
	out := make([]Release, 0, len(order))
	for _, id := range order {
		r := by[id]
		sort.SliceStable(r.Images, func(a, b int) bool {
			x, y := r.Images[a], r.Images[b]
			if x.Target != y.Target {
				return x.Target < y.Target
			}
			if x.Profile != y.Profile {
				return x.Profile < y.Profile
			}
			return x.Added.After(y.Added)
		})
		out = append(out, *r)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if !out[a].Added.Equal(out[b].Added) {
			return out[a].Added.After(out[b].Added)
		}
		return out[a].ID > out[b].ID
	})
	return out
}

// Fit is the image of a release named for a board (0427): where two are,
// as after a build made again under one tag, or of a release named without
// its build, the one taken last.
func Fit(images []Image, release, board string) (Image, bool) {
	var best Image
	found := false
	for _, i := range images {
		if Names(release, i.Release()) && i.For(board) && (!found || i.Added.After(best.Added)) {
			best, found = i, true
		}
	}
	return best, found
}
