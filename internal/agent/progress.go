package agent

import (
	"context"
	"path/filepath"
	"time"
)

// TransferProgress is the local device's view of a single open file.
type TransferProgress struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Direction string `json:"dir"`
	Size      int64  `json:"size"`
	Bytes     int64  `json:"bytes"`
	Paused    bool   `json:"paused"`
}
type trackedTransfer struct {
	TransferProgress
	path   string
	last   time.Time
	resume chan struct{}
}

func (c *Client) beginProgress(id, path, dir string, size, offset int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active == nil {
		c.active = make(map[string]*trackedTransfer)
	}
	if old := c.active[id]; old != nil && old.Paused {
		close(old.resume)
	}
	c.active[id] = &trackedTransfer{TransferProgress: TransferProgress{ID: id, Name: filepath.Base(path), Direction: dir, Size: size, Bytes: offset}, path: path}
}

func (c *Client) advanceProgress(id string, offset int64) {
	c.mu.Lock()
	t := c.active[id]
	if t == nil || offset <= t.Bytes {
		c.mu.Unlock()
		return
	}
	t.Bytes = min(offset, t.Size)
	publish := time.Since(t.last) >= 400*time.Millisecond
	if publish {
		t.last = time.Now()
	}
	c.mu.Unlock()
	if publish {
		c.notify()
	}
}

func (c *Client) endProgress(id string) *trackedTransfer {
	c.mu.Lock()
	t := c.active[id]
	delete(c.active, id)
	if t != nil && t.Paused {
		close(t.resume)
	}
	c.mu.Unlock()
	if t != nil {
		c.notify()
	}
	return t
}

func (c *Client) clearProgressLocked() {
	for _, t := range c.active {
		if t.Paused {
			close(t.resume)
		}
	}
	c.active = nil
}

// The peer has an idle timeout. Release a local hold before it expires.
func (c *Client) pauseProgress(id string, pause bool) {
	c.mu.Lock()
	t := c.active[id]
	if t == nil || t.Paused == pause {
		c.mu.Unlock()
		return
	}
	t.Paused = pause
	if pause {
		t.resume = make(chan struct{})
		ch := t.resume
		time.AfterFunc(time.Minute, func() {
			c.mu.Lock()
			expired := c.active[id] == t && t.Paused && t.resume == ch
			if expired {
				t.Paused = false
				close(ch)
			}
			c.mu.Unlock()
			if expired {
				c.notify()
			}
		})
	} else {
		close(t.resume)
	}
	c.mu.Unlock()
	c.notify()
}

func (c *Client) waitProgress(ctx context.Context, id string) error {
	c.mu.Lock()
	t := c.active[id]
	var ch chan struct{}
	if t != nil && t.Paused {
		ch = t.resume
	}
	c.mu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		case <-ctx.Done():
		}
	}
	return ctx.Err()
}
