package agent

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"

	"agentrelay/internal/protocol"
)

func recordingLane(events *[]string) *inputLane {
	return &inputLane{
		run: func(in protocol.DesktopInput) error {
			op, h := inputIdentity(in)
			*events = append(*events, op+":"+h.key+h.button)
			return nil
		},
		release: func(h heldInput) error {
			*events = append(*events, "release:"+h.key+h.button)
			return nil
		},
	}
}

func keyInput(id, seq uint64, op, key string) protocol.DesktopInput {
	return protocol.DesktopInput{StreamID: id, Seq: seq, Key: &protocol.KeyboardInputReq{Op: op, Key: key}}
}

func permitInput() error { return nil }

func TestInputLaneLifecycle(t *testing.T) {
	for _, why := range []string{"gap", "duplicate", "pause", "denied", "cancel", "disconnect", "during_call", "close"} {
		t.Run(why, func(t *testing.T) {
			var events []string
			l := recordingLane(&events)
			if _, err := l.open(l.generation(), 1); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			for _, in := range []protocol.DesktopInput{
				keyInput(1, 1, "down", "Ctrl"), keyInput(1, 2, "down", "Shift"),
				{StreamID: 1, Seq: 3, Mouse: &protocol.MouseInputReq{Op: "down", Button: "left"}},
				keyInput(1, 4, "up", "Shift"),
			} {
				if ack, err := l.execute(ctx, in, permitInput); err != nil || ack.Seq != in.Seq {
					t.Fatal(ack, err)
				}
			}
			seq := uint64(5)
			check := permitInput
			switch why {
			case "gap":
				seq++
			case "duplicate":
				seq--
			case "cancel":
				cancel()
			case "denied":
				check = func() error { return errors.New("revoked") }
			case "pause", "disconnect":
				l.invalidate(0)
			case "close":
				l.invalidate(1)
			case "during_call":
				run := l.run
				l.run = func(i protocol.DesktopInput) error { l.invalidate(0); return run(i) }
			}
			if _, err := l.execute(ctx, keyInput(1, seq, "down", "a"), check); err == nil {
				t.Fatal("accepted invalid input")
			}
			if err := l.cleanup(); err != nil {
				t.Fatal(err)
			}
			expected := []string{"down:ctrl", "down:shift", "down:left", "up:shift"}
			if why == "during_call" {
				expected = append(expected, "down:a", "release:a")
			}
			expected = append(expected, "release:left", "release:ctrl")
			if !reflect.DeepEqual(expected, events) {
				t.Fatal(events)
			}
			if _, err := l.open(l.generation(), 2); err != nil {
				t.Fatal(err)
			}
			l.invalidate(1)
			if !l.valid(2) {
				t.Fatal("old stream closed successor")
			}
			if _, err := l.execute(context.Background(), keyInput(1, 5, "down", "a"), permitInput); err == nil {
				t.Fatal("old identity")
			}
			if len(events) != len(expected) {
				t.Fatal("replayed action")
			}
		})
	}
}

func TestInputCancellationRegisteredBeforeRun(t *testing.T) {
	c := &Client{cancels: make(map[string]*context.CancelFunc)}
	if _, err := c.inputs.open(0, 7); err != nil {
		t.Fatal(err)
	}
	raw, _ := protocol.MarshalPayload(keyInput(7, 1, "down", "Ctrl"))
	run := c.prepareStreamInput(context.Background(), nil, protocol.Envelope{Action: protocol.ActionDesktopInput, ID: "c", Payload: raw})
	c.cancelReq("c")
	run()
	if c.inputs.valid(7) || len(c.cancels) != 0 {
		t.Fatal("cancel did not close input and reap request")
	}
}

func TestInputPermissionRevokeAndResume(t *testing.T) {
	c, err := New(Config{ServerURL: "ws://127.0.0.1", RootDir: t.TempDir(), AllowDesktop: true})
	if err != nil {
		t.Fatal(err)
	}
	c.SetOutput(io.Discard)
	epoch := c.inputs.generation()
	if _, err := c.inputs.open(epoch, 1); err != nil {
		t.Fatal(err)
	}
	c.StopDesktopControl()
	c.ResumeDesktopControl()
	if _, err := c.inputs.open(epoch, 2); err == nil {
		t.Fatal("accepted old open")
	}
	if _, err := c.inputs.open(c.inputs.generation(), 3); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.installBaseLocked(protocol.DevicePermissions{AllowDesktop: true, DesktopViewOnly: true})
	c.mu.Unlock()
	if c.inputs.valid(3) {
		t.Fatal("view-only kept input")
	}
}

func TestReleaseFailureBlocksReplacement(t *testing.T) {
	var events []string
	l := recordingLane(&events)
	_, _ = l.open(0, 4)
	_, _ = l.execute(context.Background(), keyInput(4, 1, "down", "ctrl"), permitInput)
	l.release = func(heldInput) error { return errors.New("failed") }
	l.invalidate(4)
	if _, err := l.open(l.generation(), 5); err == nil {
		t.Fatal("took over held keys")
	}
}
