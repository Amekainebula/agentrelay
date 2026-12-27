package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"agentrelay/internal/protocol"
	"agentrelay/internal/wsutil"
)

func TestFrameBaselineStateMachine(t *testing.T) {
	var s frameBaselineState

	// 1. New generation requires complete non-empty image frame.
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 1, Unchanged: true}, 0, false); dec.action != frameDropMissingBase || !dec.requestKeyframe {
		t.Fatalf("new gen unchanged: %+v", dec)
	}
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 1, BaseFrameID: 0, Incremental: true}, 10, false); dec.action != frameDropMissingBase || !dec.requestKeyframe {
		t.Fatalf("new gen incremental: %+v", dec)
	}
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 85}, 0, false); dec.action != frameDropMissingBase || !dec.requestKeyframe {
		t.Fatalf("new gen zero-byte full: %+v", dec)
	}

	// Simulate write failure on first frame: do NOT call markDelivered -> baseline stays unset.
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 85}, 12, false); dec.action != frameDeliverOK || !dec.newGeneration {
		t.Fatalf("first valid full: %+v", dec)
	}
	if s.lastSentFrameID != 0 || s.lastDeliveredGen != 0 {
		t.Fatalf("evaluate must not mutate delivered baseline: %+v", s)
	}
	s.markDelivered(1, protocol.ScreenCaptureResp{FrameID: 85}, 12)
	if s.lastSentFrameID != 85 || s.lastDeliveredGen != 1 {
		t.Fatalf("expected baseline 85/gen1, got %+v", s)
	}

	// 2. Normal matching Unchanged passes without modifying baseline.
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 85, BaseFrameID: 85, Unchanged: true}, 0, false); dec.action != frameDeliverOK {
		t.Fatalf("matching unchanged: %+v", dec)
	}
	s.markDelivered(1, protocol.ScreenCaptureResp{FrameID: 85, BaseFrameID: 85, Unchanged: true}, 0)
	if s.lastSentFrameID != 85 {
		t.Fatalf("unchanged altered baseline: %+v", s)
	}

	// 3. Unseen Unchanged (86) while a sibling slot is queued: dropped, NO immediate keyframe,
	// baseline stays 85 so late continuable delta 86/85 succeeds without a keyframe!
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 86, BaseFrameID: 86, Unchanged: true}, 0, true); dec.action != frameDropUnseenUnchanged || dec.requestKeyframe {
		t.Fatalf("first unseen unchanged with sibling: %+v", dec)
	}
	if s.lastSentFrameID != 85 {
		t.Fatalf("unseen unchanged advanced baseline: %+v", s)
	}
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 86, BaseFrameID: 85, Incremental: true}, 5, false); dec.action != frameDeliverOK {
		t.Fatalf("late continuable delta rejected: %+v", dec)
	}
	s.markDelivered(1, protocol.ScreenCaptureResp{FrameID: 86, BaseFrameID: 85, Incremental: true}, 5)
	if s.lastSentFrameID != 86 {
		t.Fatalf("expected baseline 86, got %+v", s)
	}

	// 4. Stale frames & stale unchanged dropped silently.
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 85, Unchanged: true}, 0, false); dec.action != frameDropStale {
		t.Fatalf("stale unchanged: %+v", dec)
	}
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 85}, 8, false); dec.action != frameDropStale {
		t.Fatalf("stale full: %+v", dec)
	}

	// 5. True broken chain coalesces keyframe requests across consecutive broken deltas.
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 88, BaseFrameID: 87, Incremental: true}, 5, true); dec.action != frameDropBrokenChain || !dec.requestKeyframe {
		t.Fatalf("first broken delta must request keyframe: %+v", dec)
	}
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 89, BaseFrameID: 88, Incremental: true}, 5, false); dec.action != frameDropBrokenChain || dec.requestKeyframe {
		t.Fatalf("second broken delta must coalesce keyframe: %+v", dec)
	}
	// Full keyframe heals the chain and clears recoveryPending.
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 90}, 20, false); dec.action != frameDeliverOK {
		t.Fatalf("recovery keyframe rejected: %+v", dec)
	}
	s.markDelivered(1, protocol.ScreenCaptureResp{FrameID: 90}, 20)
	if s.lastSentFrameID != 90 || s.recoveryPending {
		t.Fatalf("expected healed state at 90, got %+v", s)
	}

	// 6. Unseen Unchanged with NO queued sibling (true loss) coalesces a single keyframe.
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 91, BaseFrameID: 91, Unchanged: true}, 0, false); dec.action != frameDropUnseenUnchanged || !dec.requestKeyframe {
		t.Fatalf("unseen unchanged without sibling must request keyframe: %+v", dec)
	}
	if dec := s.evaluate(1, protocol.ScreenCaptureResp{FrameID: 91, BaseFrameID: 91, Unchanged: true}, 0, false); dec.action != frameDropUnseenUnchanged || dec.requestKeyframe {
		t.Fatalf("repeated unseen unchanged must coalesce keyframe: %+v", dec)
	}

	// 7. Reconfig generation resets baseline cleanly; legacy peer (FrameID == 0) works cleanly.
	if dec := s.evaluate(2, protocol.ScreenCaptureResp{FrameID: 0}, 15, false); dec.action != frameDeliverOK || !dec.newGeneration {
		t.Fatalf("legacy full frame on gen 2: %+v", dec)
	}
	s.markDelivered(2, protocol.ScreenCaptureResp{FrameID: 0}, 15)
	if s.lastSentFrameID != 0 || s.lastDeliveredGen != 2 {
		t.Fatalf("expected legacy baseline 0/gen2, got %+v", s)
	}
	if dec := s.evaluate(2, protocol.ScreenCaptureResp{FrameID: 0, Unchanged: true}, 0, false); dec.action != frameDeliverOK {
		t.Fatalf("legacy unchanged rejected: %+v", dec)
	}
}

type streamFrameEv struct {
	Type        string `json:"type"`
	ConfigID    uint64 `json:"config_id"`
	FrameID     uint64 `json:"frame_id"`
	BaseFrameID uint64 `json:"base_frame_id"`
	Unchanged   bool   `json:"unchanged"`
	Incremental bool   `json:"incremental"`
	Bytes       int    `json:"bytes"`
}

func startMockStreamHarness(t *testing.T, peerHandler func(c *wsutil.Conn)) (*Client, *websocket.Conn, func()) {
	t.Helper()
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := websocket.Upgrader{}
		raw, err := u.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer raw.Close()
		peerHandler(wsutil.Wrap(raw, protocol.MaxFrameBytes))
	}))

	dial := func(s *httptest.Server) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(s.URL, "http"), nil)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	ctrl := New()
	ctrl.conn = wsutil.Wrap(dial(peer), protocol.MaxFrameBytes)
	ctrl.target.BinaryFrames = true
	done := make(chan struct{})
	go ctrl.readLoop(ctrl.conn, done)

	mgr := NewDesktopStreamManager(false)
	drained := make(chan struct{})
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(drained)
		mgr.ServeWS(w, r, ctrl)
	}))
	ws := dial(local)
	ws.SetReadDeadline(time.Now().Add(5 * time.Second))

	cleanup := func() {
		_ = ws.Close()
		<-drained
		local.Close()
		ctrl.Close()
		<-done
		peer.Close()
	}
	return ctrl, ws, cleanup
}

func readNextFrameMeta(t *testing.T, ws *websocket.Conn) (streamFrameEv, []byte) {
	t.Helper()
	for {
		var ev streamFrameEv
		if err := ws.ReadJSON(&ev); err != nil {
			t.Fatalf("read frame_meta: %v", err)
		}
		if ev.Type != "frame_meta" {
			continue
		}
		if ev.Unchanged {
			return ev, nil
		}
		mt, data, err := ws.ReadMessage()
		if err != nil || mt != websocket.BinaryMessage {
			t.Fatalf("read frame binary: mt=%d err=%v", mt, err)
		}
		return ev, data
	}
}

func TestDesktopStreamOrderedPipelineAndOutOfOrderResponses(t *testing.T) {
	// Peer processes requests in FIFO arrival order, but deliberately responds to
	// request #4 BEFORE request #3 over the wire, verifying both:
	//  (a) pipelineDepth=3 overlaps waits concurrently, and
	//  (b) ServeWS still delivers #3 (delta 86/85) ahead of #4 (unchanged 86) with
	//      zero unseen Unchanged notifications and zero spurious keyframes.
	var keyframeReqs atomic.Int32
	_, ws, cleanup := startMockStreamHarness(t, func(c *wsutil.Conn) {
		var n int
		var fid uint64 = 85
		var held3 *protocol.Envelope
		var mu sync.Mutex
		for {
			var req protocol.Envelope
			if c.ReadEnvelope(&req) != nil {
				return
			}
			resp := protocol.Envelope{Type: protocol.TypeResp, ID: req.ID, Action: req.Action, Payload: json.RawMessage("{}")}
			if req.Action == protocol.ActionScreenCapture {
				var s protocol.ScreenCaptureReq
				if json.Unmarshal(req.Payload, &s) != nil {
					return
				}
				if s.ForceKeyframe {
					keyframeReqs.Add(1)
				}
				n++
				img := protocol.ScreenCaptureResp{ImageWidth: 1280, ImageHeight: 720, FrameID: fid}
				switch {
				case n == 1 || s.ForceKeyframe:
					if n > 1 {
						fid++
					}
					img.FrameID = fid
				case n == 3:
					img.BaseFrameID = fid
					fid++
					img.FrameID = fid
					img.Incremental = true
				default:
					img.BaseFrameID = fid
					img.Unchanged = true
				}
				if !img.Unchanged {
					resp.Binary = []byte{byte(img.FrameID)}
					img.Binary = true
					img.Bytes = 1
				}
				resp.Payload, _ = json.Marshal(img)
				if n == 3 {
					cp := resp
					mu.Lock()
					held3 = &cp
					mu.Unlock()
					continue
				}
				if c.WriteEnvelope(resp) != nil {
					return
				}
				if n == 4 {
					mu.Lock()
					h := held3
					held3 = nil
					mu.Unlock()
					if h != nil && c.WriteEnvelope(*h) != nil {
						return
					}
				}
				continue
			}
			if c.WriteEnvelope(resp) != nil {
				return
			}
		}
	})
	defer cleanup()

	if err := ws.WriteJSON(map[string]any{"type": "config", "config_id": 1, "fps": 60, "max_bitrate_kbps": 0}); err != nil {
		t.Fatal(err)
	}

	var drawn uint64
	gotDelta86 := false
	gotUnchanged86 := false
	for i := 0; i < 12; i++ {
		ev, data := readNextFrameMeta(t, ws)
		if ev.Unchanged {
			if ev.FrameID != drawn {
				t.Fatalf("unseen unchanged frame_id=%d while drawn=%d", ev.FrameID, drawn)
			}
			if ev.FrameID == 86 {
				gotUnchanged86 = true
				break
			}
			continue
		}
		if len(data) != 1 || uint64(data[0]) != ev.FrameID {
			t.Fatalf("mismatched payload %v for frame %d", data, ev.FrameID)
		}
		if drawn == 0 {
			if ev.FrameID != 85 || ev.Incremental {
				t.Fatalf("expected initial full 85, got %+v", ev)
			}
			drawn = ev.FrameID
		} else {
			if ev.FrameID != 86 || !ev.Incremental || ev.BaseFrameID != 85 {
				t.Fatalf("expected delta 86/85, got %+v", ev)
			}
			drawn = ev.FrameID
			gotDelta86 = true
		}
	}
	if !gotDelta86 || !gotUnchanged86 {
		t.Fatalf("expected delta 86 and unchanged 86, got delta=%v unchanged=%v", gotDelta86, gotUnchanged86)
	}
	if kf := keyframeReqs.Load(); kf != 1 {
		t.Fatalf("expected exactly 1 initial keyframe, got %d", kf)
	}
}

func TestDesktopStreamUnseenUnchangedFollowedByContinuableDelta(t *testing.T) {
	// Peer returns: #1 Full 85, #2 Unchanged 86 (unseen!), #3 Delta 86/85 (late continuable!), #4 Unchanged 86.
	// Verifies unseen Unchanged 86 is dropped, baseline remains 85, and Delta 86/85 is accepted cleanly!
	var keyframeReqs atomic.Int32
	_, ws, cleanup := startMockStreamHarness(t, func(c *wsutil.Conn) {
		var n int
		for {
			var req protocol.Envelope
			if c.ReadEnvelope(&req) != nil {
				return
			}
			resp := protocol.Envelope{Type: protocol.TypeResp, ID: req.ID, Action: req.Action, Payload: json.RawMessage("{}")}
			if req.Action == protocol.ActionScreenCapture {
				var s protocol.ScreenCaptureReq
				if json.Unmarshal(req.Payload, &s) != nil {
					return
				}
				if s.ForceKeyframe {
					keyframeReqs.Add(1)
				}
				n++
				var img protocol.ScreenCaptureResp
				img.ImageWidth, img.ImageHeight = 1280, 720
				switch n {
				case 1:
					img.FrameID = 85
				case 2:
					img.FrameID, img.BaseFrameID, img.Unchanged = 86, 86, true
				case 3:
					img.FrameID, img.BaseFrameID, img.Incremental = 86, 85, true
				default:
					img.FrameID, img.BaseFrameID, img.Unchanged = 86, 86, true
				}
				if !img.Unchanged {
					resp.Binary = []byte{byte(img.FrameID)}
					img.Binary = true
					img.Bytes = 1
				}
				resp.Payload, _ = json.Marshal(img)
			}
			if c.WriteEnvelope(resp) != nil {
				return
			}
		}
	})
	defer cleanup()

	if err := ws.WriteJSON(map[string]any{"type": "config", "config_id": 1, "fps": 60, "max_bitrate_kbps": 0}); err != nil {
		t.Fatal(err)
	}

	ev1, _ := readNextFrameMeta(t, ws)
	if ev1.FrameID != 85 || ev1.Unchanged || ev1.Incremental {
		t.Fatalf("expected full 85, got %+v", ev1)
	}
	ev2, _ := readNextFrameMeta(t, ws)
	if ev2.FrameID != 86 || ev2.Unchanged || !ev2.Incremental || ev2.BaseFrameID != 85 {
		t.Fatalf("expected continuable delta 86/85 (with unseen unchanged 86 suppressed), got %+v", ev2)
	}
	ev3, _ := readNextFrameMeta(t, ws)
	if !ev3.Unchanged || ev3.FrameID != 86 {
		t.Fatalf("expected matching unchanged 86 after delta, got %+v", ev3)
	}
}

func TestDesktopStreamTrueBrokenChainAndUnseenLossRecovery(t *testing.T) {
	t.Run("broken_delta_coalesces_keyframe", func(t *testing.T) {
		var recoveryKFs atomic.Int32
		_, ws, cleanup := startMockStreamHarness(t, func(c *wsutil.Conn) {
			var n int
			for {
				var req protocol.Envelope
				if c.ReadEnvelope(&req) != nil {
					return
				}
				resp := protocol.Envelope{Type: protocol.TypeResp, ID: req.ID, Action: req.Action, Payload: json.RawMessage("{}")}
				if req.Action == protocol.ActionScreenCapture {
					var s protocol.ScreenCaptureReq
					if json.Unmarshal(req.Payload, &s) != nil {
						return
					}
					n++
					img := protocol.ScreenCaptureResp{ImageWidth: 1280, ImageHeight: 720}
					if n == 1 {
						img.FrameID = 85
					} else if s.ForceKeyframe {
						recoveryKFs.Add(1)
						img.FrameID = 89
					} else if n == 2 {
						img.FrameID, img.BaseFrameID, img.Incremental = 87, 86, true
					} else {
						img.FrameID, img.BaseFrameID, img.Incremental = 88, 87, true
					}
					resp.Binary = []byte{byte(img.FrameID)}
					img.Binary = true
					img.Bytes = 1
					resp.Payload, _ = json.Marshal(img)
				}
				if c.WriteEnvelope(resp) != nil {
					return
				}
			}
		})
		defer cleanup()

		if err := ws.WriteJSON(map[string]any{"type": "config", "config_id": 1, "fps": 60, "max_bitrate_kbps": 0}); err != nil {
			t.Fatal(err)
		}
		ev1, _ := readNextFrameMeta(t, ws)
		if ev1.FrameID != 85 {
			t.Fatalf("expected 85, got %+v", ev1)
		}
		ev2, _ := readNextFrameMeta(t, ws)
		if ev2.FrameID != 89 || ev2.Incremental {
			t.Fatalf("expected recovery keyframe 89, got %+v", ev2)
		}
		if got := recoveryKFs.Load(); got != 1 {
			t.Fatalf("expected 1 coalesced recovery keyframe, got %d", got)
		}
	})

	t.Run("unseen_unchanged_true_loss_recovers", func(t *testing.T) {
		var recoveryKFs atomic.Int32
		_, ws, cleanup := startMockStreamHarness(t, func(c *wsutil.Conn) {
			var n int
			for {
				var req protocol.Envelope
				if c.ReadEnvelope(&req) != nil {
					return
				}
				resp := protocol.Envelope{Type: protocol.TypeResp, ID: req.ID, Action: req.Action, Payload: json.RawMessage("{}")}
				if req.Action == protocol.ActionScreenCapture {
					var s protocol.ScreenCaptureReq
					if json.Unmarshal(req.Payload, &s) != nil {
						return
					}
					n++
					img := protocol.ScreenCaptureResp{ImageWidth: 1280, ImageHeight: 720}
					if n == 1 {
						img.FrameID = 85
					} else if s.ForceKeyframe {
						recoveryKFs.Add(1)
						img.FrameID = 87
					} else {
						img.FrameID, img.BaseFrameID, img.Unchanged = 86, 86, true
					}
					if !img.Unchanged {
						resp.Binary = []byte{byte(img.FrameID)}
						img.Binary = true
						img.Bytes = 1
					}
					resp.Payload, _ = json.Marshal(img)
				}
				if c.WriteEnvelope(resp) != nil {
					return
				}
			}
		})
		defer cleanup()

		if err := ws.WriteJSON(map[string]any{"type": "config", "config_id": 1, "fps": 60, "max_bitrate_kbps": 0}); err != nil {
			t.Fatal(err)
		}
		ev1, _ := readNextFrameMeta(t, ws)
		if ev1.FrameID != 85 {
			t.Fatalf("expected 85, got %+v", ev1)
		}
		ev2, _ := readNextFrameMeta(t, ws)
		if ev2.Unchanged {
			t.Fatalf("must never forward unseen unchanged, got %+v", ev2)
		}
		if ev2.FrameID != 87 || ev2.Incremental {
			t.Fatalf("expected recovery full frame 87, got %+v", ev2)
		}
		if got := recoveryKFs.Load(); got != 1 {
			t.Fatalf("expected 1 coalesced recovery keyframe, got %d", got)
		}
	})
}

func TestDesktopStreamReconfigCancelWriteFailAndLegacyPeer(t *testing.T) {
	t.Run("legacy_peer_without_frame_ids", func(t *testing.T) {
		_, ws, cleanup := startMockStreamHarness(t, func(c *wsutil.Conn) {
			var n int
			for {
				var req protocol.Envelope
				if c.ReadEnvelope(&req) != nil {
					return
				}
				resp := protocol.Envelope{Type: protocol.TypeResp, ID: req.ID, Action: req.Action, Payload: json.RawMessage("{}")}
				if req.Action == protocol.ActionScreenCapture {
					n++
					img := protocol.ScreenCaptureResp{ImageWidth: 1280, ImageHeight: 720}
					if n >= 2 {
						img.Unchanged = true
					} else {
						resp.Binary = []byte{0x42}
						img.Binary = true
						img.Bytes = 1
					}
					resp.Payload, _ = json.Marshal(img)
				}
				if c.WriteEnvelope(resp) != nil {
					return
				}
			}
		})
		defer cleanup()

		if err := ws.WriteJSON(map[string]any{"type": "config", "config_id": 1, "fps": 30, "max_bitrate_kbps": 0}); err != nil {
			t.Fatal(err)
		}
		ev1, data1 := readNextFrameMeta(t, ws)
		if ev1.Unchanged || ev1.FrameID != 0 || len(data1) != 1 {
			t.Fatalf("legacy first full: %+v len=%d", ev1, len(data1))
		}
		ev2, _ := readNextFrameMeta(t, ws)
		if !ev2.Unchanged || ev2.FrameID != 0 {
			t.Fatalf("legacy unchanged: %+v", ev2)
		}
	})

	t.Run("reconfig_and_write_failure_clean_exit", func(t *testing.T) {
		var seenConfig2 atomic.Bool
		_, ws, cleanup := startMockStreamHarness(t, func(c *wsutil.Conn) {
			var fid uint64 = 10
			for {
				var req protocol.Envelope
				if c.ReadEnvelope(&req) != nil {
					return
				}
				resp := protocol.Envelope{Type: protocol.TypeResp, ID: req.ID, Action: req.Action, Payload: json.RawMessage("{}")}
				if req.Action == protocol.ActionScreenCapture {
					var s protocol.ScreenCaptureReq
					if json.Unmarshal(req.Payload, &s) != nil {
						return
					}
					fid++
					img := protocol.ScreenCaptureResp{ImageWidth: s.MaxWidth, ImageHeight: 540, FrameID: fid}
					if s.MaxWidth == 960 && s.ForceKeyframe {
						seenConfig2.Store(true)
					}
					resp.Binary = []byte{byte(fid)}
					img.Binary = true
					img.Bytes = 1
					resp.Payload, _ = json.Marshal(img)
					if c.WriteEnvelope(resp) != nil {
						return
					}
					if seenConfig2.Load() {
						// Drop peer connection to exercise write/read failure shutdown path.
						_ = c.Close()
						return
					}
					continue
				}
				if c.WriteEnvelope(resp) != nil {
					return
				}
			}
		})
		defer cleanup()

		if err := ws.WriteJSON(map[string]any{"type": "config", "config_id": 1, "max_width": 1280, "fps": 30, "max_bitrate_kbps": 0}); err != nil {
			t.Fatal(err)
		}
		ev1, _ := readNextFrameMeta(t, ws)
		if ev1.ConfigID != 1 {
			t.Fatalf("expected config 1 frame, got %+v", ev1)
		}
		if err := ws.WriteJSON(map[string]any{"type": "config", "config_id": 2, "max_width": 960, "fps": 30, "max_bitrate_kbps": 0}); err != nil {
			t.Fatal(err)
		}
		// Wait for config 2 full frame (any old config 1 frames must be filtered out once gen advances).
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			ev, _ := readNextFrameMeta(t, ws)
			if ev.ConfigID == 2 {
				if ev.Incremental || ev.Unchanged {
					t.Fatalf("new config must start with full frame, got %+v", ev)
				}
				break
			}
		}
	})
}
