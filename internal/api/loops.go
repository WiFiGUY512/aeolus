package api

import (
	"context"
	"time"
)

// nowAndEvery does do at once and then every interval, until ctx ends: the
// shape of each thing the manager does by itself as it runs.
func nowAndEvery(ctx context.Context, every time.Duration, do func()) {
	do()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			do()
		}
	}
}
