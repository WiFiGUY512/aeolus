package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/WiFiGUY512/aeolus/internal/firmware"
	"github.com/WiFiGUY512/aeolus/internal/library"
)

// Images fetched by model (0426): what the manager's sources offer for a
// kind of AP, and the fetching of one, by an admin at the Org, as giving
// the manager an image by hand is.

// WithFirmwareCatalog gives the server the sources it may fetch images from.
func (s *Server) WithFirmwareCatalog(c *firmware.Catalog) *Server {
	s.catalog = c
	return s
}

const (
	// catalogLimit is how long the sources are asked for what they offer,
	// all told.
	catalogLimit = time.Minute
	// fetchLimit is how long an image may take to fetch.
	fetchLimit = 10 * time.Minute
)

var (
	// boardRE is a board as OpenWrt names one, as a kind's own fields take it.
	boardRE = regexp.MustCompile(`^[a-z0-9][a-z0-9,_+-]{0,63}$`)
	// fetchSumRE is an image's SHA-256, as an offer gives it.
	fetchSumRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// mayFetch says whether the caller may have the manager fetch images: an
// admin at the Org, where the manager keeps images and has a source.
func (s *Server) mayFetch(c call) error {
	if s.firmware == nil || s.catalog == nil {
		return &apiError{http.StatusNotFound, "this manager fetches no firmware images: it keeps none, or has no source (--firmware-sources)"}
	}
	if !administers(c) {
		return &apiError{http.StatusForbidden, "fetching a firmware image needs the administer right at the Org (0177)"}
	}
	return nil
}

// catalogOffer is an offer, and whether the manager keeps its image.
type catalogOffer struct {
	firmware.Offer
	Kept bool `json:"kept"`
}

// firmwareCatalog is what the manager's sources offer for a kind of AP:
// GET /v1/firmware/catalog?board=&target=, the target its APs run, as the
// kinds at a node say it. Each offer says whether its image is kept; each
// source that could not be asked, why.
func (s *Server) firmwareCatalog(w http.ResponseWriter, r *http.Request, c call) error {
	if err := s.mayFetch(c); err != nil {
		return err
	}
	board, target := library.Board(r.URL.Query().Get("board")), r.URL.Query().Get("target")
	if !boardRE.MatchString(board) {
		return badRequest("a board, as OpenWrt names one: arista,c-360")
	}
	ctx, cancel := context.WithTimeout(r.Context(), catalogLimit)
	defer cancel()
	offers, errs := s.catalog.Offers(ctx, board, target)
	out := make([]catalogOffer, 0, len(offers))
	for _, o := range offers {
		_, kept := s.firmware.Find(o.SHA256)
		out = append(out, catalogOffer{Offer: o, Kept: kept})
	}
	failed := make([]string, 0, len(errs))
	for _, err := range errs {
		failed = append(failed, err.Error())
	}
	writeJSON(w, http.StatusOK, map[string]any{"board": board, "target": target, "offers": out, "failed": failed})
	return nil
}

// firmwareFetch has the manager fetch an image its sources offer for a
// kind of AP and keep it: POST /v1/firmware/fetch {board, target, sha256}.
// It fetches only what a source offers, and keeps it only where it is the
// size and has the hash the source gives and is a sysupgrade image, as one
// given by hand is.
func (s *Server) firmwareFetch(w http.ResponseWriter, r *http.Request, c call) error {
	if err := s.mayFetch(c); err != nil {
		return err
	}
	var body struct {
		Board  string `json:"board"`
		Target string `json:"target"`
		SHA256 string `json:"sha256"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		return badRequest("give the board, the target and the image's sha256")
	}
	board := library.Board(body.Board)
	if !boardRE.MatchString(board) || !fetchSumRE.MatchString(body.SHA256) {
		return badRequest("give the board, as OpenWrt names one, and the image's sha256 as a source offers it")
	}
	if img, ok := s.firmware.Find(body.SHA256); ok {
		writeJSON(w, http.StatusOK, map[string]any{"image": img, "release": img.Release(), "kept": false})
		return nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), catalogLimit)
	o, ok := s.catalog.Find(ctx, board, body.Target, body.SHA256)
	cancel()
	if !ok {
		return badRequest("no source offers that image for %s now", board)
	}
	slowTransfer(w)
	ctx, cancel = context.WithTimeout(r.Context(), fetchLimit)
	defer cancel()
	img, kept, err := s.catalog.Fetch(ctx, o, s.firmware, string(c.actor))
	switch {
	case errors.Is(err, firmware.ErrNotAsSaid), errors.Is(err, firmware.ErrTooLarge):
		return &apiError{http.StatusBadGateway, err.Error()}
	case errors.Is(err, firmware.ErrNotImage):
		return &apiError{http.StatusBadGateway, "what " + o.Source + " gave is " + err.Error()}
	case err != nil:
		return &apiError{http.StatusBadGateway, "fetching from " + o.Source + ": " + err.Error()}
	}
	if kept {
		slog.Info("firmware image fetched", "release", img.Release(), "boards", img.Boards, "sha256", img.SHA256, "source", o.Source, "by", c.actor)
	}
	writeJSON(w, http.StatusOK, map[string]any{"image": img, "release": img.Release(), "kept": kept})
	return nil
}
