package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/WiFiGUY512/aeolus/agent"
	"github.com/WiFiGUY512/aeolus/internal/api"
	"github.com/WiFiGUY512/aeolus/internal/bundle"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/changelog"
	"github.com/WiFiGUY512/aeolus/internal/conditions"
	"github.com/WiFiGUY512/aeolus/internal/dhcpwatch"
	"github.com/WiFiGUY512/aeolus/internal/feeds"
	"github.com/WiFiGUY512/aeolus/internal/firmware"
	"github.com/WiFiGUY512/aeolus/internal/managercert"
	"github.com/WiFiGUY512/aeolus/internal/mcpadapter"
	"github.com/WiFiGUY512/aeolus/internal/mdns"
	"github.com/WiFiGUY512/aeolus/internal/quickack"
	"github.com/WiFiGUY512/aeolus/internal/schema"
	"github.com/WiFiGUY512/aeolus/internal/secret"
	"github.com/WiFiGUY512/aeolus/internal/sessions"
	"github.com/WiFiGUY512/aeolus/internal/ui"
	"github.com/WiFiGUY512/aeolus/internal/wholefile"
)

// runServe serves the API over HTTPS until SIGINT or SIGTERM.
func runServe(args []string, stderr io.Writer) error {
	srv, start, closeAll, err := newServer(args, stderr)
	if err != nil {
		return err
	}
	defer closeAll()
	// A long poll, such as an AP waiting on its keys (0070), ends when the
	// server stops: its request's context is the server's, cancelled as
	// Shutdown starts, which would otherwise wait it out and give up.
	base, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	srv.BaseContext = func(net.Listener) context.Context { return base }
	srv.RegisterOnShutdown(cancelBase)
	start()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// What an AP sends is acknowledged at once (0145): its requests come
	// in pieces, and 40 ms would pass on each before the rest was let go.
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ServeTLS(quickack.Listener(ln), "", "") }()
	slog.Info("aeolus serving", "version", version, "listen", srv.Addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	slog.Info("aeolus stopping")
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// newServer opens everything serve needs and returns the configured server,
// a function that starts the DHCP listeners (0068), and one that closes it
// all.
func newServer(args []string, stderr io.Writer) (*http.Server, func(), func() error, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	db := fs.String("db", "/var/lib/aeolus/aeolus.db", "change log database")
	keyPath := fs.String("key", "/etc/aeolus/secret.key", "secret key file (must exist; see aeolus init)")
	listen := fs.String("listen", ":8443", "address to listen on")
	certPath := fs.String("cert", "/etc/aeolus/tls.crt", "TLS certificate (a self-signed one is made if missing)")
	tlsKeyPath := fs.String("tls-key", "/etc/aeolus/tls.key", "TLS private key")
	hosts := fs.String("hosts", envOr("AEOLUS_HOSTS", ""), "comma-separated names and IPs for a self-signed certificate")
	advertise := fs.String("advertise", envOr("AEOLUS_ADVERTISE", ""), "the address APs are told to reach the manager at, a name or an IP with a port or not (8443), where it is not the one they reach it by now: behind NAT, a load balancer or a Kubernetes service (0455)")
	condsPath := fs.String("conditions", "", "conditions database (default: conditions.db beside the change log)")
	sessionsPath := fs.String("sessions", "", "sign-in sessions and the record of sign-ins (default: sessions.db beside the change log) (0176)")
	keepDays := fs.Int("keep-state-days", defaultKeepDays(), "days to keep AP state reports (default from AEOLUS_KEEP_STATE_DAYS, else 30)")
	keepConns := fs.Int("keep-connection-days", envInt("AEOLUS_KEEP_CONNECTION_DAYS", 90), "days to keep each client's attempts to come online (0118); the clients themselves are kept for good")
	keepTrends := fs.Int("keep-trend-days", envInt("AEOLUS_KEEP_TREND_DAYS", 400), "days to keep the trends: each AP's usage and health by the hour, and each client's usage by the day (0140)")
	relayListen := fs.String("relay-listen", envOr("AEOLUS_RELAY_LISTEN", ":67"), "UDP address for relays' copies of DHCP requests, or off (0068)")
	knockListen := fs.String("knock-listen", envOr("AEOLUS_KNOCK_LISTEN", ":15002"), "TCP address for the option 224 listener, or off (0068)")
	mdnsName := fs.String("mdns", envOr("AEOLUS_MDNS", "aeolus"), "the name under .local the manager answers to by multicast DNS, for APs to find it by, or off (0151)")
	findAPs := fs.String("find-aps", envOr("AEOLUS_FIND_APS", "5m"), "how often the manager searches its own networks and its APs' for OpenWrt APs that have not joined, or off (0474)")
	findNets := fs.String("find-networks", envOr("AEOLUS_FIND_NETWORKS", ""), "the networks searched in place of the manager's own, such as 192.168.1.0/24, comma between: for a manager in a container, whose own is the container host's (0474)")
	feedDir := fs.String("feed-cache", envOr("AEOLUS_FEED_CACHE", ""), "directory for the cache of OpenWrt's feeds, or off (0069; default: feeds beside the change log)")
	feedMB := fs.Int("feed-cache-mb", envInt("AEOLUS_FEED_CACHE_MB", 2048), "the feed cache's size in MB (0069)")
	kmodDir := fs.String("kmod-feeds", envOr("AEOLUS_KMOD_FEEDS", ""), "directory of module feeds for images built with a kernel of their own, or off (0171; default: kmods beside the change log)")
	kmodSources := fs.String("kmod-sources", envOr("AEOLUS_KMOD_SOURCES", feeds.DefaultFeedSources), "where the manager fetches a build's module feed from when an AP asks for one it lacks: github:<owner>/<repo>, comma between; or off (0472)")
	agentDir := fs.String("agent-bundles", envOr("AEOLUS_AGENT_BUNDLES", ""), "directory for the agent bundles APs update from, or off (0079; default: agent beside the change log)")
	backupDir := fs.String("backups", envOr("AEOLUS_BACKUPS", ""), "directory the manager keeps backups of itself in, or off (0374; default: backups beside the change log)")
	firmwareDir := fs.String("firmware", envOr("AEOLUS_FIRMWARE", ""), "directory for the sysupgrade images the manager keeps for its APs, or off (0361; default: firmware beside the change log)")
	firmwareSources := fs.String("firmware-sources", envOr("AEOLUS_FIRMWARE_SOURCES", firmware.DefaultSources), "where the manager may fetch sysupgrade images from for its kinds of AP, when an admin asks: openwrt, openwrt=<base URL>, github:<owner>/<repo>, comma between; or off (0426)")
	viewListen := fs.String("viewing", envOr("AEOLUS_VIEWING", ""), "address of the viewing listener (0464): plain HTTP, every caller a viewer of the whole Org with no sign-in, nothing changed through it; for Home Assistant's sidebar. Empty for none")
	viewFrom := fs.String("viewing-from", envOr("AEOLUS_VIEWING_FROM", ""), "the addresses and prefixes the viewing listener answers, comma-separated (0464); it has no default")
	suggestTo := fs.String("suggest-to", envOr("AEOLUS_SUGGEST_TO", ""), "an http or https URL that suggestions made on the pages are sent on to, as JSON; empty or off keeps them on this manager (0323)")
	if err := fs.Parse(args); err != nil {
		return nil, nil, nil, err
	}
	if *keepDays < 1 {
		return nil, nil, nil, errors.New("-keep-state-days must be at least 1")
	}
	// The viewing listener asks nobody to sign in (0464): it is told
	// exactly who may call it, or the manager does not start.
	var viewers []netip.Prefix
	if *viewListen != "" {
		var err error
		if viewers, err = api.ParseViewingFrom(*viewFrom); err != nil {
			return nil, nil, nil, fmt.Errorf("-viewing-from: %w", err)
		}
	} else if *viewFrom != "" {
		return nil, nil, nil, errors.New("-viewing-from is set and -viewing is not")
	}
	if *keepConns < 1 {
		return nil, nil, nil, errors.New("-keep-connection-days must be at least 1")
	}
	if *keepTrends < 1 {
		return nil, nil, nil, errors.New("-keep-trend-days must be at least 1")
	}
	if *condsPath == "" {
		*condsPath = filepath.Join(filepath.Dir(*db), "conditions.db")
	}
	if *sessionsPath == "" {
		*sessionsPath = filepath.Join(filepath.Dir(*db), "sessions.db")
	}
	if *feedDir == "" {
		*feedDir = filepath.Join(filepath.Dir(*db), "feeds")
	}
	if *feedMB < 1 {
		return nil, nil, nil, errors.New("-feed-cache-mb must be at least 1")
	}
	if *kmodDir == "" {
		*kmodDir = filepath.Join(filepath.Dir(*db), "kmods")
	}

	sch, err := schema.V1()
	if err != nil {
		return nil, nil, nil, err
	}
	box, err := secret.Load(*keyPath)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("secret key: %w", err)
	}
	local := ""
	if *mdnsName != "off" {
		if local = mdns.Local(*mdnsName); local == "" {
			return nil, nil, nil, fmt.Errorf("-mdns: %q is not one name, of letters, digits and hyphens", *mdnsName)
		}
	}
	// A certificate made now names the manager as it is found by multicast
	// DNS too (0151); one made before does not, and an AP that finds the
	// manager so joins it by its address.
	certHosts := splitList(*hosts)
	if local != "" {
		certHosts = append(certHosts, local)
	}
	// The address APs are told to use (0455), which a certificate made now
	// names too.
	advHost, advHostPort, err := api.ParseAdvertise(*advertise)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("-advertise: %w", err)
	}
	if advHost != "" {
		certHosts = append(certHosts, advHost)
	}
	// A switch to the next certificate that was cut short is finished
	// before anything reads the files (0375).
	if err := managercert.Finish(*certPath, *tlsKeyPath); err != nil {
		return nil, nil, nil, err
	}
	if err := ensureCert(*certPath, *tlsKeyPath, certHosts, time.Now()); err != nil {
		return nil, nil, nil, err
	}
	// The certificate, and the one after it where it is being renewed
	// (0375); a switch cut short is finished here.
	certs, err := managercert.Open(*certPath, *tlsKeyPath)
	if err != nil {
		return nil, nil, nil, err
	}
	cert := certs.Current().TLS
	// What a person checks when joining an AP by hand (0083).
	slog.Info("TLS certificate", "path", *certPath, "sha256", fingerprint(cert.Certificate[0]))
	switch {
	case advHost == "":
	case certs.Current().Covers(advHost):
		slog.Info("APs are told to reach the manager at its advertised address", "url", "https://"+advHostPort)
	default:
		slog.Warn("the advertised address is not in the certificate served, so APs are given the one they fetch the installer at until it is: renew the certificate (Org Settings, Certificate), and serve the next one once every AP holds it",
			"advertise", advHostPort, "names", strings.Join(certs.Current().Names(), ","))
	}
	log, err := changelog.Open(*db, changelog.Options{Check: api.Check(sch)})
	if err != nil {
		return nil, nil, nil, err
	}
	if log.Snapshot() == nil {
		log.Close()
		return nil, nil, nil, errors.New("the change log holds no Org yet; run aeolus init first")
	}
	// Every Org has Landing Zone (0032, 0333); the manager adds it if it is
	// missing, in its own name (0036).
	if _, err := log.Commit(change.SystemActor, "built-in folders (0032)", change.Op{Kind: change.AddBuiltins, Builtins: change.BuiltinsNow}); err != nil && !errors.Is(err, change.ErrBuiltins) {
		log.Close()
		return nil, nil, nil, fmt.Errorf("adding built-in folders: %w", err)
	}
	// Each kind of AP adopted has a template (0085).
	api.NewKinds(log)
	conds, err := conditions.Open(*condsPath, nil)
	if err != nil {
		log.Close()
		return nil, nil, nil, fmt.Errorf("conditions: %w", err)
	}
	watch, err := dhcpwatch.Open(conds, nil)
	if err != nil {
		conds.Close()
		log.Close()
		return nil, nil, nil, fmt.Errorf("DHCP listeners: %w", err)
	}
	// Who is signed in, and every try at signing in (0176).
	signins, err := sessions.Open(*sessionsPath, nil)
	if err != nil {
		conds.Close()
		log.Close()
		return nil, nil, nil, fmt.Errorf("sessions: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	start := func() { listenDHCP(ctx, &wg, watch, *relayListen, *knockListen, cert) }
	closeAll := func() error {
		cancel()
		wg.Wait()
		return errors.Join(watch.Flush(), conds.Close(), signins.Close(), log.Close())
	}
	slog.Info("aeolus loaded", "seq", log.Seq(), "keep_state_days", *keepDays)
	// The captures people start (0148) are kept as files beside the databases.
	apiServer := api.New(log, sch, box, conds).WithWatch(watch).WithPcaps(filepath.Join(filepath.Dir(*db), "pcaps")).WithSessions(signins).WithVersion(version).WithUpdates(filepath.Join(filepath.Dir(*db), "update")).WithFiles(*db, *condsPath)
	// A site's own switch login moves to the Library's logins (0440).
	apiServer.MoveSwitchLogins()
	// A gateway of 0470 becomes a Gateway profile and its interfaces (0481).
	apiServer.MoveGateways()
	// How often APs that have not joined are looked for (0474).
	var findEvery time.Duration
	if *findAPs != "off" {
		if findEvery, err = time.ParseDuration(*findAPs); err != nil || findEvery < time.Minute {
			closeAll()
			return nil, nil, nil, fmt.Errorf("-find-aps %q: a time such as 5m, a minute at the least, or off", *findAPs)
		}
	}
	if _, err := apiServer.WithFindNetworks(*findNets); err != nil {
		closeAll()
		return nil, nil, nil, fmt.Errorf("-find-networks: %w", err)
	}
	// What people ask Aeolus to do is kept here, and sent on where this
	// says (0323).
	if _, err := apiServer.WithSuggestTo(*suggestTo); err != nil {
		closeAll()
		return nil, nil, nil, err
	}
	// The manager's own SSH key, which every AP lets in (0197), as files
	// beside the databases, for whoever runs the manager to reach an AP with.
	if dir, err := writeSSHKey(apiServer, filepath.Join(filepath.Dir(*db), "ssh")); err != nil {
		slog.Error("the manager's SSH key was not written", "err", err)
	} else {
		slog.Info("manager SSH key", "file", filepath.Join(dir, sshKeyFile))
	}
	// The manager's backups of itself (0374), beside the databases unless
	// told where: made as the Org says, looked at every ten minutes.
	if *backupDir != "off" {
		dir := *backupDir
		if dir == "" {
			dir = filepath.Join(filepath.Dir(*db), "backups")
		}
		slog.Info("backups", "dir", dir)
		apiServer = apiServer.WithBackups(api.Backups{Dir: dir, Key: *keyPath, Cert: *certPath, TLSKey: *tlsKeyPath})
	}
	apiServer = apiServer.WithCerts(certs).WithAdvertise(advHostPort).WithContainer(os.Getenv("AEOLUS_CONTAINER") != "")
	// The sysupgrade images the manager keeps for its APs (0361), beside
	// the databases.
	if *firmwareDir != "off" {
		dir := *firmwareDir
		if dir == "" {
			dir = filepath.Join(filepath.Dir(*db), "firmware")
		}
		if store, err := firmware.Open(dir); err != nil {
			slog.Error("firmware images: the manager keeps none", "err", err)
		} else {
			slog.Info("firmware images", "dir", dir)
			apiServer = apiServer.WithFirmware(store)
			// Where it may fetch them from, when an admin asks (0426).
			if sources, err := firmware.ParseSources(*firmwareSources); err != nil {
				return nil, nil, nil, err
			} else if len(sources) > 0 {
				slog.Info("firmware sources", "sources", *firmwareSources)
				apiServer = apiServer.WithFirmwareCatalog(firmware.NewCatalog(sources, nil, "aeolus-firmware"))
			}
		}
	}
	// The agent this build carries, kept with the releases before it, for
	// the APs to update themselves from (0079).
	if *agentDir != "off" {
		dir := *agentDir
		if dir == "" {
			dir = filepath.Join(filepath.Dir(*db), "agent")
		}
		store, own, err := keepAgent(dir, version, time.Now())
		if err != nil {
			slog.Error("agent bundles: APs won't update themselves", "err", err)
		} else {
			slog.Info("agent bundle", "release", own.Version, "hash", own.Hash, "dir", dir)
			apiServer = apiServer.WithAgents(store, own)
			// The same agent, for an AP installing from the manager (0083).
			if in, err := installKit(*certPath, version); err != nil {
				slog.Error("the installer: /install hands out nothing", "err", err)
			} else {
				apiServer = apiServer.WithInstall(in)
			}
		}
	}
	// Alerts go where the folders say, looked at every minute (0101).
	startListeners := start
	start = func() {
		startListeners()
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.Notify(ctx, time.Minute)
		}()
		// The APs whose folders name firmware releases are flashed in
		// turn, looked at every minute (0367).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.Rollouts(ctx, time.Minute)
		}()
		// Its certificate is renewed before it ends, looked at every hour
		// (0375).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.Certificates(ctx, time.Hour)
		}()
		// Its backups of itself are made as they fall due (0374).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.Backups(ctx, 10*time.Minute)
		}()
		// APs that have not joined are looked for (0474).
		if findEvery > 0 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				apiServer.FindAPs(ctx, findEvery)
			}()
		}
		// The switches' ports are read every minute (0357).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.WatchSwitches(ctx, time.Minute)
		}()
		// APs with no DNS to ask find the manager as aeolus.local (0151).
		if local != "" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				serveMDNS(ctx, local, 10*time.Second)
			}()
		}
		// What is older than it is kept for is forgotten, every hour.
		wg.Add(1)
		go func() {
			defer wg.Done()
			day := 24 * time.Hour
			apiServer.Forget(ctx, time.Hour, api.Kept{
				States: time.Duration(*keepDays) * day, Connections: time.Duration(*keepConns) * day, Trends: time.Duration(*keepTrends) * day,
			})
		}()
		// The client tests the folders want on a schedule (0123).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.Assure(ctx, time.Minute)
		}()
		// The manager's own releases: a look once a day, and an update in
		// the Org's window where it says so (0183).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.Updates(ctx, 5*time.Minute)
		}()
		// The advisor: a review by Claude where the Org says so (0205).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.Advise(ctx, 10*time.Minute)
		}()
		// Changes that end themselves, ended at their until (0345).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.EndChanges(ctx, 30*time.Second)
		}()
		// Suggestions made on the pages, sent on where they go (0323).
		wg.Add(1)
		go func() {
			defer wg.Done()
			apiServer.Suggest(ctx, time.Minute)
		}()
	}
	apiHandler := apiServer.Handler()
	// The advisor reads what an MCP client reads, as its own account, in
	// this process (0205), held to the folder whose advisor it is (0212):
	// the API hands it h so.
	apiServer.WithAdvisor(func(h http.Handler) *mcp.Server {
		return mcpadapter.Server(h, version)
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpadapter.New(apiHandler, version))
	// APs fetch OpenWrt's packages through the manager (0069).
	if *feedDir != "off" {
		cache, err := feeds.New(*feedDir, feeds.Upstream, int64(*feedMB)<<20)
		if err != nil {
			closeAll()
			return nil, nil, nil, fmt.Errorf("feed cache: %w", err)
		}
		files, bytes := cache.Stats()
		slog.Info("feed cache", "dir", *feedDir, "files", files, "mb", bytes>>20, "max_mb", *feedMB)
		mux.Handle("/feeds/", cache)
		// OpenWrt's main snapshots, which an image built from main names
		// as its feeds, in a cache beside it (0230).
		snapDir := filepath.Clean(*feedDir) + "-snapshots"
		snaps, err := feeds.NewSnapshots(snapDir, feeds.SnapshotsUpstream, int64(*feedMB)<<20)
		if err != nil {
			closeAll()
			return nil, nil, nil, fmt.Errorf("snapshot feed cache: %w", err)
		}
		files, bytes = snaps.Stats()
		slog.Info("snapshot feed cache", "dir", snapDir, "files", files, "mb", bytes>>20, "max_mb", *feedMB)
		mux.Handle("/feeds/snapshots/", snaps)
	}
	// An image built with a kernel of its own takes its modules from its
	// build's feed, which the manager keeps (0171).
	if *kmodDir != "off" {
		modules, err := feeds.NewModules(*kmodDir)
		if err != nil {
			closeAll()
			return nil, nil, nil, fmt.Errorf("module feeds: %w", err)
		}
		bases, err := feeds.ParseFeedSources(*kmodSources)
		if err != nil {
			closeAll()
			return nil, nil, nil, err
		}
		modules.FetchFrom(bases)
		slog.Info("module feeds", "dir", *kmodDir, "kernels", modules.Kernels(), "sources", *kmodSources)
		mux.Handle("/feeds/kmods/", modules)
		apiServer.WithBuildFeeds(modules)
	}
	// The UI answers browsers at / and serves its files; the API gets the rest (0042).
	mux.Handle("/", ui.Handler(apiHandler))
	// The viewing listener (0464): the same pages and the API's reads,
	// over plain HTTP, for the callers it was told of and no other. It has
	// no /mcp and no feeds. Where it cannot listen, the manager serves
	// without it and says so.
	if *viewListen != "" {
		view := &http.Server{
			Handler:           apiServer.Viewing(ui.Viewing(apiHandler), viewers),
			BaseContext:       func(net.Listener) context.Context { return ctx },
			ConnContext:       api.WithConn,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		addr, startBefore := *viewListen, start
		start = func() {
			startBefore()
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				slog.Error("the viewing listener cannot start", "listen", addr, "err", err)
				return
			}
			slog.Info("viewing listener", "listen", addr, "from", *viewFrom)
			wg.Add(2)
			go func() {
				defer wg.Done()
				if err := view.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
					slog.Error("the viewing listener stopped", "err", err)
				}
			}()
			go func() {
				defer wg.Done()
				<-ctx.Done()
				end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				view.Shutdown(end)
			}()
		}
	}
	return &http.Server{
		Addr:              *listen,
		Handler:           mux,
		TLSConfig:         &tls.Config{GetCertificate: certs.Get, MinVersion: tls.VersionTLS12},
		ConnContext:       api.WithConn,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}, start, closeAll, nil
}

// listenDHCP starts the manager's DHCP listeners (0068), each unless its
// address is off, and the book's saving. A listener that cannot start is
// logged; the API serves without it.
func listenDHCP(ctx context.Context, wg *sync.WaitGroup, watch *dhcpwatch.Book, relay, knock string, cert tls.Certificate) {
	run := func(name string, f func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f(); err != nil {
				slog.Error(name+" stopped", "err", err)
			}
		}()
	}
	run("saving what the DHCP listeners hear", func() error { watch.Keep(ctx); return nil })
	if relay != "off" {
		if pc, err := net.ListenPacket("udp4", relay); err != nil {
			slog.Error("the relay listener cannot start", "listen", relay, "err", err)
		} else {
			slog.Info("listening for relays' copies of DHCP requests", "listen", relay)
			run("the relay listener", func() error { return dhcpwatch.ListenRelay(ctx, pc, watch) })
		}
	}
	if knock != "off" {
		if ln, err := net.Listen("tcp", knock); err != nil {
			slog.Error("the option 224 listener cannot start", "listen", knock, "err", err)
		} else {
			slog.Info("listening for OpenWiFi APs' knocks", "listen", knock)
			run("the option 224 listener", func() error { return dhcpwatch.ServeKnocks(ctx, ln, cert, watch) })
		}
	}
}

// envInt is the environment variable name as a number, or def.
func envInt(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return def
}

// envOr is the environment variable name, which serve.env can set, or def.
func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// defaultKeepDays reads AEOLUS_KEEP_STATE_DAYS, which serve.env can set
// (0039); 30 otherwise.
func defaultKeepDays() int {
	if n, err := strconv.Atoi(os.Getenv("AEOLUS_KEEP_STATE_DAYS")); err == nil {
		return n
	}
	return 30
}

// splitList is a comma-separated list's parts, trimmed, the empty ones left out.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// installKit is what the manager hands out at /install (0083): the
// installer, its own certificate, and LuCI's enrollment page.
func installKit(certPath, release string) (api.Install, error) {
	pem, err := os.ReadFile(certPath)
	if err != nil {
		return api.Install{}, err
	}
	luci, files, err := bundle.FromFSChecked(agent.LuCI, "luci", release, bundle.LuCIPathOK)
	if err != nil {
		return api.Install{}, err
	}
	return api.Install{Script: agent.WebInstall, CertPEM: pem, LuCI: luci, Files: files}, nil
}

// keepAgentReleases is how many releases' agents the manager keeps, for
// folders pinned to one (0079).
const keepAgentReleases = 10

// keepAgent makes the bundle of the agent this build carries, for its
// release, and keeps it in dir with the releases before it.
func keepAgent(dir, release string, now time.Time) (*bundle.Store, bundle.Bundle, error) {
	b, contents, err := bundle.FromFS(agent.Files, "files", release)
	if err != nil {
		return nil, bundle.Bundle{}, err
	}
	store, err := bundle.Open(dir, keepAgentReleases)
	if err != nil {
		return nil, bundle.Bundle{}, err
	}
	b, err = store.Put(b, contents, now)
	return store, b, err
}

// sshKeyFile is the manager's SSH key's file in its directory (0197).
const sshKeyFile = "manager_ed25519"

// writeSSHKey writes the manager's SSH key into dir, private and public, as
// OpenSSH has them, readable by the manager's user alone. They are written
// again only where they differ, as after a new secret key.
func writeSSHKey(a *api.Server, dir string) (string, error) {
	private, public, err := a.ManagerSSHFiles()
	if err != nil {
		return dir, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return dir, err
	}
	for _, f := range []struct {
		name string
		data []byte
		mode os.FileMode
	}{{sshKeyFile, private, 0o600}, {sshKeyFile + ".pub", public, 0o644}} {
		path := filepath.Join(dir, f.name)
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, f.data) {
			continue
		}
		if err := wholefile.Write(path, f.data, f.mode); err != nil {
			return dir, err
		}
	}
	return dir, nil
}

// serveMDNS answers multicast DNS as local (0151), and where it cannot
// start, tries again every so often until it does: a host just booted may
// not have its network up yet, and until it has, the group cannot be
// joined ("setsockopt: no such device" on 2026-10-31, after powermox's
// guests were started again). It says so once, and again when it starts.
func serveMDNS(ctx context.Context, local string, every time.Duration) {
	failed := false
	for {
		err := mdns.Serve(ctx, slog.Default(), local)
		if err == nil {
			slog.Info("answering multicast DNS", "name", local)
			return
		}
		if !failed {
			slog.Error("multicast DNS cannot start yet: APs will not find the manager as "+local+" until it does", "err", err, "again_every", every)
			failed = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
