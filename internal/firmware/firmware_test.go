package firmware

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// block is one of the blocks fwtool appends to an image: its bytes, then a
// trailer naming its kind and its length.
func block(kind byte, data []byte) []byte {
	t := make([]byte, trailerLen)
	binary.BigEndian.PutUint32(t[0:4], trailerMagic)
	t[8] = kind
	binary.BigEndian.PutUint32(t[12:16], uint32(len(data)+trailerLen))
	return append(append([]byte{}, data...), t...)
}

// made is an image as OpenWrt's build makes one: a body, its metadata, and
// a signature after it where signed.
func made(body, meta string, signed bool) []byte {
	out := append([]byte(body), block(kindInfo, append(make([]byte, infoHeader), meta...))...)
	if signed {
		out = append(out, block(0, []byte("a signature"))...)
	}
	return out
}

const (
	r7800 = `{  "metadata_version": "1.1", "compat_version": "1.0",   "supported_devices":["netgear,r7800"], "version": { "dist": "OpenWrt", "version": "25.12.5", "revision": "r33051-f5dae5ece4", "target": "ipq806x/generic", "board": "netgear_r7800" } }` + "\n"
	w318  = `{  "metadata_version": "1.1", "compat_version": "1.0",   "supported_devices":["arista,w-318","arista,w318"], "version": { "dist": "OpenWrt", "version": "SNAPSHOT", "revision": "r0+1192-a5e96c837ea", "target": "qualcommax/ipq60xx", "board": "arista_w-318" } }` + "\n"
	c260  = `{  "metadata_version": "1.1", "compat_version": "1.0",   "supported_devices":["arista,c-260"], "version": { "dist": "OpenWrt", "version": "SNAPSHOT", "revision": "r0+1192-a5e96c837ea", "target": "qualcommax/ipq807x", "board": "arista_c-260" } }` + "\n"
	// One whose config form changed: the boards are in the newer list,
	// and the older holds a message.
	w118 = `{  "metadata_version": "1.1", "compat_version": "1.1", "compat_message": "Config cannot be migrated from swconfig to DSA", "new_supported_devices": ["arista,w-118"], "supported_devices": ["arista,w-118 - Image version mismatch: image 1.1, device 1.0. Please wipe config during upgrade (force required) or reinstall. Reason: Config cannot be migrated from swconfig to DSA"],  "version": { "dist": "OpenWrt", "version": "SNAPSHOT", "revision": "r0+1192-a5e96c837ea", "target": "ipq40xx/generic", "board": "arista_w-118" } }` + "\n"
)

func read(t *testing.T, b []byte) (Image, error) {
	t.Helper()
	return Read(bytes.NewReader(b), int64(len(b)))
}

// An image says what it is: its boards and its release, signed or not.
func TestReadWhatAnImageSays(t *testing.T) {
	for _, signed := range []bool{false, true} {
		i, err := read(t, made("kernel and root", w318, signed))
		if err != nil {
			t.Fatalf("signed %v: %v", signed, err)
		}
		if i.Release() != "SNAPSHOT-r0+1192-a5e96c837ea" || i.Dist != "OpenWrt" || i.Target != "qualcommax/ipq60xx" || i.Profile != "arista_w-318" ||
			strings.Join(i.Boards, " ") != "arista,w-318 arista,w318" || i.Compat != "" {
			t.Errorf("signed %v: %+v", signed, i)
		}
		if !i.For("arista,w318") || i.For("arista,c-260") || i.For("") {
			t.Errorf("signed %v: for the wrong boards: %v", signed, i.Boards)
		}
	}
	i, err := read(t, made("x", w118, false))
	if err != nil || strings.Join(i.Boards, " ") != "arista,w-118" || i.Compat != "1.1" || i.CompatMessage != "Config cannot be migrated from swconfig to DSA" {
		t.Errorf("compat image: %+v, %v", i, err)
	}
}

// What is no sysupgrade image is not taken for one.
func TestReadRefusesWhatIsNoImage(t *testing.T) {
	bad := map[string][]byte{
		"empty":                nil,
		"no metadata":          []byte(strings.Repeat("a factory image", 100)),
		"a signature alone":    append([]byte("body"), block(0, []byte("sig"))...),
		"not JSON":             made("body", "what is this", false),
		"no boards":            made("body", `{"supported_devices":[],"version":{"dist":"OpenWrt","version":"1","revision":"r1","target":"a/b","board":"c"}}`, false),
		"no revision":          made("body", `{"supported_devices":["a,b"],"version":{"dist":"OpenWrt","version":"1","revision":"","target":"a/b","board":"c"}}`, false),
		"a path for a word":    made("body", `{"supported_devices":["a,b"],"version":{"dist":"OpenWrt","version":"../1","revision":"r1","target":"a/b","board":"c"}}`, false),
		"a board with a space": made("body", `{"supported_devices":["a b"],"version":{"dist":"OpenWrt","version":"1","revision":"r1","target":"a/b","board":"c"}}`, false),
		// A length that runs past the start of the file.
		"a length too long": func() []byte {
			b := made("x", w318, false)
			binary.BigEndian.PutUint32(b[len(b)-4:], uint32(len(b)+1))
			return b
		}(),
	}
	for name, b := range bad {
		if _, err := read(t, b); !errors.Is(err, ErrNotImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func open(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "firmware"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	return s, &now
}

// The store keeps an image under its hash with what it says, once; hands it
// back whole; and lets it go.
func TestStoreKeepsServesAndRemoves(t *testing.T) {
	s, now := open(t)
	data := made("the w-318's image", w318, true)
	img, kept, err := s.Add(bytes.NewReader(data), `C:\builds\v2026.10.17.1-112-g0123abc\openwrt-qualcommax-ipq60xx-arista_w-318-squashfs-sysupgrade.bin`, "griff")
	if err != nil || !kept {
		t.Fatalf("add: %v, kept %v", err, kept)
	}
	if img.Size != int64(len(data)) || img.By != "griff" || img.Name != "openwrt-qualcommax-ipq60xx-arista_w-318-squashfs-sysupgrade.bin" ||
		img.Build != "v2026.10.17.1-112-g0123abc" || !img.Added.Equal(*now) || len(img.SHA256) != 64 {
		t.Errorf("kept as %+v", img)
	}
	// Given again, by another, later: the one kept, as it was.
	*now = now.Add(time.Hour)
	again, kept, err := s.Add(bytes.NewReader(data), "other-name.bin", "someone")
	if err != nil || kept || again.By != "griff" || again.Name != img.Name || !again.Added.Equal(img.Added) {
		t.Errorf("again: %+v, kept %v, %v", again, kept, err)
	}
	if _, _, err := s.Add(strings.NewReader("not an image"), "x.bin", "griff"); !errors.Is(err, ErrNotImage) {
		t.Errorf("no image: %v", err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].SHA256 != img.SHA256 {
		t.Fatalf("list: %v, %v", list, err)
	}
	f, got, err := s.Open(img.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	served, _ := io.ReadAll(f)
	f.Close()
	if !bytes.Equal(served, data) || got.SHA256 != img.SHA256 {
		t.Errorf("served %d bytes of %d", len(served), len(data))
	}
	if _, ok := s.Find(img.SHA256); !ok {
		t.Error("not found by its hash")
	}
	// Nothing an upload cut short left behind, and nothing by any other name.
	left, _ := os.ReadDir(s.dir)
	if len(left) != 2 {
		t.Errorf("the directory holds %d files, not the image and its record", len(left))
	}
	for _, bad := range []string{"", "../" + img.SHA256, strings.Repeat("z", 64)} {
		if _, ok := s.Find(bad); ok {
			t.Errorf("found %q", bad)
		}
		if err := s.Remove(bad); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("remove %q: %v", bad, err)
		}
	}
	if err := s.Remove(img.SHA256); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(); len(list) != 0 {
		t.Errorf("after removing: %v", list)
	}
	if _, _, err := s.Open(img.SHA256); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("open after removing: %v", err)
	}
}

// An image put in the directory by hand is taken in once it has lain still;
// a file that is none is left where it is.
func TestStoreTakesInWhatIsPutThere(t *testing.T) {
	s, now := open(t)
	data := made("the r7800's image", r7800, false)
	p := filepath.Join(s.dir, "openwrt-25.12.5-ipq806x-generic-netgear_r7800-squashfs-sysupgrade.bin")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, "notes.txt"), []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-time.Second)
	os.Chtimes(p, old, old)
	// Still being copied in, for all the store knows.
	if list, _ := s.List(); len(list) != 0 {
		t.Fatalf("taken in at once: %v", list)
	}
	*now = now.Add(2 * time.Minute)
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Release() != "25.12.5-r33051-f5dae5ece4" || list[0].By != "" ||
		list[0].Name != "openwrt-25.12.5-ipq806x-generic-netgear_r7800-squashfs-sysupgrade.bin" {
		t.Fatalf("taken in as %+v, %v", list, err)
	}
	if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is still under its own name: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "notes.txt")); err != nil {
		t.Errorf("the file that is no image: %v", err)
	}
	// The same image put there again is one too many: the copy goes.
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, old, old)
	*now = now.Add(2 * time.Minute)
	if list, _ := s.List(); len(list) != 1 {
		t.Errorf("after the same again: %v", list)
	}
	if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the copy stayed: %v", err)
	}
}

// A release is the images of one build, and the image for a board is the
// one of the release that names it.
func TestReleasesAndFit(t *testing.T) {
	s, now := open(t)
	add := func(body, meta string) Image {
		t.Helper()
		*now = now.Add(time.Minute)
		img, _, err := s.Add(bytes.NewReader(made(body, meta, false)), "image.bin", "griff")
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	add("r7800", r7800)
	first := add("w318", w318)
	add("c260", c260)
	// The w-318's built again under the same revision.
	second := add("w318 again", w318)
	list, _ := s.List()
	rel := Releases(list)
	if len(rel) != 2 || rel[0].ID != "SNAPSHOT-r0+1192-a5e96c837ea" || len(rel[0].Images) != 3 || rel[1].ID != "25.12.5-r33051-f5dae5ece4" || len(rel[1].Images) != 1 {
		t.Fatalf("releases: %+v", rel)
	}
	// By target, then board; of one board, the newest first.
	if rel[0].Images[0].SHA256 != second.SHA256 || rel[0].Images[1].SHA256 != first.SHA256 || rel[0].Images[2].Profile != "arista_c-260" {
		t.Errorf("the port's images in order: %v %v %v", rel[0].Images[0].Profile, rel[0].Images[1].Profile, rel[0].Images[2].Profile)
	}
	if !rel[0].Added.Equal(second.Added) {
		t.Errorf("the release's time is %v, its newest image's %v", rel[0].Added, second.Added)
	}
	if got, ok := Fit(list, "SNAPSHOT-r0+1192-a5e96c837ea", "arista,w318"); !ok || got.SHA256 != second.SHA256 {
		t.Errorf("the w-318's: %v, %v", got.SHA256, ok)
	}
	for _, miss := range [][2]string{{"SNAPSHOT-r0+1192-a5e96c837ea", "netgear,r7800"}, {"25.12.5-r33051-f5dae5ece4", "arista,w318"}, {"25.12.6-r1", "netgear,r7800"}, {"25.12.5-r33051-f5dae5ece4", ""}} {
		if _, ok := Fit(list, miss[0], miss[1]); ok {
			t.Errorf("an image of %s for %q", miss[0], miss[1])
		}
	}
	if ReleaseOf("25.12.5", "") != "" || ReleaseOf("", "r1") != "" {
		t.Error("a release named by half of its name")
	}
}

// Two builds of a port on one revision are two releases, by their tags
// (0427): a name with a build fits that build alone, one without fits any
// build of its release, the newest; and a revision's own "+" is no build.
func TestBuildsApart(t *testing.T) {
	s, now := open(t)
	add := func(body, name string) Image {
		t.Helper()
		*now = now.Add(time.Minute)
		img, _, err := s.Add(bytes.NewReader(made(body, w318, false)), name, "griff")
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	const rel, b159, b208 = "SNAPSHOT-r0+1192-a5e96c837ea", "v2026.10.17.1-159-ge6a703e", "v2026.10.17.1-208-g52922ac"
	old := add("159", b159+"-openwrt-qualcommax-ipq60xx-arista_w-318-squashfs-sysupgrade.bin")
	newer := add("208", b208+"-openwrt-qualcommax-ipq60xx-arista_w-318-squashfs-sysupgrade.bin")
	plain := add("no tag", "sysupgrade.bin")
	if old.Release() != rel+"+"+b159 || newer.Release() != rel+"+"+b208 || plain.Release() != rel {
		t.Fatalf("names: %q %q %q", old.Release(), newer.Release(), plain.Release())
	}
	list, _ := s.List()
	got := Releases(list)
	if len(got) != 3 || got[0].ID != rel || got[1].ID != rel+"+"+b208 || got[1].Build != b208 || got[2].ID != rel+"+"+b159 || len(got[2].Images) != 1 {
		t.Fatalf("releases: %+v", got)
	}
	for _, c := range []struct{ name, want string }{{rel + "+" + b159, old.SHA256}, {rel + "+" + b208, newer.SHA256}, {rel, plain.SHA256}} {
		if img, ok := Fit(list, c.name, "arista,w-318"); !ok || img.SHA256 != c.want {
			t.Errorf("fit %s: %s %v", c.name, img.Name, ok)
		}
	}
	if _, ok := Fit(list, rel+"+v2026.10.17.1-239-g0123456", "arista,w-318"); ok {
		t.Error("a build not kept fits")
	}
	if r, b := SplitName(rel); r != rel || b != "" {
		t.Errorf("a revision's own + split: %q %q", r, b)
	}
	if r, b := SplitName(rel + "+" + b159); r != rel || b != b159 {
		t.Errorf("split: %q %q", r, b)
	}
	if NameOf("SNAPSHOT", "r1-a", "not a tag") != "SNAPSHOT-r1-a" || NameOf("", "r1-a", b159) != "" {
		t.Error("a build that is no tag, or a release named by half, is named")
	}
	for _, c := range []struct {
		name, id    string
		names, runs bool
	}{
		{rel + "+" + b159, rel + "+" + b159, true, true},
		{rel + "+" + b159, rel + "+" + b208, false, false},
		{rel, rel + "+" + b208, true, true},  // named before 0427: any build of it
		{rel + "+" + b159, rel, false, true}, // an AP that says no build: not told apart
		{rel, "SNAPSHOT-r38195-7edc67adad", false, false},
		{"", rel, false, false},
		{rel + "+" + b159, "", false, false},
	} {
		if got := Names(c.name, c.id); got != c.names {
			t.Errorf("Names(%q, %q) = %v", c.name, c.id, got)
		}
		if got := Runs(c.name, c.id); got != c.runs {
			t.Errorf("Runs(%q, %q) = %v", c.name, c.id, got)
		}
	}
}

// A file over the limit is refused, and leaves nothing behind.
func TestStoreRefusesTooLarge(t *testing.T) {
	s, _ := open(t)
	if _, _, err := s.Add(io.LimitReader(zeros{}, MaxImage+2), "big.bin", "griff"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("too large: %v", err)
	}
	if left, _ := os.ReadDir(s.dir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// An image is for a board by the name OpenWrt gives it now (0174, 0425):
// one that names a board as it was before a rename is for it still, and
// one that names it as it is now is for an AP that said the old name.
func TestImageForRenamedBoard(t *testing.T) {
	old, now := Image{Boards: []string{"arista,c360"}}, Image{Boards: []string{"arista,c-360"}}
	for _, c := range []struct {
		i     Image
		board string
		want  bool
	}{{old, "arista,c-360", true}, {old, "arista,c360", true}, {now, "arista,c360", true}, {now, "arista,w-318", false}, {now, "", false}} {
		if got := c.i.For(c.board); got != c.want {
			t.Errorf("%v for %q: %v, want %v", c.i.Boards, c.board, got, c.want)
		}
	}
}
