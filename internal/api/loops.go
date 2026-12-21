package api

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"
)

// nowAndEvery does do at once and then every interval, until ctx ends: the
// shape of each thing the manager does by itself as it runs.
//
// A pass that fails outright does not take the manager with it (0465): it
// is logged, with where it failed, and the next pass is made in its turn.
// What a person asks of the manager is answered so already, each request
// by itself; its own work was not, and the first pass is made as it
// starts, so one record a pass could not read kept the manager from
// starting at all.
func nowAndEvery(ctx context.Context, every time.Duration, do func()) {
	pass := func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("a pass of the manager's own work failed; the next is made in its turn", "failure", r, "at", string(debug.Stack()))
			}
		}()
		do()
	}
	pass()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			pass()
		}
	}
}
