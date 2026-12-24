package agent

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLocalProgressLifecycle(t *testing.T) {
	c := new(Client)
	c.beginProgress("id", "demo.zip", "recv", 20, 5)
	c.advanceProgress("id", 12)
	c.advanceProgress("id", 8)
	c.pauseProgress("id", true)
	if x := c.active["id"]; !x.Paused || x.Bytes != 12 || x.Size != 20 {
		t.Fatalf("bad progress: %+v", x)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := c.waitProgress(ctx, "id"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("did not wait or cancel")
	}
	c.pauseProgress("id", false)
	if err := c.waitProgress(t.Context(), "id"); err != nil {
		t.Fatal(err)
	}
	c.pauseProgress("id", true)
	c.endProgress("id")
	if len(c.active) != 0 {
		t.Fatal("completed transfer still active")
	}
	c.beginProgress("id", "demo.zip", "send", 20, 0)
	c.pauseProgress("id", true)
	c.mu.Lock()
	c.clearProgressLocked()
	c.mu.Unlock()
	if len(c.active) != 0 {
		t.Fatal("disconnect should clear active transfers")
	}
}
