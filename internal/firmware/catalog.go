package firmware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/library"
)

// Images fetched by model (0426). Where a build of OpenWrt publishes its
// sysupgrade images with the hash of each, the manager can say what there
// is for each kind of AP it has, and fetch the one a person picks, so that
// no image has to be carried to it by hand. A source answers for a board,
// and for the target the APs of that board run: OpenWrt's own releases
// (each release's profiles.json for a target), and a port's releases on
// GitHub (each release's index.json, as the openwrt-arista installer
// publishes them). Sources are a list, so another kind is one more type.

// Offer is an image a source has for a board: where it is, its hash and
// size, and the release it is of, as the source says.
type Offer struct {
	Source    string    `json:"source"`
	Release   string    `json:"release"` // its name, as the image kept of it names its release (NameOf, 0427)
	Version   string    `json:"version"`
	Revision  string    `json:"revision"`
	Build     string    `json:"build,omitempty"`   // a port build's tag
	Testing   bool      `json:"testing,omitempty"` // a pre-release, or a release candidate
	Name      string    `json:"name"`              // the name it is kept under
	URL       string    `json:"url"`
	SHA256    string    `json:"sha256"`
	Size      int64     `json:"size,omitempty"`
	Published time.Time `json:"published,omitempty"`
}

// Source is where images for some boards are published.
type Source interface {
	// Name says the source to a person: OpenWrt, or github.com/owner/repo.
	Name() string
	// Offers is what the source has for board, run on target, the newest
	// first; none, with no error, where it has nothing for it.
	Offers(ctx context.Context, get Getter, board, target string) ([]Offer, error)
}

// Getter reads the JSON at url into v, from what was read within fresh.
type Getter func(ctx context.Context, url string, fresh time.Duration, v any) error

// Catalog asks its sources, keeping what they said for a while, and fetches
// the images they offer.
type Catalog struct {
	Sources   []Source
	HTTP      *http.Client
	UserAgent string

	mu   sync.Mutex
	read map[string]readBody
	now  func() time.Time
}

// readBody is what a URL answered, and when; or how it failed.
type readBody struct {
	body []byte
	err  error
	at   time.Time
}

const (
	// listFresh is how long a list of releases is kept: a new release is
	// seen within it.
	listFresh = time.Hour
	// fileFresh is how long a release's own file is kept: it does not
	// change once published.
	fileFresh = 24 * time.Hour
	// failFresh is how long a failure is kept, so a source that is down is
	// not asked on every look.
	failFresh = 5 * time.Minute
	// maxJSON is the most of a JSON file read: a target's profiles.json
	// with every board is a few hundred KiB.
	maxJSON = 16 << 20
	// keepOffers is how many releases a source offers for a board.
	keepOffers = 6
)

// NewCatalog is a catalog of sources, asking with client.
func NewCatalog(sources []Source, client *http.Client, userAgent string) *Catalog {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	return &Catalog{Sources: sources, HTTP: client, UserAgent: userAgent, read: map[string]readBody{}, now: time.Now}
}

// Offers is what every source has for board, run on target: each source's
// newest first, and how each source that could not be asked failed.
func (c *Catalog) Offers(ctx context.Context, board, target string) ([]Offer, []error) {
	board = library.Board(board)
	var out []Offer
	var errs []error
	for _, src := range c.Sources {
		list, err := src.Offers(ctx, c.getJSON, board, target)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", src.Name(), err))
		}
		out = append(out, list...)
	}
	return out, errs
}

// Find is the offer for board, run on target, of the image whose hash is
// sum.
func (c *Catalog) Find(ctx context.Context, board, target, sum string) (Offer, bool) {
	list, _ := c.Offers(ctx, board, target)
	for _, o := range list {
		if strings.EqualFold(o.SHA256, sum) {
			return o, true
		}
	}
	return Offer{}, false
}

// Fetch fetches an offer's image into the store, kept only where it is the
// size and has the hash its source gives, and is a sysupgrade image: as one
// added by a person is, by.
func (c *Catalog) Fetch(ctx context.Context, o Offer, s *Store, by string) (Image, bool, error) {
	if o.Size > MaxImage {
		return Image{}, false, ErrTooLarge
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.URL, nil)
	if err != nil {
		return Image{}, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Image{}, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Image{}, false, fmt.Errorf("%s answered %s", hostOf(o.URL), resp.Status)
	}
	return s.AddChecked(resp.Body, o.Name, by, o.SHA256)
}

// getJSON reads the JSON at url into v, from what was read within fresh
// where there is that, and from a failure within failFresh.
func (c *Catalog) getJSON(ctx context.Context, url string, fresh time.Duration, v any) error {
	c.mu.Lock()
	r, ok := c.read[url]
	c.mu.Unlock()
	now := c.now()
	if !ok || (r.err == nil && now.Sub(r.at) >= fresh) || (r.err != nil && now.Sub(r.at) >= failFresh) {
		r = readBody{at: now}
		r.body, r.err = c.get(ctx, url)
		if ctx.Err() != nil && r.err != nil {
			return r.err // cut short here, not the source's failure
		}
		c.mu.Lock()
		c.read[url] = r
		c.mu.Unlock()
	}
	if r.err != nil {
		return r.err
	}
	return json.Unmarshal(r.body, v)
}

// errNotThere is a file the source does not have, as a target no release
// of it builds for.
var errNotThere = errors.New("not there")

// get reads url whole.
func (c *Catalog) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotThere
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", hostOf(url), resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxJSON {
		return nil, fmt.Errorf("%s: larger than %d MiB", url, maxJSON>>20)
	}
	return body, nil
}

// hostOf is the host a URL names, for what it answered.
func hostOf(url string) string {
	rest, _ := strings.CutPrefix(url, "https://")
	rest, _ = strings.CutPrefix(rest, "http://")
	host, _, _ := strings.Cut(rest, "/")
	return host
}

// forBoard says whether a list of boards, as a source names them, has
// board: by the names OpenWrt gives boards now (0174).
func forBoard(boards []string, board string) bool {
	return slices.ContainsFunc(boards, func(b string) bool { return library.Board(b) == board })
}

var (
	// fileRE is a file's name as a source gives it, to be put in a URL.
	fileRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,200}$`)
	// sumRE is a SHA-256 written out, as a source gives it.
	sumRE = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	// versionRE is a release of OpenWrt by its number: 25.12.6, 25.12.0-rc1.
	versionRE = regexp.MustCompile(`^([0-9]+\.[0-9]+)\.[0-9]+(-rc[0-9]+)?$`)
)

// OpenWrt is OpenWrt's own releases (0426): Base, as
// https://downloads.openwrt.org, with .versions.json and each release's
// profiles.json for a target. It offers the newest releases of the stable
// series, and the newest of the series before.
type OpenWrt struct {
	Base string
}

// Name says the source.
func (o OpenWrt) Name() string { return "OpenWrt" }

// Offers is the sysupgrade image of each release offered, for board.
func (o OpenWrt) Offers(ctx context.Context, get Getter, board, target string) ([]Offer, error) {
	if !targetRE.MatchString(target) {
		return nil, nil // the target its APs run is not known
	}
	base := strings.TrimSuffix(o.Base, "/")
	var v struct {
		Stable    string   `json:"stable_version"`
		OldStable string   `json:"oldstable_version"`
		List      []string `json:"versions_list"`
	}
	if err := get(ctx, base+"/.versions.json", listFresh, &v); err != nil {
		return nil, err
	}
	var out []Offer
	for _, ver := range offeredVersions(v.Stable, v.OldStable, v.List) {
		var p struct {
			Version  string `json:"version_number"`
			Revision string `json:"version_code"`
			Profiles map[string]struct {
				Devices []string `json:"supported_devices"`
				Images  []struct {
					Type       string `json:"type"`
					Filesystem string `json:"filesystem"`
					Name       string `json:"name"`
					SHA256     string `json:"sha256"`
					Size       int64  `json:"size"`
				} `json:"images"`
			} `json:"profiles"`
		}
		dir := base + "/releases/" + ver + "/targets/" + target + "/"
		if err := get(ctx, dir+"profiles.json", fileFresh, &p); errors.Is(err, errNotThere) {
			continue // that release builds nothing for the target
		} else if err != nil {
			return out, err
		}
		for _, name := range sortedKeys(p.Profiles) {
			prof := p.Profiles[name]
			if !forBoard(prof.Devices, board) {
				continue
			}
			for _, img := range prof.Images {
				if img.Type != "sysupgrade" || !fileRE.MatchString(img.Name) || !sumRE.MatchString(img.SHA256) {
					continue
				}
				out = append(out, Offer{Source: o.Name(), Release: ReleaseOf(p.Version, p.Revision), Version: p.Version, Revision: p.Revision,
					Testing: strings.Contains(ver, "-rc"), Name: img.Name, URL: dir + img.Name, SHA256: strings.ToLower(img.SHA256), Size: img.Size})
				break
			}
			break
		}
	}
	return out, nil
}

// offeredVersions is the releases of OpenWrt offered: the newest three of
// the stable series, its release candidates left out once it is out, and
// the newest of the series before.
func offeredVersions(stable, old string, list []string) []string {
	series := func(v string) string {
		if m := versionRE.FindStringSubmatch(v); m != nil {
			return m[1]
		}
		return ""
	}
	var out []string
	for _, v := range list {
		if len(out) == 3 {
			break
		}
		if s := series(v); s != "" && s == series(stable) && !strings.Contains(v, "-rc") {
			out = append(out, v)
		}
	}
	if old != "" && versionRE.MatchString(old) && !slices.Contains(out, old) {
		out = append(out, old)
	}
	return out
}

// sortedKeys is a map's keys in order, so what is offered is the same each
// time.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// GitHub is a port's releases on GitHub (0426), as the openwrt-arista
// installer publishes them: each release carries an index.json that names,
// for each model it has images of, its boards and the name, size and hash
// of each image. API is https://api.github.com unless set.
type GitHub struct {
	Repo string // owner/repo
	API  string
}

// Name says the source.
func (g GitHub) Name() string { return "github.com/" + g.Repo }

// Offers is the sysupgrade image of board in each of the newest releases
// that has one, pre-releases said to be for testing.
func (g GitHub) Offers(ctx context.Context, get Getter, board, _ string) ([]Offer, error) {
	api := g.API
	if api == "" {
		api = "https://api.github.com"
	}
	var rels []struct {
		Tag        string    `json:"tag_name"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
		Published  time.Time `json:"published_at"`
		Assets     []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := get(ctx, strings.TrimSuffix(api, "/")+"/repos/"+g.Repo+"/releases?per_page=20", listFresh, &rels); err != nil {
		return nil, err
	}
	var out []Offer
	for _, rel := range rels {
		if len(out) == keepOffers {
			break
		}
		if rel.Draft || !fileRE.MatchString(rel.Tag) {
			continue
		}
		asset := func(name string) (string, int64, string, bool) {
			for _, a := range rel.Assets {
				if a.Name == name && strings.HasPrefix(a.URL, "https://") {
					return a.URL, a.Size, strings.TrimPrefix(a.Digest, "sha256:"), true
				}
			}
			return "", 0, "", false
		}
		indexURL, _, _, ok := asset("index.json")
		if !ok {
			continue
		}
		var idx struct {
			OpenWrt struct {
				Version  string `json:"version_number"`
				Revision string `json:"version_code"`
			} `json:"openwrt"`
			Models map[string]struct {
				Boards []string `json:"board_names"`
				Files  map[string]struct {
					Name   string `json:"name"`
					SHA256 string `json:"sha256"`
					Size   int64  `json:"size"`
				} `json:"files"`
			} `json:"models"`
		}
		if err := get(ctx, indexURL, fileFresh, &idx); err != nil {
			if errors.Is(err, errNotThere) {
				continue
			}
			return out, err
		}
		// Its code is the revision, then the port's build in brackets:
		// r38634-899e928421 (arista v2026.10.17.1-255-g2b76dc0).
		revision, _, _ := strings.Cut(idx.OpenWrt.Revision, " ")
		for _, key := range sortedKeys(idx.Models) {
			m := idx.Models[key]
			f, has := m.Files["sysupgrade"]
			if !forBoard(m.Boards, board) || !has || !fileRE.MatchString(f.Name) || !sumRE.MatchString(f.SHA256) {
				continue
			}
			url, size, digest, ok := asset(f.Name)
			// The index and the release must agree on the image, where
			// GitHub says its hash.
			if !ok || (digest != "" && !strings.EqualFold(digest, f.SHA256)) || (size != 0 && f.Size != 0 && size != f.Size) {
				continue
			}
			// Kept under its build's tag, as its builder names its output,
			// so the image says its build (0260).
			name := f.Name
			if !strings.HasPrefix(name, rel.Tag) {
				name = rel.Tag + "-" + name
			}
			out = append(out, Offer{Source: g.Name(), Release: NameOf(idx.OpenWrt.Version, revision, buildTag.FindString(name)), Version: idx.OpenWrt.Version, Revision: revision,
				Build: rel.Tag, Testing: rel.Prerelease, Name: name, URL: url, SHA256: strings.ToLower(f.SHA256), Size: f.Size, Published: rel.Published})
			break
		}
	}
	return out, nil
}

// ParseSources reads the sources a manager fetches from (0426): a list,
// comma between, of "openwrt" or "openwrt=<base URL>", and
// "github:<owner>/<repo>"; "off" or none, no source.
func ParseSources(s string) ([]Source, error) {
	var out []Source
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		switch {
		case part == "" || part == "off":
		case part == "openwrt":
			out = append(out, OpenWrt{Base: "https://downloads.openwrt.org"})
		case strings.HasPrefix(part, "openwrt="):
			base := strings.TrimPrefix(part, "openwrt=")
			if !strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://") {
				return nil, fmt.Errorf("firmware source %q: a base URL, as https://downloads.openwrt.org", part)
			}
			out = append(out, OpenWrt{Base: base})
		case strings.HasPrefix(part, "github:"):
			repo := strings.TrimPrefix(part, "github:")
			if !repoRE.MatchString(repo) {
				return nil, fmt.Errorf("firmware source %q: a repository, as github:owner/repo", part)
			}
			out = append(out, GitHub{Repo: repo})
		default:
			return nil, fmt.Errorf("firmware source %q: openwrt, openwrt=<base URL> or github:<owner>/<repo>", part)
		}
	}
	return out, nil
}

// repoRE is a GitHub repository: owner/repo.
var repoRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// DefaultSources is where a manager fetches images from unless told: OpenWrt's
// own releases, and the openwrt-arista port's.
const DefaultSources = "openwrt,github:WiFiGUY512/openwrt-arista-installer"
