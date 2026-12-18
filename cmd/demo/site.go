package main

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/ui"
)

// web is the demo's own part of the page: demo.js, which answers the API's
// calls from the recording, and its style.
//
//go:embed web
var web embed.FS

// rewritten are the kinds of file whose /ui/ references are made relative,
// so the copy works under any path: the UI names its files from the root
// of the manager, the demo is served from wherever it is put.
var rewritten = map[string]bool{".html": true, ".js": true, ".css": true}

// relative makes a file's absolute /ui/ references relative to the page.
// Every one the UI has is the page's (a script, a stylesheet, a picture, a
// window it opens), never a module's import, so ./ is right for each.
func relative(b []byte) []byte {
	for _, q := range []string{"url(", `"`, `'`, "`"} {
		b = bytes.ReplaceAll(b, []byte(q+"/ui/"), []byte(q+"./"))
	}
	return b
}

// head is what each page of the copy gains: the demo's script, run before
// the UI's modules, and its style.
const head = `<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'">
` + "<link rel=\"stylesheet\" href=\"./demo.css\">\n<script src=\"./demo.js\"></script>\n</head>"

// writeSite copies the UI into dir as the manager serves it, its pages
// with the demo's script, and the demo's own files beside them.
func writeSite(dir string) error {
	files := os.DirFS(checkoutPath("internal/ui/static"))
	// The page as served: with the modulepreload links the manager adds.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Accept", "text/html")
	ui.Handler(http.NotFoundHandler()).ServeHTTP(rec, req)
	if rec.Code != 200 {
		return fmt.Errorf("the UI's page: %d", rec.Code)
	}
	served := map[string][]byte{"index.html": rec.Body.Bytes()}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasPrefix(path.Base(name), ".") {
			return nil
		}
		b, ok := served[name]
		if !ok {
			if b, err = fs.ReadFile(files, name); err != nil {
				return err
			}
		}
		if rewritten[path.Ext(name)] {
			b = relative(b)
		}
		if path.Ext(name) == ".html" {
			if !bytes.Contains(b, []byte("</head>")) {
				return fmt.Errorf("%s has no </head> for the demo's script", name)
			}
			b = bytes.Replace(b, []byte("</head>"), []byte(head), 1)
		}
		return writeFile(filepath.Join(dir, filepath.FromSlash(name)), b)
	})
	if err != nil {
		return err
	}
	return fs.WalkDir(web, "web", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := web.ReadFile(name)
		if err != nil {
			return err
		}
		return writeFile(filepath.Join(dir, filepath.FromSlash(name[len("web/"):])), b)
	})
}

func writeFile(name string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, b, 0o644)
}
