package api

import (
	"context"
	"testing"
	"time"
)

// A pass of the manager's own work that fails outright (0465) does not end
// the manager, nor the passes after it: the first is made as the manager
// starts, and one that could not be made kept it from starting at all.
func TestAPassThatFailsIsNotTheLast(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	passes := make(chan int, 8)
	n := 0
	done := make(chan struct{})
	go func() {
		defer close(done)
		nowAndEvery(ctx, 10*time.Millisecond, func() {
			n++
			passes <- n
			if n < 3 {
				panic("a pass that fails outright")
			}
		})
	}()
	for want := 1; want <= 4; want++ {
		select {
		case got := <-passes:
			if got != want {
				t.Fatalf("pass %d came as %d", want, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no pass %d: the passes ended with the one that failed", want)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it did not end when told to")
	}
}
