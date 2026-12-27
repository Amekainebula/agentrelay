package controller

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"agentrelay/internal/protocol"
)

func TestInputReceiptIdentity(t *testing.T) {
	current := inputDelivery{streamID: 9, seq: 2}
	for _, ack := range []protocol.DesktopInputAck{
		{}, {StreamID: 8, Seq: 2}, {StreamID: 9, Seq: 1}, {StreamID: 9, Seq: 3},
	} {
		if current.matches(ack) {
			t.Fatalf("accepted stale or unrelated receipt %+v", ack)
		}
	}
	if !current.matches(protocol.DesktopInputAck{StreamID: 9, Seq: 2}) {
		t.Fatal("current receipt rejected")
	}
}

func TestInputWindowNegotiation(t *testing.T) {
	for _, tc := range []struct{ requested, limit, want int }{
		{0, 2, 1}, {2, 0, 1}, {2, 1, 1}, {1, 2, 1}, {3, 2, 1}, {2, 2, 2}, {2, 100, 2},
	} {
		if got := inputWindow(tc.requested, tc.limit); got != tc.want {
			t.Fatalf("%+v got %d", tc, got)
		}
	}
}

// Wait for all dispatcher goroutines to block using the Go test clock. Nothing
// is scheduled using sleeps, hardware events or an assumed network delay.
func TestInputWindowFrontier(t *testing.T) {
	for _, window := range []int{1, 2} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			q := NewDesktopInputQueue()
			var sent, confirmed, depth []int
			ack := []chan struct{}{nil, make(chan struct{}), make(chan struct{}), make(chan struct{})}
			d := inputDispatcher{
				begin: func(ctx context.Context, p *inputDelivery) (func() error, error) {
					i := int(p.item.eventID)
					p.streamID = 5
					p.window = window
					sent = append(sent, i)
					depth = append(depth, p.depth)
					return func() error {
						select {
						case <-ack[i]:
							return nil
						case <-ctx.Done():
							return ctx.Err()
						}
					}, nil
				},
				complete: func(r inputReceipt) { confirmed = append(confirmed, int(r.p.item.eventID)) },
			}
			for i := 1; i <= 3; i++ {
				q.PushEvent(DesktopInputItem{eventID: uint64(i), Key: &protocol.KeyboardInputReq{Op: "press"}})
			}
			go func() { _ = d.run(ctx, q) }()
			synctest.Wait()
			if len(sent) != window {
				t.Fatal("initial", sent)
			}
			if window == 2 {
				close(ack[2])
				synctest.Wait()
				if len(sent) != 2 || len(confirmed) != 0 {
					t.Fatalf("crossed gap sent=%v confirmed=%v", sent, confirmed)
				}
			}
			close(ack[1])
			synctest.Wait()
			if window == 1 {
				if len(sent) != 2 || len(confirmed) != 1 {
					t.Fatal("serial order", sent, confirmed)
				}
				close(ack[2])
				synctest.Wait()
			}
			if !reflect.DeepEqual(sent, []int{1, 2, 3}) || !reflect.DeepEqual(confirmed, []int{1, 2}) {
				t.Fatal(sent, confirmed)
			}
			close(ack[3])
			synctest.Wait()
			if !reflect.DeepEqual(sent, confirmed) || !reflect.DeepEqual(depth, []int{1, window, 1}) {
				t.Fatal(sent, confirmed, depth)
			}
			q.Close()
		})
	}
}

func TestInputWindowAmbiguousTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := NewDesktopInputQueue()
		var starts, failures int
		d := inputDispatcher{
			begin: func(ctx context.Context, p *inputDelivery) (func() error, error) {
				p.window = 2
				p.streamID = 8
				starts++
				return func() error { <-ctx.Done(); return ctx.Err() }, nil
			},
			complete: func(r inputReceipt) {
				if r.err != nil {
					failures++
				}
			},
		}
		for i := 0; i < 3; i++ {
			q.PushEvent(DesktopInputItem{Key: &protocol.KeyboardInputReq{Op: "press"}})
		}
		start := time.Now()
		err := d.run(context.Background(), q)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 4*time.Second || starts != 2 || failures != 1 {
			t.Fatal(err, starts, failures)
		}
	})
}

func TestInputWindowFocusBarrier(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		q := NewDesktopInputQueue()
		var events []int
		first := make(chan struct{})
		d := inputDispatcher{
			begin: func(ctx context.Context, p *inputDelivery) (func() error, error) {
				p.window = 2
				p.streamID = 7
				events = append(events, int(p.item.eventID))
				return func() error { <-first; return nil }, nil
			},
			complete: func(r inputReceipt) { events = append(events, -int(r.p.item.eventID)) },
			reset:    func() error { events = append(events, 0); return nil },
		}
		for i := 1; i <= 3; i++ {
			q.PushEvent(DesktopInputItem{eventID: uint64(i), Key: &protocol.KeyboardInputReq{Op: "press"}})
		}
		go func() { _ = d.run(ctx, q) }()
		synctest.Wait()
		q.interrupt()
		q.PushEvent(DesktopInputItem{eventID: 4, Key: &protocol.KeyboardInputReq{Op: "press"}})
		close(first)
		synctest.Wait()
		if !reflect.DeepEqual(events, []int{1, 2, -1, -2, 0, 4, -4}) {
			t.Fatal(events)
		}
		q.Close()
	})
}

func TestInputInterruptWhileOpening(t *testing.T) {
	q := NewDesktopInputQueue()
	q.PushEvent(DesktopInputItem{Key: &protocol.KeyboardInputReq{Op: "press"}})
	item, _ := q.Pop()
	q.interrupt()
	if q.current(item) {
		t.Fatal("sent obsolete first event")
	}
}
