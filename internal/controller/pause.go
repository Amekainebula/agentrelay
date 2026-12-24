package controller

import (
	"context"
	"sync"
	"time"
)

type gateKey struct{}

// PauseGate stops scheduling new chunks, leaving in-flight writes intact.
type PauseGate struct {
	mu        sync.Mutex
	resume    chan struct{}
	resumedAt time.Time
}

func WithPauseGate(ctx context.Context, gate *PauseGate) context.Context {
	return context.WithValue(ctx, gateKey{}, gate)
}

func (g *PauseGate) SetPaused(paused bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if paused && g.resume == nil {
		g.resume = make(chan struct{})
	}
	if !paused && g.resume != nil {
		close(g.resume)
		g.resume = nil
		g.resumedAt = time.Now()
	}
}

func (g *PauseGate) wait(ctx context.Context) error {
	for g != nil {
		g.mu.Lock()
		ch := g.resume
		g.mu.Unlock()
		if ch == nil {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ch:
		}
	}
	return ctx.Err()
}

func (g *PauseGate) idleRemaining() time.Duration {
	if g == nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.resume != nil {
		return transferIdle
	}
	return transferIdle - time.Since(g.resumedAt)
}
