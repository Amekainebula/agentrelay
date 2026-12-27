package controller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agentrelay/internal/protocol"
)

func TestInputSampleBoundaries(t *testing.T) {
	start := time.Unix(0, 0)
	item := DesktopInputItem{eventID: 17, configID: 2, enqueued: start, Key: &protocol.KeyboardInputReq{Text: "test-sensitive"}}
	written := start.Add(3500 * time.Microsecond)
	finished := written.Add(7500 * time.Microsecond)
	sample := inputSample(item, "key", written, finished, nil)
	if sample["queue_ms"] != 3.5 || sample["ack_ms"] != 7.5 || sample["config_id"] != uint64(2) {
		t.Fatal(sample)
	}
	encoded, err := json.Marshal(sample)
	if err != nil || strings.Contains(string(encoded), "test-sensitive") {
		t.Fatal("input content included")
	}
	failure := inputSample(item, "key", written, finished, context.DeadlineExceeded)
	if failure["ok"] != false || failure["ack_ms"] != nil || failure["queue_ms"] != 3.5 {
		t.Fatal(failure)
	}
	unsent := inputSample(item, "key", time.Time{}, finished, context.Canceled)
	if unsent["queue_ms"] != nil || unsent["ack_ms"] != nil {
		t.Fatal(unsent)
	}
}

func TestCoalescedPointerWatermark(t *testing.T) {
	q := NewDesktopInputQueue()
	defer q.Close()
	zero := 0
	for id := uint64(1); id <= 3; id++ {
		q.pushMove(protocol.MouseInputReq{Op: "move", X: &zero, Y: &zero}, id, 7)
	}
	last, ok := q.Pop()
	if !ok || last.eventID != 3 || last.configID != 7 || last.coalesced != 2 || last.enqueued.IsZero() {
		t.Fatal(last)
	}
	q.pushMove(protocol.MouseInputReq{Op: "move", X: &zero, Y: &zero}, 4, 7)
	q.PushEvent(DesktopInputItem{Mouse: &protocol.MouseInputReq{Op: "down", X: &zero, Y: &zero}, eventID: 5, configID: 7})
	last, ok = q.Pop()
	if !ok || last.eventID != 5 || last.coalesced != 1 {
		t.Fatal(last)
	}
}

func TestConfigTransition(t *testing.T) {
	for _, op := range []string{"down", "click", "up", "move", "scroll"} {
		item := DesktopInputItem{configID: 1, Mouse: &protocol.MouseInputReq{Op: op}}
		if obsoleteInput(item, 1) || obsoleteInput(item, 2) != (op != "up") {
			t.Fatal(op)
		}
	}
	for _, tc := range []struct {
		idle, delta    bool
		size           int
		first, ongoing bool
	}{
		{true, false, 0, true, false}, {false, true, 5, true, false}, {false, false, 0, true, true}, {false, false, 8, false, false},
	} {
		r := protocol.ScreenCaptureResp{Unchanged: tc.idle, Incremental: tc.delta}
		if missingFrameBase(r, tc.size, true) != tc.first || missingFrameBase(r, tc.size, false) != tc.ongoing {
			t.Fatal(tc)
		}
	}
}

func TestInputBarriersAndReservation(t *testing.T) {
	q := NewDesktopInputQueue()
	defer q.Close()
	for i, op := range []string{"move", "move", "down", "move", "move", "up", "move"} {
		x := i
		if !q.PushEvent(DesktopInputItem{Mouse: &protocol.MouseInputReq{Op: op, X: &x, Y: &x}}) {
			t.Fatal("unexpected rejection")
		}
	}
	for _, i := range []int{1, 2, 4, 5, 6} {
		item, ok := q.Pop()
		if !ok || *item.Mouse.X != i {
			t.Fatal("move crossed a button", i)
		}
	}
	key := func(op string) bool { return q.PushEvent(DesktopInputItem{Key: &protocol.KeyboardInputReq{Op: op}}) }
	for i := 0; i < 64; i++ {
		if !key("down") {
			t.Fatal(i)
		}
	}
	if key("down") {
		t.Fatal("overflow accepted")
	}
	for i := 0; i < 64; i++ {
		if !key("up") {
			t.Fatal("release dropped", i)
		}
	}
	q.interrupt()
	item, ok := q.Pop()
	if !ok || !item.reset {
		t.Fatal("interrupted queue replayed")
	}
}
