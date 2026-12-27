package controller

import (
	"context"
	"errors"
	"sync"
	"time"

	"agentrelay/internal/protocol"
)

// DesktopInputQueue coalesces only adjacent moves in one coordinate space.
// Every discrete event is a barrier. Releases may use the reserved half.
type DesktopInputQueue struct {
	mu         sync.Mutex
	ready      chan struct{}
	events     []DesktopInputItem
	closed     bool
	generation uint64
}

func NewDesktopInputQueue() *DesktopInputQueue {
	return &DesktopInputQueue{ready: make(chan struct{}, 1)}
}

func (q *DesktopInputQueue) signal() {
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

func (q *DesktopInputQueue) PushMove(req protocol.MouseInputReq) bool {
	return q.pushMove(req, 0, 0)
}

func (q *DesktopInputQueue) pushMove(req protocol.MouseInputReq, id, config uint64) bool {
	return q.PushEvent(DesktopInputItem{Mouse: &req, eventID: id, configID: config})
}

func replacesMove(a, b DesktopInputItem) bool {
	x, y := a.Mouse, b.Mouse
	if x == nil || y == nil || x.Op != "move" || a.configID != b.configID || x.X == nil || x.Y == nil || y.X == nil || y.Y == nil ||
		x.DisplayID != y.DisplayID || x.RefWidth != y.RefWidth || x.RefHeight != y.RefHeight || x.CoordSpace != y.CoordSpace {
		return false
	}
	if y.Op == "move" {
		return true
	}
	return (y.Op == "down" || y.Op == "up" || y.Op == "click") && *x.X == *y.X && *x.Y == *y.Y
}

func (q *DesktopInputQueue) PushEvent(item DesktopInputItem) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return false
	}
	item.enqueued = time.Now()
	n := len(q.events)
	if n > 0 && replacesMove(q.events[n-1], item) {
		item.coalesced = q.events[n-1].coalesced + 1
		q.events[n-1] = item
		return true
	}
	if n >= 128 || (n >= 64 && !isReleaseInputItem(item)) {
		return false
	}
	q.events = append(q.events, item)
	q.signal()
	return true
}

// Only used with a negotiated stream. The receiver releases held inputs,
// so an old unsent down/up pair cannot leak into the next stream.
func (q *DesktopInputQueue) interrupt() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.generation++
	q.events = []DesktopInputItem{{reset: true}}
	q.signal()
}

func (q *DesktopInputQueue) current(item DesktopInputItem) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return !q.closed && q.generation == item.generation
}

func (q *DesktopInputQueue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
	q.events = nil
	q.signal()
}

func (q *DesktopInputQueue) take() (DesktopInputItem, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.events) == 0 {
		return DesktopInputItem{}, false
	}
	item := q.events[0]
	item.generation = q.generation
	q.events[0] = DesktopInputItem{}
	q.events = q.events[1:]
	if len(q.events) > 0 {
		q.signal()
	}
	return item, true
}

func (q *DesktopInputQueue) Pop() (DesktopInputItem, bool) {
	for range q.ready {
		if item, ok := q.take(); ok {
			return item, true
		}
		q.mu.Lock()
		closed := q.closed
		q.mu.Unlock()
		if closed {
			break
		}
	}
	return DesktopInputItem{}, false
}

type desktopSender struct {
	client *Client
	stream protocol.DesktopStream
	seq    uint64
}

func (s *desktopSender) open(ctx context.Context) error {
	var stream protocol.DesktopStream
	if err := s.client.Call(ctx, protocol.ActionDesktopOpen, struct{}{}, &stream); err != nil {
		return err
	}
	if stream.StreamID == 0 || stream.MaxWindow < 1 {
		return errors.New("无效的输入流响应")
	}
	s.stream = stream
	s.seq = 0
	return nil
}

func (s *desktopSender) close(ctx context.Context) error {
	if s.stream.StreamID == 0 {
		return nil
	}
	// Preserve the bound transport even if the local WebSocket is already gone.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	stream := s.stream
	s.stream = protocol.DesktopStream{}
	return s.client.Call(cleanup, protocol.ActionDesktopClose, stream, nil)
}

func inputWindow(requested, maximum int) int {
	if requested == 2 && maximum >= 2 {
		return 2
	}
	return 1
}

// The receiver, not goroutine scheduling, determines the input execution order.
// A receipt is valid only for this exact stream and request.
func (s *desktopSender) start(ctx context.Context, p *inputDelivery) (func() error, error) {
	var action string
	var payload, reply any
	var ack protocol.DesktopInputAck
	if s.stream.StreamID != 0 {
		s.seq++
		p.seq = s.seq
		p.streamID = s.stream.StreamID
		action = protocol.ActionDesktopInput
		payload = protocol.DesktopInput{StreamID: p.streamID, Seq: p.seq, Mouse: p.item.Mouse, Key: p.item.Key}
		reply = &ack
	} else if p.item.Mouse != nil {
		action, payload, reply = protocol.ActionMouseInput, p.item.Mouse, &protocol.MouseInputResp{}
	} else {
		action, payload, reply = protocol.ActionKeyboardInput, p.item.Key, &protocol.KeyboardInputResp{}
	}
	wait, err := s.client.beginBinary(ctx, action, payload, nil, reply)
	if err != nil {
		return nil, err
	}
	p.written = time.Now()
	return func() error {
		_, err := wait()
		if err == nil && p.streamID != 0 && !p.matches(ack) {
			return errors.New("输入回执与请求不匹配")
		}
		return err
	}, nil
}

type inputDelivery struct {
	item          DesktopInputItem
	kind          string
	written       time.Time
	seq, streamID uint64
	window        int
	depth         int
}

func (p *inputDelivery) matches(ack protocol.DesktopInputAck) bool {
	return ack.StreamID == p.streamID && ack.Seq == p.seq
}

type inputReceipt struct {
	p        *inputDelivery
	finished time.Time
	err      error
}

// Only the dispatcher mutates the frontier. Waiters can complete out of order,
// but a hole still occupies a slot and cannot advance the capture watermark.
type inputDispatcher struct {
	begin    func(context.Context, *inputDelivery) (func() error, error)
	complete func(inputReceipt)
	reset    func() error
}

func (d inputDispatcher) run(parent context.Context, q *DesktopInputQueue) error {
	ctx, stop := context.WithCancel(parent)
	var waits sync.WaitGroup
	defer func() { stop(); waits.Wait() }()
	done := make(chan inputReceipt, 2)
	var active []*inputDelivery
	received := make(map[*inputDelivery]inputReceipt)
	barrier := false
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if barrier && len(active) == 0 {
			if err := d.reset(); err != nil {
				return err
			}
			barrier = false
		}
		var ready <-chan struct{}
		if !barrier && (len(active) == 0 || len(active) < active[0].window) {
			ready = q.ready
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ready:
			item, ok := q.take()
			if !ok {
				q.mu.Lock()
				closed := q.closed
				q.mu.Unlock()
				if closed {
					return nil
				}
				continue
			}
			if item.reset {
				barrier = true
				continue
			}
			p := &inputDelivery{item: item, window: 1, depth: len(active) + 1}
			request, cancel := context.WithTimeout(ctx, 4*time.Second)
			wait, err := d.begin(request, p)
			if err != nil {
				cancel()
				d.complete(inputReceipt{p, time.Now(), err})
				return err
			}
			if wait == nil { // Superseded configuration.
				cancel()
				continue
			}
			active = append(active, p)
			waits.Add(1)
			go func() {
				defer waits.Done()
				defer cancel()
				err := wait()
				done <- inputReceipt{p, time.Now(), err}
			}()
		case receipt := <-done:
			if receipt.err != nil && receipt.p.streamID != 0 {
				d.complete(receipt)
				return receipt.err
			}
			received[receipt.p] = receipt
			for len(active) > 0 {
				first, ok := received[active[0]]
				if !ok {
					break
				}
				d.complete(first)
				delete(received, active[0])
				active = active[1:]
			}
		}
	}
}
