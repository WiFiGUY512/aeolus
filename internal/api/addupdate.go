package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/firmware"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
	"github.com/WiFiGUY512/aeolus/internal/onboard"
)

// The firmware an AP is brought to before it joins (0474), so that it
// restarts once: the release its site names for its kind (0367, 0425), or,
// where the build it runs has no packages (0472), the newest its sources
// publish for its model (0426).

const noPackages = "its firmware is a build no packages are published for, so it cannot get what Aeolus needs"

// addedUpdate is an update an AP is to have first: an image kept, or one a
// source offers, to fetch.
type addedUpdate struct {
	release string
	sum     string
	offer   *firmware.Offer
}

// updateFor is the update an AP adopted into site is to have first, or nil
// where it needs none; an error where it cannot be adopted as it is and
// there is nothing to bring it to.
func (s *Server) updateFor(ctx context.Context, st *change.State, site hierarchy.NodeID, ap onboard.AP, packages string) (*addedUpdate, error) {
	runs := firmware.NameOf(ap.Release, ap.Revision, ap.Build)
	if site != "" && ap.Board != "" {
		if v, ok := st.ResolveKind(site, ap.Board, FirmwareReleasesPath, false); ok {
			images := s.images()
			for _, rel := range textList(v.Value) {
				img, ok := firmware.Fit(images, rel, ap.Board)
				if !ok {
					continue
				}
				if !firmware.Runs(rel, runs) {
					return &addedUpdate{release: img.Release(), sum: img.SHA256}, nil
				}
				break
			}
		}
	}
	if packages != packagesNone {
		return nil, nil
	}
	if s.firmware == nil || s.catalog == nil || !boardRE.MatchString(ap.Board) {
		return nil, errors.New(noPackages + ": update its OpenWrt to a published build first")
	}
	ctx, cancel := context.WithTimeout(ctx, catalogLimit)
	defer cancel()
	offers, errs := s.catalog.Offers(ctx, ap.Board, ap.Target)
	for _, o := range offers {
		// Another build of the port it runs, and not OpenWrt's own.
		if o.Build != "" && !o.Testing && !firmware.Runs(o.Release, runs) {
			return &addedUpdate{release: o.Release, sum: o.SHA256, offer: &o}, nil
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s, and what is published for its model could not be asked: %w", noPackages, errs[0])
	}
	return nil, errors.New(noPackages + ", and no other is published for its model")
}

// addUpdate brings the AP at t to u, fetching the image first where it is
// not kept, and returns what the AP says it is then.
func (s *Server) addUpdate(ctx context.Context, t *onboard.Target, u *addedUpdate, by string) (onboard.AP, error) {
	at := t.Addr // what the page knows it by, wherever it comes back
	var none onboard.AP
	if _, kept := s.firmware.Find(u.sum); !kept {
		if u.offer == nil {
			return none, fmt.Errorf("the image of %s is gone from the manager", u.release)
		}
		s.adds.say(at, "fetching "+u.release, "")
		fctx, cancel := context.WithTimeout(ctx, fetchLimit)
		defer cancel()
		if _, _, err := s.catalog.Fetch(fctx, *u.offer, s.firmware, by); err != nil {
			return none, fmt.Errorf("fetching %s from %s: %w", u.release, u.offer.Source, err)
		}
	}
	f, img, err := s.firmware.Open(u.sum)
	if err != nil {
		return none, fmt.Errorf("the image of %s: %w", u.release, err)
	}
	defer f.Close()
	slog.Info("updating an AP before it joins", "address", t.Addr, "release", u.release, "image", u.sum, "by", by)
	if err := onboard.Flash(ctx, t, onboard.Image{R: f, Size: img.Size, SHA256: img.SHA256, Release: u.release}, func(step, l string) { s.adds.say(at, step, l) }); err != nil {
		return none, err
	}
	ap, err := onboard.Look(ctx, *t)
	if err != nil {
		return none, fmt.Errorf("after the update: %w", err)
	}
	if runs := firmware.NameOf(ap.Release, ap.Revision, ap.Build); !firmware.Runs(u.release, runs) {
		return none, fmt.Errorf("the update did not take: it runs %s", runs)
	}
	if s.packagesFor(ctx, ap) == packagesNone {
		return none, errors.New(noPackages)
	}
	return ap, nil
}
