package controller

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPauseGateChunksAndCancellation(t *testing.T) {
	for _, abort := range []bool{false, true} {
		g := new(PauseGate)
		g.SetPaused(true)
		ctx, cancel := context.WithTimeout(WithPauseGate(t.Context(), g), 3*time.Second)
		started := make(chan struct{})
		ran := make(chan int64, 3)
		result := make(chan error, 1)
		go func() {
			result <- new(Client).chunks(ctx, new(checkpoint), 3, 1, false, func(offset, total int64) {
				if offset == 0 {
					close(started)
				}
			}, func(ctx context.Context, offset int64, n int) error { ran <- offset; return nil })
		}()
		<-started
		select {
		case <-ran:
			t.Fatal("chunk ran while paused")
		case <-time.After(20 * time.Millisecond):
		}
		if abort {
			cancel()
		} else {
			g.SetPaused(false)
		}
		err := <-result
		cancel()
		if abort {
			if !errors.Is(err, context.Canceled) || len(ran) > 0 {
				t.Fatalf("paused cancel: %v", err)
			}
		} else if err != nil || len(ran) != 3 {
			t.Fatalf("resume: %v, chunks %d", err, len(ran))
		}
	}
}
