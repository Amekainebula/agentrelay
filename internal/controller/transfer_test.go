package controller

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestProgressTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		p := &checkpoint{}
		start := time.Now()
		err := c.chunks(t.Context(), p, 40, 1, false, nil, func(ctx context.Context, _ int64, _ int) error {
			time.Sleep(time.Minute)
			return ctx.Err()
		})
		if err != nil || p.offset != 40 || time.Since(start) != 40*time.Minute {
			t.Fatal(p.offset, err)
		}
		err = c.chunks(t.Context(), &checkpoint{}, 1, 1, false, nil, func(ctx context.Context, _ int64, _ int) error {
			<-ctx.Done()
			return ctx.Err()
		})
		if !errors.Is(err, ErrIdle) {
			t.Fatalf("idle: %v", err)
		}
	})
}
func TestIncompleteDownload(t *testing.T) {
	for _, tc := range []struct {
		size            int64
		remote, initial string
	}{{1, "", ""}, {1, "b", "b"}, {0, "a", "a"}, {1, "a", "b"}} {
		if verifyDownload(tc.size, 1, "a", tc.remote, tc.initial) == nil {
			t.Fatal(tc)
		}
	}
}
