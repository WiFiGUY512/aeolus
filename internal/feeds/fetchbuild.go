package feeds

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// A build's feeds fetched by the manager itself (0472). An image built with
// a kernel of its own needs its own build's packages, and a manager starts
// with none: until someone copied them in, an AP on such an image took
// OpenWrt's snapshot's instead, which do not fit it, and could not join
// (2026-12-27, the first tester with an Arista AP). So where an AP asks for
// its build's feed and there is none, the manager fetches it from the
// build's release, whose index.json names it, with its hash:
//
//	"feeds": [{"target": "ipq807x", "kernel": "6.18.64~8b50...-r1",
//	           "name": "feed-ipq807x.tar.gz", "size": 1, "sha256": "..."}]
//
// Anyone who reaches the manager can ask, an AP having no token before it
// joins, so what is fetched is bounded: only a feed of a release of the
// repositories the manager was given, one at a time, and no more kept than
// maxFetched, the least recently asked for going first. A feed put there by
// hand is never touched.

const (
	// The AP waits 15 seconds for an answer: said before that, a build that
	// is not published is a 404 on the first ask.
	fetchAnswer  = 10 * time.Second
	fetchLimit   = 30 * time.Minute
	missingFresh = time.Hour       // a build no release has is not looked for again within it
	failedFresh  = 2 * time.Minute // nor one that could not be fetched
	maxIndex     = 4 << 20
	maxArchive   = 256 << 20
	maxUnpacked  = 512 << 20
	maxFeedFiles = 10000
	maxFetched   = 1 << 30
	maxAsked     = 256        // builds remembered as asked for
	marker       = ".fetched" // in a feed the manager fetched: its size, and by its time when it was last asked for
	fetchDir     = ".fetching"
)

// DefaultFeedSources is where the manager fetches builds' feeds from unless
// told: the openwrt-arista port's releases.
const DefaultFeedSources = "github:WiFiGUY512/openwrt-arista-installer"

var (
	repository = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	sum        = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	targetName = regexp.MustCompile(`^[a-z0-9_]+$`)
)

var errNoFeed = errors.New("no release has a feed for this build and kernel")

// ParseFeedSources reads where builds' feeds are fetched from: a list, comma
// between, of github:<owner>/<repo>; "off" or none, nowhere. It gives the
// address each repository's releases' files are under.
func ParseFeedSources(s string) ([]string, error) {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" || part == "off" {
			continue
		}
		repo, ok := strings.CutPrefix(part, "github:")
		if !ok || !repository.MatchString(repo) {
			return nil, fmt.Errorf("module feed source %q: github:<owner>/<repo>, or off", part)
		}
		out = append(out, "https://github.com/"+repo+"/releases/download")
	}
	return out, nil
}

// asked is a build's feed that was asked for: being fetched until done is
// closed, and then how that went, and when.
type asked struct {
	done chan struct{}
	err  error
	at   time.Time
}

// FetchFrom has m fetch the feeds it lacks from the releases under bases
// (0472), and clears what a fetch cut short left behind.
func (m *Modules) FetchFrom(bases []string) {
	os.RemoveAll(filepath.Join(m.dir, fetchDir))
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bases, m.asked, m.one = bases, map[string]*asked{}, make(chan struct{}, 1)
	if m.client == nil {
		m.client = client(ConnectLimit, AnswerLimit)
		m.client.Timeout = fetchLimit
	}
}

// Offers says whether the packages of build tag for kernel are here, or in a
// release to be fetched when an AP asks (0474). It fetches none of them.
func (m *Modules) Offers(ctx context.Context, kernel, tag string) (bool, error) {
	key := kernel + "/" + tag
	if strings.Contains(kernel, "/") || strings.Contains(tag, "/") || strings.Contains(key, "..") {
		return false, nil
	}
	if m.feed(key) != "" {
		return true, nil
	}
	m.mu.Lock()
	bases := m.bases
	m.mu.Unlock()
	var failed error
	for _, base := range bases {
		_, err := m.findFeed(ctx, base+"/"+url.PathEscape(tag)+"/", kernel)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, errNoFeed) {
			failed = err
		}
	}
	return false, failed
}

// want has the feed for key, <kernel>/<build tag>, fetched, unless it was
// lately found not to be there, and waits a little for how it goes. It
// returns the status to answer with where the feed is still not here: 404
// where no release has it, 503 while it is being fetched, 502 where it could
// not be; 200 once it is.
func (m *Modules) want(ctx context.Context, key string) int {
	m.mu.Lock()
	if len(m.bases) == 0 {
		m.mu.Unlock()
		return http.StatusNotFound
	}
	a := m.asked[key]
	if a != nil && !a.at.IsZero() {
		age := m.now().Sub(a.at)
		if a.err == nil || (errors.Is(a.err, errNoFeed) && age >= missingFresh) || (!errors.Is(a.err, errNoFeed) && age >= failedFresh) {
			a = nil // here once and gone since, or worth another try
		}
	}
	if a == nil {
		if len(m.asked) >= maxAsked && m.asked[key] == nil {
			for k, o := range m.asked {
				if !o.at.IsZero() {
					delete(m.asked, k)
				}
			}
			if len(m.asked) >= maxAsked {
				m.mu.Unlock()
				return http.StatusServiceUnavailable
			}
		}
		a = &asked{done: make(chan struct{})}
		m.asked[key] = a
		go m.bring(key, a)
	}
	wait := m.answer
	m.mu.Unlock()
	if wait == 0 {
		wait = fetchAnswer
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-a.done:
	case <-t.C:
		return http.StatusServiceUnavailable
	case <-ctx.Done():
		return http.StatusServiceUnavailable
	}
	switch {
	case a.err == nil:
		return http.StatusOK
	case errors.Is(a.err, errNoFeed):
		return http.StatusNotFound
	}
	return http.StatusBadGateway
}

// bring fetches the feed for key, one at a time, and says how it went. It
// outlives the request that asked.
func (m *Modules) bring(key string, a *asked) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchLimit)
	defer cancel()
	kernel, tag, _ := strings.Cut(key, "/")
	err := m.fetchFeed(ctx, kernel, tag)
	switch {
	case errors.Is(err, errNoFeed):
		slog.Info("module feeds: no release has this build's packages", "build", tag, "kernel", kernel)
	case err != nil:
		slog.Warn("module feeds: this build's packages could not be fetched", "build", tag, "kernel", kernel, "err", err)
	}
	m.mu.Lock()
	a.err, a.at = err, m.now()
	if err == nil {
		m.look()
	}
	m.mu.Unlock()
	close(a.done)
}

// releaseFeed is a feed as a release's index.json names it.
type releaseFeed struct {
	Target string `json:"target"`
	Kernel string `json:"kernel"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// fetchFeed fetches the feed of build tag for kernel from the first of the
// repositories whose release has it. A repository that cannot be asked is
// what went wrong only where no other has it.
func (m *Modules) fetchFeed(ctx context.Context, kernel, tag string) error {
	var failed error
	for _, base := range m.bases {
		at := base + "/" + tag + "/"
		f, err := m.findFeed(ctx, at, kernel)
		if err == nil {
			select {
			case m.one <- struct{}{}:
			case <-ctx.Done():
				return ctx.Err()
			}
			err = m.keepFeed(ctx, at, tag, f)
			<-m.one
			if err == nil {
				return nil
			}
		}
		if !errors.Is(err, errNoFeed) {
			failed = err
		}
	}
	if failed != nil {
		return failed
	}
	return errNoFeed
}

// get asks for url; a file that is not there is errNoFeed.
func (m *Modules) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "aeolus-feeds")
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNoFeed
	}
	return nil, fmt.Errorf("%s answered %d", url, resp.StatusCode)
}

// findFeed is the feed for kernel in the release whose files are under at.
func (m *Modules) findFeed(ctx context.Context, at, kernel string) (releaseFeed, error) {
	resp, err := m.get(ctx, at+"index.json")
	if err != nil {
		return releaseFeed{}, err
	}
	defer resp.Body.Close()
	var idx struct {
		Feeds []releaseFeed `json:"feeds"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxIndex)).Decode(&idx); err != nil {
		return releaseFeed{}, fmt.Errorf("the release's index.json: %w", err)
	}
	for _, f := range idx.Feeds {
		if f.Kernel != kernel {
			continue
		}
		if !targetName.MatchString(f.Target) || !segment.MatchString(f.Name) || !sum.MatchString(f.SHA256) || f.Size <= 0 || f.Size > maxArchive {
			return releaseFeed{}, fmt.Errorf("the release's index.json names a feed for kernel %s that cannot be used", kernel)
		}
		return f, nil
	}
	return releaseFeed{}, errNoFeed
}

// keepFeed fetches feed f of build tag, and puts it in place whole, only
// where it has the size and hash the release's index gives and is that
// kernel's feed.
func (m *Modules) keepFeed(ctx context.Context, at, tag string, f releaseFeed) error {
	home := filepath.Join(m.dir, tag, "feed-"+f.Target)
	if _, err := os.Lstat(home); err == nil {
		return fmt.Errorf("%s is there already, and is not a feed for kernel %s", home, f.Kernel)
	}
	if err := os.MkdirAll(filepath.Join(m.dir, fetchDir), 0o755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(filepath.Join(m.dir, fetchDir), "feed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	slog.Info("module feeds: fetching this build's packages", "build", tag, "target", f.Target, "mb", f.Size>>20)
	archive, err := os.Create(filepath.Join(work, "archive"))
	if err != nil {
		return err
	}
	defer archive.Close()
	resp, err := m.get(ctx, at+f.Name)
	if errors.Is(err, errNoFeed) {
		return fmt.Errorf("the release names %s and does not have it", f.Name)
	} else if err != nil {
		return err
	}
	defer resp.Body.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(archive, h), io.LimitReader(resp.Body, f.Size+1))
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); n != f.Size || !strings.EqualFold(got, f.SHA256) {
		return fmt.Errorf("%s is not what the release's index says: %d bytes, SHA-256 %s", f.Name, n, got)
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	feed := filepath.Join(work, "feed-"+f.Target)
	size, err := unpack(archive, work, "feed-"+f.Target)
	if err != nil {
		return fmt.Errorf("%s: %w", f.Name, err)
	}
	for _, p := range []string{"packages.adb", "kernel-" + f.Kernel + ".apk"} {
		if _, err := os.Lstat(filepath.Join(feed, "packages", p)); err != nil {
			return fmt.Errorf("%s has no packages/%s", f.Name, p)
		}
	}
	if err := os.WriteFile(filepath.Join(feed, marker), []byte(fmt.Sprintf("%d\n", size)), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(home), 0o755); err != nil {
		return err
	}
	if err := os.Rename(feed, home); err != nil {
		return err
	}
	slog.Info("module feeds: this build's packages are here", "build", tag, "target", f.Target, "kernel", f.Kernel)
	m.trim(home)
	return nil
}

// unpack puts the feed top of a .tar.gz in dir: its indexes and packages,
// at top/<a>/<file> or top/<a>/<b>/<file>, as files, and refuses anything
// else in it. It gives what they take.
func unpack(r io.Reader, dir, top string) (int64, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	var total int64
	files := 0
	for tr := tar.NewReader(gz); ; {
		hd, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return total, nil
		}
		if err != nil {
			return 0, err
		}
		if hd.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(hd.Name, "./"), "/")
		if hd.Typeflag == tar.TypeDir && (name == "" || name == ".") {
			continue
		}
		parts := strings.Split(name, "/")
		ok := parts[0] == top && len(parts) <= 4
		for _, p := range parts {
			ok = ok && segment.MatchString(p)
		}
		if !ok {
			return 0, fmt.Errorf("%q is not a place in a feed", hd.Name)
		}
		if hd.Typeflag == tar.TypeDir {
			continue // made for the files in it
		}
		last := parts[len(parts)-1]
		if hd.Typeflag != tar.TypeReg || len(parts) < 3 || (last != "packages.adb" && !strings.HasSuffix(last, ".apk")) {
			return 0, fmt.Errorf("%q is neither an index nor a package", hd.Name)
		}
		files++
		total += hd.Size
		if files > maxFeedFiles || total > maxUnpacked {
			return 0, errors.New("larger than a feed is")
		}
		p := filepath.Join(dir, filepath.Join(parts...))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return 0, err
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return 0, err
		}
		_, err = io.Copy(f, tr)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return 0, err
		}
		// Its own time: of several builds' feeds for one kernel, the one
		// with the newest index is served by the kernel alone.
		if !hd.ModTime.IsZero() && hd.ModTime.Before(time.Now()) {
			os.Chtimes(p, hd.ModTime, hd.ModTime)
		}
	}
}

// markUsed notes that the feed whose module feed is dir was asked for, where
// the manager fetched it.
func (m *Modules) markUsed(dir string) {
	p := filepath.Join(filepath.Dir(dir), marker)
	if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
		now := m.now()
		os.Chtimes(p, now, now)
	}
}

// trim takes away the fetched feeds least recently asked for, until those
// left are no more than may be kept, never keep, the one just fetched.
func (m *Modules) trim(keep string) {
	type fetched struct {
		dir  string
		size int64
		used time.Time
	}
	var all []fetched
	var total int64
	limit := m.maxFetched
	if limit == 0 {
		limit = maxFetched
	}
	found, _ := filepath.Glob(filepath.Join(m.dir, "*", "feed-*", marker))
	for _, p := range found {
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		f := fetched{dir: filepath.Dir(p), used: info.ModTime()}
		filepath.WalkDir(f.dir, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if i, err := d.Info(); err == nil {
					f.size += i.Size()
				}
			}
			return nil
		})
		total += f.size
		all = append(all, f)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].used.Before(all[j].used) })
	for _, f := range all {
		if total <= limit {
			return
		}
		if f.dir == keep {
			continue
		}
		if err := os.RemoveAll(f.dir); err != nil {
			slog.Warn("module feeds: a fetched feed could not be taken away", "dir", f.dir, "err", err)
			continue
		}
		os.Remove(filepath.Dir(f.dir)) // its build's directory, where that was its last
		total -= f.size
		slog.Info("module feeds: took away the fetched feed least recently asked for", "dir", f.dir)
	}
}
