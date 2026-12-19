// Command demo makes the canned demo (0438): the web UI, as a folder of
// static files, answering from what a real manager answered of a made-up
// Org. It runs the manager in this process over a folder of its own, seeds
// it with two hotel buildings whose APs report as real ones do,
// asks every GET route of the API and keeps the answers, then writes the
// UI beside them with demo.js, which answers the page's calls from them.
//
//	go run ./cmd/demo -out site/demo
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

func main() {
	out := flag.String("out", filepath.Join("site", "demo"), "the folder to write the demo to")
	flag.Parse()
	// The manager's own log, but for what went wrong.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	c, err := build(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
	fmt.Printf("demo: %d routes, %d recorded, %d skipped, %d with nothing to keep; written to %s\n",
		c.Routes, len(c.Kept), len(c.Skipped), len(c.Empty), *out)
}

// The recorder runs from the source checkout. Package tests run in cmd/demo.
func checkoutPath(name string) string {
	if _, err := os.Stat("go.mod"); err == nil {
		return name
	}
	return filepath.Join("..", "..", name)
}

// build makes the demo in a new directory, and says what
// became of each route.
func build(out string) (coverage, error) {
	dir, err := os.MkdirTemp("", "aeolus-demo-")
	if err != nil {
		return coverage{}, err
	}
	defer os.RemoveAll(dir)
	m, err := openManager(dir, orgNode, orgName, account, demoVersion)
	if err != nil {
		return coverage{}, err
	}
	defer m.close()
	if err := seed(m); err != nil {
		return coverage{}, fmt.Errorf("seeding: %w", err)
	}
	r := newRecorder(m)
	c, err := r.recordAll(getRoutes(m.routes))
	if err != nil {
		return c, err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return c, err
	}
	if err := os.Mkdir(out, 0o755); err != nil {
		return c, err
	}
	if err := r.write(filepath.Join(out, "demo-data"), time.Now().UnixMilli(), c); err != nil {
		return c, err
	}
	return c, writeSite(out)
}
