# 0438. A static demo of the Wi-Fi manager

Accepted on 2026-12-13 for the recorder and on 2026-12-18 for the landing page, quick start and guided demo. Builds on 0042, 0316, 0326, 0437 and 0439.

## What visitors can try

[The landing page](https://wifiguy512.github.io/aeolus/) introduces Aeolus with an illustrated hotel and examples for both multi-site operators and homelabs. The [quick start](https://wifiguy512.github.io/aeolus/guide.html) takes one spare AP through adoption, a test network, verification and handoff. The [guided demo](https://wifiguy512.github.io/aeolus/tour.html) follows a failed connection at the fictional Tideway Hotel through the client history, profile scope and change log. Visitors can also explore on their own.

## How it works

- `cmd/demo` creates a temporary manager in its own process, with an empty database and invented reports for two buildings, five APs and 24 clients. The data uses documentation addresses and made-up device identifiers. No live AP or manager is involved.
- The recorder reads GET route declarations in `internal/api/api.go`, fills path parameters from API answers and compares responses to identify relevant query parameters. It records the four Org summaries and failed connections explicitly. External services, streams and file downloads are outside the recording.
- The command copies the manager UI, rewrites asset paths for a subdirectory and adds `demo.js`. The script matches requests to recorded JSON and shifts observation times together to keep their relative ages. The demo needs no login. Edits never reach a manager. Some filters and time spans use the closest recorded view. Live actions are unavailable.
- The tour frames the copy of the UI and opens read-only controls. Its instructions, links and highlights depend on the UI and the sample data. Check all six steps after a UI or data change. The screenshot in `site/hotel-overview.png` comes from the sample Overview.
- No new routes, data or assets are installed on a running manager or AP.

## Building a preview

From the root of a clean public source checkout, with Go and a POSIX shell, use a fresh directory outside the checkout. The recorder expects its output directory to be absent.

```sh
go test ./cmd/demo
out=$(mktemp -d)
cp site/*.html site/*.css site/*.js site/*.png "$out/"
cp internal/ui/static/mark*.svg "$out/"
go run ./cmd/demo -out "$out/demo"
touch "$out/.nojekyll"
python3 -m http.server 8080 --bind 127.0.0.1 --directory "$out"
```

Open `http://127.0.0.1:8080/`. Check both feature views, the five AP links, the guided tour and the printable checklist. With a tour step open, the embedded demo's `window.aeolusDemo.misses` lists unrecorded reads.

## Publishing

The site is served from the root of the public repository's `gh-pages` branch. Publish only the static output built with the public UI. Keep the repository's source, test databases, build caches and private history out of that branch. The recorder tests check the coverage of the recording and, where the publishing rules are present, the names and MACs it contains. Scan the final site with the publication checks from decision 0326.

The release process replaces the public source tree, including its README. Keep the landing page, quick start and demo links in the public README template as well. Publishing the site does not tag a release or update deployed software.
