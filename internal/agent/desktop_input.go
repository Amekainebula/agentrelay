package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"agentrelay/internal/desktop"
	"agentrelay/internal/protocol"
	"agentrelay/internal/wsutil"
)

// Only the connection reader enqueues jobs. The worker owns execution and held
// state. Revocation never waits behind a system input call or takes Client.mu.
type inputLane struct {
	mu            sync.Mutex
	epoch, active uint64
	wake          chan struct{}
	// Worker only. A new stream may not execute before cleanup finishes.
	owner, applied uint64
	held           []heldInput
	run            func(protocol.DesktopInput) error
	release        func(heldInput) error
}

type heldInput struct {
	button    string
	key       string
	modifiers []string
}

func (l *inputLane) generation() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.epoch
}

// A zero id is a connection-wide barrier (pause, unpair or permission change).
func (l *inputLane) invalidate(id uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id != 0 && id != l.active {
		return
	}
	l.epoch++
	l.active = 0
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *inputLane) valid(id uint64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return id != 0 && l.active == id
}

func (l *inputLane) cleanup() error {
	if l.owner == 0 || l.valid(l.owner) {
		return nil
	}
	var failed []heldInput
	var errs []error
	for i := len(l.held) - 1; i >= 0; i-- {
		h := l.held[i]
		if err := l.release(h); err != nil {
			failed = append(failed, h)
			errs = append(errs, err)
		}
	}
	l.held = failed
	if len(failed) == 0 {
		l.owner = 0
		l.applied = 0
	}
	return errors.Join(errs...)
}

func (l *inputLane) open(epoch, id uint64) (protocol.DesktopStream, error) {
	if err := l.cleanup(); err != nil {
		return protocol.DesktopStream{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if id == 0 || l.epoch != epoch || l.active != 0 || l.owner != 0 {
		return protocol.DesktopStream{}, errors.New("上一输入流尚未清理或授权已变更")
	}
	l.active = id
	l.owner = id
	return protocol.DesktopStream{StreamID: id, MaxWindow: 2}, nil
}

func inputIdentity(in protocol.DesktopInput) (string, heldInput) {
	if in.Mouse != nil {
		b := strings.ToLower(strings.TrimSpace(in.Mouse.Button))
		if b == "" {
			b = "left"
		}
		return strings.ToLower(strings.TrimSpace(in.Mouse.Op)), heldInput{button: b}
	}
	k := in.Key
	return strings.ToLower(strings.TrimSpace(k.Op)), heldInput{key: strings.ToLower(strings.TrimSpace(k.Key)), modifiers: k.Modifiers}
}

func (l *inputLane) execute(ctx context.Context, in protocol.DesktopInput, allowed func() error) (protocol.DesktopInputAck, error) {
	var ack protocol.DesktopInputAck
	if !l.valid(in.StreamID) || l.owner != in.StreamID {
		return ack, errors.New("输入流已失效")
	}
	fail := func(err error) (protocol.DesktopInputAck, error) {
		l.invalidate(in.StreamID)
		return ack, errors.Join(err, l.cleanup())
	}
	if in.Seq == 0 || in.Seq != l.applied+1 || (in.Mouse == nil) == (in.Key == nil) {
		return fail(errors.New("输入序号不连续或事件格式无效"))
	}
	op, h := inputIdentity(in)
	index := -1
	if op == "down" || op == "up" {
		for i, prev := range l.held {
			if h.button == prev.button && h.key == prev.key {
				index = i
				break
			}
		}
		if op == "down" && index < 0 && len(l.held) >= 64 {
			return fail(errors.New("同时按下的键过多"))
		}
	}
	if err := allowed(); err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if !l.valid(in.StreamID) {
		return fail(errors.New("输入已取消"))
	}
	// A late release after focus loss must not lift a key owned by someone else.
	if op != "up" || index >= 0 {
		if err := l.run(in); err != nil {
			return fail(err)
		}
		if op == "down" && index < 0 {
			l.held = append(l.held, h)
		}
		if op == "up" {
			l.held = append(l.held[:index], l.held[index+1:]...)
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if !l.valid(in.StreamID) {
		return fail(errors.New("输入执行时已中断"))
	}
	l.applied = in.Seq
	return protocol.DesktopInputAck{StreamID: in.StreamID, Seq: in.Seq}, nil
}

func (c *Client) applyStreamInput(in protocol.DesktopInput) error {
	if in.Mouse != nil {
		_, err := desktop.MouseAction(c.buildMouseOpts(*in.Mouse))
		return err
	}
	k := in.Key
	_, err := desktop.KeyboardAction(desktop.KeyboardOptions{Op: k.Op, Key: k.Key, Text: k.Text, Modifiers: k.Modifiers})
	return err
}

func releaseHeld(h heldInput) error {
	if h.button != "" {
		return desktop.CancelMouseHold(h.button)
	}
	_, err := desktop.KeyboardAction(desktop.KeyboardOptions{Op: "up", Key: h.key, Modifiers: h.modifiers})
	return err
}

func (c *Client) startInputWorker() (chan<- func(), func()) {
	l := &c.inputs
	jobs := make(chan func(), 8)
	stopped := make(chan struct{})
	l.mu.Lock()
	l.wake = make(chan struct{}, 1)
	l.mu.Unlock()
	l.run = c.applyStreamInput
	l.release = releaseHeld
	go func() {
		defer close(stopped)
		for {
			select {
			case job, ok := <-jobs:
				if !ok {
					if err := l.cleanup(); err != nil {
						c.logf("输入清理失败: %v", err)
					}
					return
				}
				job()
			case <-l.wake:
				if err := l.cleanup(); err != nil {
					c.logf("输入清理失败: %v", err)
				}
			}
		}
	}()
	return jobs, func() { l.invalidate(0); close(jobs); <-stopped }
}

func (c *Client) streamInputAllowed(conn *wsutil.Conn) error {
	c.mu.Lock()
	paired := conn != nil && c.conn == conn && c.paired != ""
	c.mu.Unlock()
	if !paired {
		return errors.New("输入会话已断开")
	}
	return c.checkDesktopInputAllowed()
}

// Prepare in wire order. A close immediately fences queued work, while its
// response waits for the worker to finish any active system call and cleanup.
func (c *Client) prepareStreamInput(ctx context.Context, conn *wsutil.Conn, msg protocol.Envelope) func() {
	var in protocol.DesktopInput
	parseErr := json.Unmarshal(msg.Payload, &in)
	l := &c.inputs
	epoch := l.generation()
	id := c.nextDesktopSeq()
	if msg.Action == protocol.ActionDesktopClose && parseErr == nil && in.StreamID != 0 {
		l.invalidate(in.StreamID)
	}
	return c.prepareTask(ctx, msg.ID, func() {
		if msg.Action == protocol.ActionDesktopOpen {
			l.invalidate(id)
		} else if in.StreamID != 0 {
			l.invalidate(in.StreamID)
		}
	}, func(task context.Context) {
		var reply any
		err := parseErr
		if err == nil {
			switch msg.Action {
			case protocol.ActionDesktopOpen:
				if err = c.streamInputAllowed(conn); err == nil {
					reply, err = l.open(epoch, id)
					if task.Err() != nil {
						l.invalidate(id)
						err = task.Err()
					}
				}
			case protocol.ActionDesktopInput:
				reply, err = l.execute(task, in, func() error {
					if err := c.streamInputAllowed(conn); err != nil {
						return err
					}
					c.showDesktopHUDSeq(id, "键鼠控制")
					return c.streamInputAllowed(conn)
				})
			case protocol.ActionDesktopClose:
				err = l.cleanup()
				reply = protocol.DesktopStream{StreamID: in.StreamID}
			}
		}
		if task.Err() != nil {
			return
		}
		env := protocol.Envelope{Type: protocol.TypeResp, ID: msg.ID, Action: msg.Action}
		if err != nil {
			env.Error = err.Error()
		} else {
			env.Payload, _ = protocol.MarshalPayload(reply)
		}
		if err := conn.WriteEnvelope(env); err != nil {
			l.invalidate(0)
			_ = conn.Close()
		}
	})
}
