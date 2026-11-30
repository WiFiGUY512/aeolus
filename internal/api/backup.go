package api

// The manager's backups of itself (0374). It makes one every so many
// hours, in a directory of its own, of what a manager on a new disk needs
// to be this manager again: its change log, its sign-ins, and the keys it
// is known by. Its stores are open, and the change log's file is its
// alone, so only the manager can make a copy of them that is whole: each
// store writes one of itself as it runs. An admin at the Org lists them,
// asks for one now, and takes a sealed one away; `aeolus restore` puts one
// back.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/alerts"
	"github.com/WiFiGUY512/aeolus/internal/backup"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
	"github.com/WiFiGUY512/aeolus/internal/secret"
)

// Backups says where the manager keeps its backups, and the files of its
// own a backup holds beside its stores: the secret key that opens what it
// sealed, and its TLS certificate and key, which the APs pin.
type Backups struct {
	Dir    string
	Key    string
	Cert   string
	TLSKey string
}

const (
	// backupEvery and backupKeep are what the Org's settings are unless
	// set: a backup a day, and a week of them.
	backupEvery = 24
	backupKeep  = 7
	// backupRetry is how long a backup that failed waits to be tried again
	// by itself.
	backupRetry = time.Hour
	// backupStamp is how a backup's name says when it was made, in UTC.
	backupStamp = "20060102T150405Z"
	// backupHalf begins the name of what a backup being made is written
	// as: what is left of one, the manager stopped as it made it.
	backupHalf = ".making-"
)

// backupName is a backup's name: when it was made, whether it holds the
// APs' records too, and whether it is sealed.
var backupName = regexp.MustCompile(`^aeolus-backup-(\d{8}T\d{6}Z)(-records)?\.tar\.gz(\.sealed)?$`)

// errBackupBusy is the answer to a backup asked for as one is made.
var errBackupBusy = &apiError{http.StatusConflict, "a backup is being made: try again when it is done"}

// backupBook is how the manager's backups go: whether one is being made,
// and what came of the last one tried.
type backupBook struct {
	mu     sync.Mutex
	making bool
	tried  time.Time
	err    string
}

// WithBackups has the manager keep backups of itself (0374).
func (s *Server) WithBackups(b Backups) *Server {
	s.backups = &b
	return s
}

// backupKept is one backup the manager keeps.
type backupKept struct {
	Name    string    `json:"name"`
	Made    time.Time `json:"made"`
	Size    int64     `json:"size"`
	Records bool      `json:"records"`
	Sealed  bool      `json:"sealed"`
}

// backupsKept lists the backups in dir, the newest first.
func backupsKept(dir string) []backupKept {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []backupKept
	for _, e := range entries {
		m := backupName.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		made, err := time.Parse(backupStamp, m[1])
		if err != nil {
			continue
		}
		k := backupKept{Name: e.Name(), Made: made, Records: m[2] != "", Sealed: m[3] != ""}
		if fi, err := e.Info(); err == nil {
			k.Size = fi.Size()
		}
		out = append(out, k)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Made.After(out[j].Made) })
	return out
}

// backupSet is what the Org says of the manager's backups.
type backupSet struct {
	every      time.Duration // how often one is made by itself; 0, none is
	keep       int
	records    bool
	passphrase string
}

// backupSettings reads what the Org says of the manager's backups, the
// passphrase opened. One that is set and does not open is an error, and no
// backup is then made: one made without it would hold the keys in the
// clear where a person had asked that none does.
func (s *Server) backupSettings(state *change.State) (backupSet, error) {
	set := backupSet{every: backupEvery * time.Hour, keep: backupKeep}
	t := state.Org.Locations
	root := t.Root()
	if r, ok := t.Resolve(root, "system.backup.every"); ok {
		if n := number(r.Value); n != nil && *n >= 0 {
			set.every = time.Duration(*n) * time.Hour
		}
	}
	if r, ok := t.Resolve(root, "system.backup.keep"); ok {
		if n := number(r.Value); n != nil && *n >= 1 {
			set.keep = int(*n)
		}
	}
	if r, ok := t.Resolve(root, "system.backup.records"); ok {
		set.records, _ = r.Value.(bool)
	}
	if r, ok := t.Resolve(root, "system.backup.passphrase"); ok {
		v := r.Value
		if secret.IsSealed(v) {
			opened, err := s.reveal("system.backup.passphrase", v)
			if err != nil {
				return set, fmt.Errorf("the backups' passphrase is set and cannot be opened: %w", err)
			}
			v = opened
		}
		set.passphrase, _ = v.(string)
		if set.passphrase == "" {
			return set, errors.New("the backups' passphrase is set and cannot be read")
		}
	}
	return set, nil
}

// backupRoom refuses a backup the disk has no room for: the stores are
// copied whole before they are packed.
func (s *Server) backupRoom(dir string, records bool) error {
	var need int64 = 16 << 20
	for i, f := range s.files {
		// The change log first, then what the APs said (WithFiles).
		if i > 0 && !records {
			break
		}
		if fi, err := os.Stat(f); err == nil {
			need += fi.Size() * 3 / 2
		}
	}
	if _, free, ok := diskOf(filepath.Join(dir, "x")); ok && free < uint64(need) {
		return fmt.Errorf("the disk the backups are kept on has %d MB free, and this one may take %d MB", free>>20, need>>20)
	}
	return nil
}

// backUp makes a backup now, and lets go of those past what the Org keeps.
// One is made at a time.
func (s *Server) backUp(state *change.State, now time.Time, records bool) (backupKept, error) {
	b := &s.backing
	b.mu.Lock()
	if b.making {
		b.mu.Unlock()
		return backupKept{}, errBackupBusy
	}
	b.making = true
	b.mu.Unlock()
	kept, err := s.backUpNow(state, now, records)
	b.mu.Lock()
	b.making, b.tried, b.err = false, now, ""
	if err != nil {
		b.err = err.Error()
	}
	b.mu.Unlock()
	return kept, err
}

// backUpNow makes a backup now, as the settings say: written whole into
// the backups' directory, after which those beyond what is kept go.
func (s *Server) backUpNow(state *change.State, now time.Time, records bool) (backupKept, error) {
	var none backupKept
	set, err := s.backupSettings(state)
	if err != nil {
		return none, err
	}
	dir := s.backups.Dir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return none, err
	}
	if err := s.backupRoom(dir, records); err != nil {
		return none, err
	}
	o := backup.Options{Version: s.version, Full: records, Now: now, Passphrase: set.passphrase, Tmp: dir,
		Snapshots: []backup.Snapshot{{Name: "aeolus.db", Take: s.log.CopyTo}}}
	if s.sessions != nil {
		o.Snapshots = append(o.Snapshots, backup.Snapshot{Name: "sessions.db", Take: s.sessions.CopyTo})
	}
	if records {
		o.Snapshots = append(o.Snapshots, backup.Snapshot{Name: "conditions.db", Take: s.conds.CopyTo})
	}
	for _, f := range []backup.File{{Name: "secret.key", Path: s.backups.Key}, {Name: "tls.crt", Path: s.backups.Cert, Optional: true},
		{Name: "tls.key", Path: s.backups.TLSKey, Optional: true}} {
		if f.Path != "" {
			o.Files = append(o.Files, f)
		}
	}
	// And where the certificate is being renewed (0375), the next one and
	// the one before, so that a manager put back is as far along.
	if s.backups.Cert != "" && s.backups.TLSKey != "" {
		o.Files = append(o.Files, backup.File{Name: "tls.next.crt", Path: managercert.Beside(s.backups.Cert, "next"), Optional: true},
			backup.File{Name: "tls.next.key", Path: managercert.Beside(s.backups.TLSKey, "next"), Optional: true},
			backup.File{Name: "tls.prev.crt", Path: managercert.Beside(s.backups.Cert, "prev"), Optional: true})
	}
	name := "aeolus-backup-" + now.UTC().Format(backupStamp)
	if records {
		name += "-records"
	}
	name += ".tar.gz"
	if set.passphrase != "" {
		name += ".sealed"
	}
	tmp, err := os.CreateTemp(dir, backupHalf+"*")
	if err != nil {
		return none, err
	}
	defer os.Remove(tmp.Name())
	_, err = backup.Make(tmp, o)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return none, err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return none, err
	}
	all := backupsKept(dir)
	for i, k := range all {
		if i >= set.keep {
			if err := os.Remove(filepath.Join(dir, k.Name)); err != nil {
				slog.Warn("backups: an old one was not let go of", "name", k.Name, "err", err)
			}
		}
	}
	for _, k := range all {
		if k.Name == name {
			return k, nil
		}
	}
	return backupKept{Name: name, Made: now.UTC().Truncate(time.Second), Records: records, Sealed: set.passphrase != ""}, nil
}

// Backups makes the manager's backups of itself as they fall due (0374),
// looking every interval until ctx ends: one where the newest kept is
// older than the Org says, or there is none. One that failed is tried
// again in an hour.
func (s *Server) Backups(ctx context.Context, every time.Duration) {
	if s.backups == nil {
		return
	}
	// What a backup left half made, the manager stopped as it made it.
	if entries, err := os.ReadDir(s.backups.Dir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), backupHalf) {
				os.RemoveAll(filepath.Join(s.backups.Dir, e.Name()))
			}
		}
	}
	nowAndEvery(ctx, every, func() {
		now := time.Now()
		state := s.log.Snapshot()
		set, _ := s.backupSettings(state)
		if set.every <= 0 {
			return
		}
		if kept := backupsKept(s.backups.Dir); len(kept) > 0 && now.Sub(kept[0].Made) < set.every {
			return
		}
		s.backing.mu.Lock()
		wait := s.backing.err != "" && now.Sub(s.backing.tried) < backupRetry
		s.backing.mu.Unlock()
		if wait {
			return
		}
		k, err := s.backUp(state, now, set.records)
		if err != nil {
			slog.Warn("backups: one was not made", "err", err)
			return
		}
		slog.Info("backups: made", "name", k.Name, "bytes", k.Size)
	})
}

// managerAlerts is what needs attention on the manager itself, the Org's,
// at the root of Locations: a kind more is a line here.
func (s *Server) managerAlerts(state *change.State, now time.Time) []alerts.Alert {
	return append(s.backupAlerts(state, now), s.certAlerts(state, now)...)
}

// backupAlerts is what needs attention about the manager's backups of
// itself (0374): the Org's, at the root of Locations.
func (s *Server) backupAlerts(state *change.State, now time.Time) []alerts.Alert {
	if s.backups == nil {
		return nil
	}
	set, _ := s.backupSettings(state)
	in := alerts.BackupInput{Node: state.Org.Locations.Root(), Now: now, Every: set.every, Started: s.started}
	if kept := backupsKept(s.backups.Dir); len(kept) > 0 {
		in.Last = &kept[0].Made
	}
	s.backing.mu.Lock()
	in.Err = s.backing.err
	s.backing.mu.Unlock()
	return alerts.ForBackup(in)
}

// backupList is the manager's backups of itself, for an admin at the Org:
// GET /v1/backups. kept says whether this manager keeps any; dir where;
// every (hours), keep, records and sealed what the Org says of them, sealed
// that a passphrase is set; making that one is being made; tried and error
// what came of the last one tried; and backups, the newest first, each
// {name, made, size, records, sealed}.
func (s *Server) backupList(w http.ResponseWriter, _ *http.Request, c call) error {
	if !administers(c) {
		return errNotFound
	}
	if s.backups == nil {
		writeJSON(w, http.StatusOK, map[string]any{"kept": false, "backups": []backupKept{}})
		return nil
	}
	set, err := s.backupSettings(c.state)
	kept := backupsKept(s.backups.Dir)
	if kept == nil {
		kept = []backupKept{}
	}
	out := map[string]any{"kept": true, "dir": s.backups.Dir, "every": int(set.every / time.Hour), "keep": set.keep, "records": set.records,
		"sealed": set.passphrase != "", "backups": kept}
	b := &s.backing
	b.mu.Lock()
	out["making"] = b.making
	if !b.tried.IsZero() {
		out["tried"] = b.tried
	}
	out["error"] = b.err
	b.mu.Unlock()
	if err != nil {
		out["error"] = err.Error()
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// backupMake makes a backup now: POST /v1/backups {records?}, an admin's
// at the Org. Without the APs' records it is made as the request waits,
// and is the answer; with them it takes minutes, and the answer is that it
// has begun: GET /v1/backups says how it went.
func (s *Server) backupMake(w http.ResponseWriter, r *http.Request, c call) error {
	if !administers(c) {
		return errNotFound
	}
	if s.backups == nil {
		return &apiError{http.StatusConflict, "this manager keeps no backups: it was started with none (-backups off)"}
	}
	var b struct {
		Records bool `json:"records"`
	}
	if err := readJSON(r, &b); err != nil {
		return err
	}
	now := time.Now()
	if b.Records {
		s.backing.mu.Lock()
		busy := s.backing.making
		s.backing.mu.Unlock()
		if busy {
			return errBackupBusy
		}
		go func() {
			k, err := s.backUp(c.state, now, true)
			if err != nil {
				slog.Warn("backups: one asked for was not made", "by", c.actor, "err", err)
				return
			}
			slog.Info("backups: made", "name", k.Name, "bytes", k.Size, "by", c.actor)
		}()
		writeJSON(w, http.StatusAccepted, map[string]any{"making": true})
		return nil
	}
	k, err := s.backUp(c.state, now, false)
	if err != nil {
		var known *apiError
		if errors.As(err, &known) {
			return err
		}
		return &apiError{http.StatusConflict, "the backup was not made: " + err.Error()}
	}
	slog.Info("backups: made", "name", k.Name, "bytes", k.Size, "by", c.actor)
	writeJSON(w, http.StatusCreated, k)
	return nil
}

// backupOf is the backup a request names, where the manager keeps it.
func (s *Server) backupOf(r *http.Request) (backupKept, error) {
	name := r.PathValue("name")
	if s.backups == nil || !backupName.MatchString(name) {
		return backupKept{}, errNotFound
	}
	for _, k := range backupsKept(s.backups.Dir) {
		if k.Name == name {
			return k, nil
		}
	}
	return backupKept{}, errNotFound
}

// backupFile hands a backup out: GET /v1/backups/{name}, an admin's at the
// Org. A sealed one alone: a backup holds the manager's secret key, and
// one that is not sealed would carry it in the clear wherever the file
// went.
func (s *Server) backupFile(w http.ResponseWriter, r *http.Request, c call) error {
	if !administers(c) {
		return errNotFound
	}
	k, err := s.backupOf(r)
	if err != nil {
		return err
	}
	if !k.Sealed {
		return &apiError{http.StatusConflict, "this backup is not sealed, and holds the manager's keys in the clear: it stays on the manager's host. Set a passphrase for the backups (system.backup.passphrase at the Org) and make one, and that one can be taken away"}
	}
	f, err := os.Open(filepath.Join(s.backups.Dir, k.Name))
	if err != nil {
		return errNotFound
	}
	defer f.Close()
	slog.Info("backups: handed out", "name", k.Name, "to", c.actor)
	slowTransfer(w)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+k.Name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", k.Made, f)
	return nil
}

// backupRemove lets go of a backup: DELETE /v1/backups/{name}, an admin's
// at the Org.
func (s *Server) backupRemove(w http.ResponseWriter, r *http.Request, c call) error {
	if !administers(c) {
		return errNotFound
	}
	k, err := s.backupOf(r)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.backups.Dir, k.Name)); err != nil {
		return err
	}
	slog.Info("backups: let go of", "name", k.Name, "by", c.actor)
	writeJSON(w, http.StatusOK, map[string]any{"removed": k.Name})
	return nil
}
