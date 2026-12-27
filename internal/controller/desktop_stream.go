package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"agentrelay/internal/protocol"
)

// DesktopStreamConfig holds clamped parameters for an interactive desktop WebSocket stream.
type DesktopStreamConfig struct {
	DisplayID      int
	MaxWidth       int
	Quality        int
	FPS            int
	MaxBitrateKbps int // 0 = auto (unthrottled), otherwise 300..20000 kbps
	DrawCursor     bool
	AudioEnabled   bool
	MuteHost       bool
}

// DefaultDesktopStreamConfig returns balanced defaults for interactive desktop viewing.
func DefaultDesktopStreamConfig() DesktopStreamConfig {
	return DesktopStreamConfig{
		DisplayID:      0,
		MaxWidth:       1280,
		Quality:        70,
		FPS:            24,
		MaxBitrateKbps: 0,
		DrawCursor:     true,
	}
}

// An old client may never send a config. Keep the preview bounded without
// changing the defaults inherited by partial configs or explicit auto mode.
func captureConfig(cfg DesktopStreamConfig, configured bool) DesktopStreamConfig {
	if !configured {
		cfg.MaxWidth, cfg.Quality, cfg.FPS, cfg.MaxBitrateKbps = 640, 50, 8, 500
	}
	return cfg
}

// NormalizeDesktopStreamConfig clamps streaming parameters to safe ranges.
func NormalizeDesktopStreamConfig(cfg DesktopStreamConfig) DesktopStreamConfig {
	if cfg.MaxWidth < 480 {
		cfg.MaxWidth = 480
	} else if cfg.MaxWidth > 2560 {
		cfg.MaxWidth = 2560
	}
	if cfg.Quality < 35 {
		cfg.Quality = 35
	} else if cfg.Quality > 92 {
		cfg.Quality = 92
	}
	if cfg.FPS < 1 {
		cfg.FPS = 1
	} else if cfg.FPS > 60 {
		cfg.FPS = 60
	}
	if cfg.MaxBitrateKbps < 0 {
		cfg.MaxBitrateKbps = 0
	} else if cfg.MaxBitrateKbps > 0 && cfg.MaxBitrateKbps < 300 {
		cfg.MaxBitrateKbps = 300
	} else if cfg.MaxBitrateKbps > 20000 {
		cfg.MaxBitrateKbps = 20000
	}
	if cfg.DisplayID < -1 {
		cfg.DisplayID = 0
	}
	return cfg
}

type desktopClientMsg struct {
	InputWindow    *int     `json:"input_window,omitempty"`
	EventID        uint64   `json:"event_id,omitempty"`
	ConfigID       *uint64  `json:"config_id,omitempty"`
	SeparateCursor *bool    `json:"separate_cursor,omitempty"`
	Metrics        *bool    `json:"metrics,omitempty"`
	Type           string   `json:"type"` // config | mouse | key | refresh_screens | force_frame
	DisplayID      *int     `json:"display_id,omitempty"`
	MaxWidth       *int     `json:"max_width,omitempty"`
	Quality        *int     `json:"quality,omitempty"`
	FPS            *int     `json:"fps,omitempty"`
	MaxBitrateKbps *int     `json:"max_bitrate_kbps,omitempty"`
	DrawCursor     *bool    `json:"draw_cursor,omitempty"`
	AudioEnabled   *bool    `json:"audio_enabled,omitempty"`
	MuteHost       *bool    `json:"mute_host,omitempty"`
	Op             string   `json:"op,omitempty"`
	X              *int     `json:"x,omitempty"`
	Y              *int     `json:"y,omitempty"`
	ToX            int      `json:"to_x,omitempty"`
	ToY            int      `json:"to_y,omitempty"`
	Button         string   `json:"button,omitempty"`
	Clicks         int      `json:"clicks,omitempty"`
	DeltaX         int      `json:"dx,omitempty"`
	DeltaY         int      `json:"dy,omitempty"`
	RefWidth       int      `json:"ref_w,omitempty"`
	RefHeight      int      `json:"ref_h,omitempty"`
	Key            string   `json:"key,omitempty"`
	Modifiers      []string `json:"modifiers,omitempty"`
	Text           string   `json:"text,omitempty"`
}

// DesktopInputItem is one queued input event (either mouse or keyboard).
type DesktopInputItem struct {
	enqueued   time.Time
	eventID    uint64
	configID   uint64
	coalesced  int
	reset      bool
	generation uint64
	Mouse      *protocol.MouseInputReq
	Key        *protocol.KeyboardInputReq
}

func obsoleteInput(item DesktopInputItem, configID uint64) bool {
	return item.configID != configID && !isReleaseInputItem(item)
}

func missingFrameBase(r protocol.ScreenCaptureResp, size int, newConfig bool) bool {
	return (!r.Unchanged && size == 0) || (newConfig && (r.Unchanged || r.Incremental))
}

type frameDeliverAction uint8

const (
	frameDeliverOK frameDeliverAction = iota
	frameDropStale
	frameDropMissingBase
	frameDropBrokenChain
	frameDropUnseenUnchanged
)

type frameDeliverDecision struct {
	action          frameDeliverAction
	requestKeyframe bool
	newGeneration   bool
}

// frameBaselineState tracks the last successfully delivered image frame baseline
// per stream generation. Unchanged notifications never advance lastSentFrameID.
type frameBaselineState struct {
	lastDeliveredGen     uint64
	lastSentFrameID      uint64
	unseenUnchangedCount int
	recoveryPending      bool
}

func (s *frameBaselineState) onError() {
	s.recoveryPending = false
	s.unseenUnchangedCount = 0
}

func (s *frameBaselineState) evaluate(gen uint64, resp protocol.ScreenCaptureResp, dataLen int, hasQueuedSibling bool) frameDeliverDecision {
	newGen := gen != s.lastDeliveredGen
	if missingFrameBase(resp, dataLen, newGen) {
		return frameDeliverDecision{action: frameDropMissingBase, requestKeyframe: true, newGeneration: newGen}
	}
	if newGen {
		return frameDeliverDecision{action: frameDeliverOK, newGeneration: true}
	}
	if resp.Unchanged {
		// Legacy peers omit FrameID (0); pass through without touching baseline.
		if resp.FrameID == 0 {
			return frameDeliverDecision{action: frameDeliverOK}
		}
		if resp.FrameID == s.lastSentFrameID {
			return frameDeliverDecision{action: frameDeliverOK}
		}
		if resp.FrameID < s.lastSentFrameID {
			return frameDeliverDecision{action: frameDropStale}
		}
		// Unchanged references a newer image baseline that has not been drawn yet.
		// Never advance lastSentFrameID or forward it as drawn. If a sibling capture
		// is still queued behind it, wait before requesting recovery so a late
		// continuable incremental frame can heal without a full keyframe; otherwise
		// coalesce a single keyframe request.
		s.unseenUnchangedCount++
		reqKF := false
		if (!hasQueuedSibling || s.unseenUnchangedCount >= 2) && !s.recoveryPending {
			s.recoveryPending = true
			reqKF = true
		}
		return frameDeliverDecision{action: frameDropUnseenUnchanged, requestKeyframe: reqKF}
	}
	if resp.FrameID != 0 && resp.FrameID < s.lastSentFrameID {
		return frameDeliverDecision{action: frameDropStale}
	}
	if resp.Incremental && (resp.BaseFrameID == 0 || resp.BaseFrameID != s.lastSentFrameID) {
		reqKF := false
		if !s.recoveryPending {
			s.recoveryPending = true
			reqKF = true
		}
		return frameDeliverDecision{action: frameDropBrokenChain, requestKeyframe: reqKF}
	}
	return frameDeliverDecision{action: frameDeliverOK}
}

func (s *frameBaselineState) markDelivered(gen uint64, resp protocol.ScreenCaptureResp, dataLen int) {
	if gen != s.lastDeliveredGen {
		s.lastDeliveredGen = gen
		s.lastSentFrameID = 0
		s.unseenUnchangedCount = 0
		s.recoveryPending = false
	}
	if resp.Unchanged {
		s.unseenUnchangedCount = 0
		return
	}
	if dataLen > 0 {
		if resp.FrameID != 0 {
			s.lastSentFrameID = resp.FrameID
		}
		s.unseenUnchangedCount = 0
		s.recoveryPending = false
	}
}

func isReleaseInputItem(item DesktopInputItem) bool {
	if item.Mouse != nil && strings.EqualFold(strings.TrimSpace(item.Mouse.Op), "up") {
		return true
	}
	if item.Key != nil && strings.EqualFold(strings.TrimSpace(item.Key.Op), "up") {
		return true
	}
	return false
}

// ClassifyDesktopError maps a target desktop error string to a stable UI error code.
func ClassifyDesktopError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "已取消本次会话的画面获取"), strings.Contains(msg, "已暂停"):
		return "paused"
	case strings.Contains(msg, "未开启"), strings.Contains(msg, "不允许"), strings.Contains(msg, "只读"), strings.Contains(msg, "仅限文件"):
		return "denied"
	case strings.Contains(msg, "未连接"), strings.Contains(msg, "not connected"), strings.Contains(msg, "已断开"):
		return "disconnected"
	default:
		return "error"
	}
}

// Clients that configure after receiving screens get a short grace period.
// A control wake (e.g. force_frame) must not release the first capture.
func waitForVideoConfig(ctx context.Context, ready <-chan struct{}, grace time.Duration) bool {
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-ready:
	case <-timer.C: // Compatibility with clients that never send config.
	}
	return ctx.Err() == nil
}

// DesktopStreamManager tracks a single active interactive WebSocket stream over a controller Client.
type DesktopStreamManager struct {
	mu           sync.Mutex
	cancel       context.CancelFunc
	streamID     uint64
	done         chan struct{}
	allowNullOrg bool // true for Android WebView loaded from file:///android_asset/
}

// NewDesktopStreamManager creates a manager for interactive remote desktop streams.
func NewDesktopStreamManager(allowNullOrigin bool) *DesktopStreamManager {
	return &DesktopStreamManager{allowNullOrg: allowNullOrigin}
}

// Cancel stops any active desktop stream immediately.
func (m *DesktopStreamManager) Cancel() {
	m.mu.Lock()
	fn := m.cancel
	m.cancel = nil
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (m *DesktopStreamManager) checkOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	if m.allowNullOrg && (origin == "null" || strings.HasPrefix(origin, "file://")) {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// ServeWS upgrades an authenticated local HTTP request to a bidirectional remote desktop WebSocket.
func (m *DesktopStreamManager) ServeWS(w http.ResponseWriter, r *http.Request, ctrl *Client) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  8192,
		WriteBufferSize: 64 << 10,
		CheckOrigin:     m.checkOrigin,
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	// Bind to the peer selected before waiting for any previous local stream.
	if ctrl != nil {
		ctrl.mu.Lock()
		peerConn := ctrl.conn
		ctrl.mu.Unlock()
		if peerConn != nil {
			r = r.WithContext(context.WithValue(r.Context(), boundSession{}, peerConn))
		}
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	m.mu.Lock()
	prevCancel := m.cancel
	previous := m.done
	done := make(chan struct{})
	m.done = done
	m.streamID++
	myID := m.streamID
	m.cancel = cancel
	m.mu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	defer close(done)
	if previous != nil {
		<-previous
	}
	defer func() {
		m.mu.Lock()
		if m.streamID == myID {
			m.cancel = nil
		}
		m.mu.Unlock()
	}()

	var writeMu sync.Mutex
	sendJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteJSON(v)
	}
	sendFrame := func(meta any, data []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := conn.WriteJSON(meta); err != nil {
			return err
		}
		if len(data) > 0 {
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			return conn.WriteMessage(websocket.BinaryMessage, data)
		}
		return nil
	}
	sendError := func(code, msg string) {
		_ = sendJSON(map[string]any{
			"type":    "error",
			"code":    code,
			"message": msg,
		})
	}

	if ctrl == nil || ctx.Value(boundSession{}) == nil || !ctrl.Connected() {
		sendError("disconnected", "尚未连接到目标设备，请先配对连接。")
		return
	}

	if ctx.Err() != nil {
		return
	}
	var cfgMu sync.Mutex
	cfg := DefaultDesktopStreamConfig()
	var cfgGen uint64 = 1
	var configID uint64
	requestedWindow := 1
	var wantSeparate, hasCursor bool
	var metrics, canPing, ordered atomic.Bool
	firstVideoConfig := make(chan struct{})
	var configured bool // guarded by cfgMu
	inputReady := make(chan struct{})
	var negotiated sync.Once
	var lastPointer, lastClick atomic.Uint64
	needKeyframe := true
	resetErrNotice := false
	ctrlWakeCh := make(chan struct{}, 1)
	signalCtrlWake := func() {
		select {
		case ctrlWakeCh <- struct{}{}:
		default:
		}
	}
	inputWakeCh := make(chan struct{}, 1)
	signalInputWake := func() {
		select {
		case inputWakeCh <- struct{}{}:
		default:
		}
	}
	pacerWakeCh := make(chan struct{}, 1)
	signalPacerWake := func() {
		select {
		case pacerWakeCh <- struct{}{}:
		default:
		}
	}
	audioWakeCh := make(chan struct{}, 1)
	signalAudioWake := func() {
		select {
		case audioWakeCh <- struct{}{}:
		default:
		}
	}

	var lastRectMu sync.Mutex
	var lastCaptureRect *protocol.ScreenRect
	var pacer desktopBitratePacer
	pacer.reset(cfgGen, time.Now())

	fetchScreens := func() bool {
		sctx, scancel := context.WithTimeout(ctx, 8*time.Second)
		defer scancel()
		info, serr := ctrl.ListScreens(sctx)
		if serr != nil {
			sendError(ClassifyDesktopError(serr), serr.Error())
			return false
		}
		cfgMu.Lock()
		if supported := slices.Contains(info.DesktopCaps, protocol.DesktopCursorV1); supported != hasCursor {
			hasCursor = supported
			cfgGen++
			pacer.reset(cfgGen, time.Now())
			needKeyframe = true
		}
		canPing.Store(slices.Contains(info.DesktopCaps, protocol.DesktopTimingV1))
		if slices.Contains(info.DesktopCaps, protocol.DesktopInputFIFO) {
			ordered.Store(true)
		}
		negotiated.Do(func() { close(inputReady) })
		cfgMu.Unlock()
		_ = sendJSON(map[string]any{
			"type":         "screens",
			"desktop_caps": info.DesktopCaps,
			"displays":     info.Displays,
			"virtual_rect": info.VirtualRect,
		})
		return true
	}

	inQueue := NewDesktopInputQueue()
	defer inQueue.Close()

	stopClose := make(chan struct{})
	defer close(stopClose)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
			inQueue.Close()
		case <-stopClose:
		}
	}()

	var wg sync.WaitGroup
	// Never let a slow local diagnostics consumer block input or the next capture.
	samples := make(chan any, 64)
	wg.Add(2)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case sample := <-samples:
				if sendJSON(sample) != nil {
					cancel()
					return
				}
			}
		}
	}()
	go func() {
		defer wg.Done()
		runDesktopProbes(ctx, ctrl, func() bool { return metrics.Load() && canPing.Load() }, samples)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		select {
		case <-ctx.Done():
			return
		case <-inputReady:
		}
		sender := desktopSender{client: ctrl}
		defer sender.close(ctx)
		dispatch := inputDispatcher{
			reset: func() error { return sender.close(ctx) },
			begin: func(ictx context.Context, p *inputDelivery) (func() error, error) {
				item := p.item
				cfgMu.Lock()
				activeConfig := configID
				requested := requestedWindow
				cfgMu.Unlock()
				if obsoleteInput(item, activeConfig) {
					if metrics.Load() {
						emitSample(samples, map[string]any{"type": "input_cancelled"})
					}
					return nil, nil
				}
				kind := "key"
				if req := item.Mouse; req != nil {
					req.Stream = true
					lastRectMu.Lock()
					if item.configID != activeConfig {
						req.X, req.Y = nil, nil
						req.DisplayID = 0
					} else if req.CaptureRect == nil && lastCaptureRect != nil {
						cp := *lastCaptureRect
						req.CaptureRect = &cp
					}
					lastRectMu.Unlock()
					kind = "mouse"
					if req.Op == "move" {
						kind = "move"
					}
				} else {
					item.Key.Stream = true
				}
				p.kind = kind
				if ordered.Load() && sender.stream.StreamID == 0 {
					if err := sender.open(ictx); err != nil {
						return nil, err
					}
					emitSample(samples, map[string]any{"type": "input_state", "config_id": item.configID, "ordered": true, "input_window": inputWindow(requested, sender.stream.MaxWindow)})
				}
				// A focus or configuration change may have arrived while open was waiting.
				if !inQueue.current(item) {
					return nil, nil
				}
				p.window = inputWindow(requested, sender.stream.MaxWindow)
				return sender.start(ictx, p)
			},
			complete: func(r inputReceipt) {
				p := r.p
				item := p.item
				if metrics.Load() {
					sample := inputSample(item, p.kind, p.written, r.finished, r.err)
					sample["input_window"] = p.window
					sample["input_depth"] = p.depth
					sample["input_seq"] = p.seq
					sample["ordered"] = p.streamID != 0
					emitSample(samples, sample)
				}
				if r.err != nil {
					if p.streamID == 0 {
						code := ClassifyDesktopError(r.err)
						if code == "paused" || code == "denied" {
							sendError(code, r.err.Error())
						}
					}
					return
				}
				if req := item.Mouse; req != nil && req.X != nil && req.Y != nil {
					lastPointer.Store(item.eventID)
					if req.Op == "click" || req.Op == "down" {
						lastClick.Store(item.eventID)
					}
				}
				signalInputWake()
			},
		}
		if err := dispatch.run(ctx, inQueue); err != nil && ctx.Err() == nil {
			sendError(ClassifyDesktopError(err), err.Error())
			cancel()
		}
	}()

	type frameJobResult struct {
		pointer, click uint64
		gen            uint64
		reserved       float64
		reqMaxWidth    int
		cfgMaxWidth    int
		reqQuality     int
		reqWidthCause  string
		processed      chan struct{}
		idleRefresh    bool
		preview        bool
		resp           protocol.ScreenCaptureResp
		data           []byte
		elapsed        time.Duration
		err            error
	}
	type byteSample struct {
		at    time.Time
		bytes int
	}
	const pipelineDepth = 3
	inflight := make(chan chan frameJobResult, pipelineDepth)
	var inflightRPCs sync.WaitGroup
	var consecutiveUnchanged atomic.Int32
	var streamErrBackoff atomic.Bool
	var effQuality atomic.Int32
	effQuality.Store(int32(cfg.Quality))
	var effMaxWidth atomic.Int32
	effMaxWidth.Store(int32(cfg.MaxWidth))

	wg.Add(1)
	go func() {
		defer wg.Done()
		var lastErrSent string
		var baseline frameBaselineState
		var frameTimes []time.Time
		var byteSamples []byteSample
		var rollingBytes int

		deliver := func(res frameJobResult) {
			cfgMu.Lock()
			curGen := cfgGen
			curCfg := captureConfig(cfg, configured)
			responseConfig := configID
			separate := hasCursor && wantSeparate
			if resetErrNotice {
				lastErrSent = ""
				resetErrNotice = false
			}
			cfgMu.Unlock()

			if res.gen < curGen {
				return
			}

			if res.err != nil {
				baseline.onError()
				streamErrBackoff.Store(true)
				code := ClassifyDesktopError(res.err)
				if res.err.Error() != lastErrSent {
					lastErrSent = res.err.Error()
					sendError(code, res.err.Error())
				}
				if code == "disconnected" {
					cancel()
					return
				}
				cfgMu.Lock()
				needKeyframe = true
				cfgMu.Unlock()
				return
			}

			dec := baseline.evaluate(res.gen, res.resp, len(res.data), len(inflight) > 0)
			switch dec.action {
			case frameDropMissingBase:
				cfgMu.Lock()
				needKeyframe = true
				cfgMu.Unlock()
				// Rate-limit retries from peers that cannot supply a complete frame.
				streamErrBackoff.Store(true)
				if lastErrSent == "" {
					lastErrSent = "正在等待完整画面"
					sendError("frame", lastErrSent)
				}
				return
			case frameDropStale:
				return
			case frameDropBrokenChain, frameDropUnseenUnchanged:
				if dec.requestKeyframe {
					cfgMu.Lock()
					needKeyframe = true
					cfgMu.Unlock()
					signalCtrlWake()
				}
				return
			}
			streamErrBackoff.Store(false)
			lastErrSent = ""

			if dec.newGeneration {
				frameTimes = nil
				byteSamples = nil
				rollingBytes = 0
			}
			if res.resp.CaptureRect.Width > 0 && res.resp.CaptureRect.Height > 0 {
				lastRectMu.Lock()
				r := res.resp.CaptureRect
				lastCaptureRect = &r
				lastRectMu.Unlock()
			}

			now := time.Now()
			if !res.resp.Unchanged {
				consecutiveUnchanged.Store(0)
				frameTimes = append(frameTimes, now)
				if len(res.data) > 0 {
					byteSamples = append(byteSamples, byteSample{at: now, bytes: len(res.data)})
					rollingBytes += len(res.data)
				}
			} else {
				consecutiveUnchanged.Add(1)
			}
			cutoff := now.Add(-2 * time.Second)
			keep := 0
			for keep < len(frameTimes) && frameTimes[keep].Before(cutoff) {
				keep++
			}
			if keep > 0 {
				frameTimes = frameTimes[keep:]
			}
			fps := float64(len(frameTimes)) / 2.0

			bwCutoff := now.Add(-1 * time.Second)
			bKeep := 0
			for bKeep < len(byteSamples) && byteSamples[bKeep].at.Before(bwCutoff) {
				rollingBytes -= byteSamples[bKeep].bytes
				bKeep++
			}
			if bKeep > 0 {
				byteSamples = byteSamples[bKeep:]
			}
			if rollingBytes < 0 {
				rollingBytes = 0
			}
			kbps := int64(rollingBytes) * 8 / 1000

			// Charge the transmitted JPEG payload and adopt the encoded width.
			if curCfg.MaxBitrateKbps > 0 {
				pacer.onFrame(now, res.gen, curCfg, len(res.data), res.resp.ImageWidth, res.resp.Unchanged, res.resp.Incremental, &effQuality, &effMaxWidth)
			}

			delivery := FrameDelivery{
				ConfigID: responseConfig, Generation: res.gen,
				Pointer: res.pointer, Click: res.click, Separate: separate,
				Elapsed: res.elapsed, Kbps: kbps, FPS: fps,
			}
			meta := delivery.Metadata(res.resp, len(res.data))
			if metrics.Load() {
				meta["idle_refresh"] = res.idleRefresh
				meta["preview"] = res.preview
				meta["req_max_width"] = res.reqMaxWidth
				meta["cfg_max_width"] = res.cfgMaxWidth
				meta["eff_quality"] = res.reqQuality
				decision := "native"
				if res.resp.ImageWidth > 0 && res.reqMaxWidth > 0 && res.resp.ImageWidth < res.reqMaxWidth {
					decision = "encoder"
				} else if res.reqMaxWidth > 0 && res.cfgMaxWidth > 0 && res.reqMaxWidth < res.cfgMaxWidth {
					if res.reqWidthCause == "controller" {
						decision = "controller"
					} else {
						decision = "adopted_encoder"
					}
				}
				meta["width_decision"] = decision
			}
			if res.resp.Unchanged {
				if err := sendJSON(meta); err != nil {
					cancel()
					return
				}
			} else {
				if err := sendFrame(meta, res.data); err != nil {
					cancel()
					return
				}
			}
			baseline.markDelivered(res.gen, res.resp, len(res.data))
		}
		for ch := range inflight {
			var res frameJobResult
			select {
			case <-ctx.Done():
				return
			case res = <-ch:
			}
			if ctx.Err() != nil {
				return
			}

			deliver(res)
			// Do not expose an unreserved gap between receipt and accounting.
			if res.reserved > 0 {
				pacer.release(res.gen, res.reserved)
				signalPacerWake()
			}
			if res.processed != nil {
				close(res.processed)
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		wasEnabled := false
		var lastAudioErr string
		for ctx.Err() == nil {
			cfgMu.Lock()
			enabled := cfg.AudioEnabled
			muteHost := cfg.MuteHost
			cfgMu.Unlock()

			if !enabled {
				if wasEnabled {
					wasEnabled = false
					if ctrl.Connected() {
						actx, acancel := context.WithTimeout(ctx, 2*time.Second)
						_, _, _ = ctrl.AudioPull(actx, protocol.AudioPullReq{Enable: false, MuteHost: false})
						acancel()
					}
					_ = sendJSON(map[string]any{
						"type":       "audio_state",
						"enabled":    false,
						"host_muted": false,
					})
				}
				select {
				case <-ctx.Done():
					return
				case <-audioWakeCh:
				}
				continue
			}

			if !ctrl.Connected() {
				return
			}
			wasEnabled = true
			actx, acancel := context.WithTimeout(ctx, 4*time.Second)
			resp, pcm, aerr := ctrl.AudioPull(actx, protocol.AudioPullReq{
				Enable:   true,
				MuteHost: muteHost,
				MaxBytes: 24 << 10,
			})
			acancel()
			if aerr != nil {
				if aerr.Error() != lastAudioErr {
					lastAudioErr = aerr.Error()
					_ = sendJSON(map[string]any{
						"type":    "audio_error",
						"message": aerr.Error(),
					})
				}
				t := time.NewTimer(600 * time.Millisecond)
				select {
				case <-ctx.Done():
					t.Stop()
					return
				case <-audioWakeCh:
					t.Stop()
				case <-t.C:
				}
				continue
			}
			lastAudioErr = ""
			meta := map[string]any{
				"type":        "audio_meta",
				"sample_rate": resp.SampleRate,
				"channels":    resp.Channels,
				"bytes":       len(pcm),
				"silent":      resp.Silent || len(pcm) == 0,
				"host_muted":  resp.HostMuted,
				"mode":        resp.Mode,
			}
			if resp.Silent || len(pcm) == 0 {
				_ = sendJSON(meta)
				continue
			}
			if err := sendFrame(meta, pcm); err != nil {
				cancel()
				return
			}
		}
		if wasEnabled && ctrl.Connected() {
			actx, acancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			_, _, _ = ctrl.AudioPull(actx, protocol.AudioPullReq{Enable: false, MuteHost: false})
			acancel()
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(inflight)
		ready := fetchScreens()
		firstCapture := true

		waitNext := func(d time.Duration, allowInputWake bool) bool {
			if d <= 0 {
				return ctx.Err() == nil
			}
			t := time.NewTimer(d)
			defer t.Stop()
			if allowInputWake {
				select {
				case <-ctx.Done():
					return false
				case <-ctrlWakeCh:
					return ctx.Err() == nil
				case <-inputWakeCh:
					return ctx.Err() == nil
				case <-t.C:
					return ctx.Err() == nil
				}
			}
			select {
			case <-ctx.Done():
				return false
			case <-ctrlWakeCh:
				return ctx.Err() == nil
			case <-t.C:
				return ctx.Err() == nil
			}
		}

		for ctx.Err() == nil {
		restartLoop:
			if !ctrl.Connected() {
				sendError("disconnected", "远程连接已断开")
				return
			}
			if !ready {
				if !waitNext(1000*time.Millisecond, false) {
					return
				}
				ready = fetchScreens()
				continue
			}
			if firstCapture {
				if !waitForVideoConfig(ctx, firstVideoConfig, 150*time.Millisecond) {
					return
				}
				firstCapture = false
			}
			if streamErrBackoff.Load() {
				if !waitNext(900*time.Millisecond, false) {
					return
				}
			}

			// Enforce hard bitrate pacing BEFORE consuming needKeyframe or dispatching.
			// Input wakes intentionally do NOT interrupt bitrate pacing; only config/force_frame or pacer updates do.
			cfgMu.Lock()
			peekBitrate := captureConfig(cfg, configured).MaxBitrateKbps
			peekGen := cfgGen
			cfgMu.Unlock()
			if peekBitrate > 0 {
				for {
					hardGap := pacer.hardPacingGap(time.Now(), peekGen, peekBitrate)
					if hardGap <= 0 {
						break
					}
					t := time.NewTimer(hardGap)
					select {
					case <-ctx.Done():
						t.Stop()
						return
					case <-ctrlWakeCh:
						t.Stop()
						goto restartLoop
					case <-pacerWakeCh:
						t.Stop()
					case <-t.C:
					}
				}
			}

			cfgMu.Lock()
			preview := !configured
			cur := captureConfig(cfg, configured)
			if wantSeparate && hasCursor {
				cur.DrawCursor = false
			}
			gen := cfgGen
			refresh := !preview && !needKeyframe && cur.MaxBitrateKbps > 0 &&
				pacer.takeIdleRefresh(time.Now(), gen, cur, &effQuality, &effMaxWidth)
			forceKF := needKeyframe || refresh
			needKeyframe = false

			dc := cur.DrawCursor
			q := cur.Quality
			maxFrameBytes := 0
			if cur.MaxBitrateKbps > 0 {
				if eq := int(effQuality.Load()); eq >= 35 && eq <= cur.Quality {
					q = eq
				}
				maxFrameBytes = streamFrameBudget(cur.MaxBitrateKbps, cur.FPS, forceKF)
			}
			reqW := cur.MaxWidth
			reqCause := "native"
			if cur.MaxBitrateKbps > 0 {
				if ew := int(effMaxWidth.Load()); ew >= 320 && ew < reqW {
					reqW = ew
					reqCause = pacer.currentWidthCause()
				}
			}
			cfgMu.Unlock()
			if preview {
				maxFrameBytes = min(maxFrameBytes, 32<<10)
			} else if refresh {
				maxFrameBytes = idleFrameBudget(cur.MaxBitrateKbps)
			}
			req := protocol.ScreenCaptureReq{
				DisplayID:     cur.DisplayID,
				MaxWidth:      reqW,
				Format:        "jpeg",
				Quality:       q,
				MaxBytes:      maxFrameBytes,
				DrawCursor:    &dc,
				Stream:        true,
				TileMode:      true,
				ForceKeyframe: forceKF,
			}

			resCh := make(chan frameJobResult, 1)
			select {
			case <-ctx.Done():
				return
			case inflight <- resCh:
			}

			// Preview and refinement frames must finish before another RPC
			// can queue behind them. The reader can still accept new configs.
			var processed chan struct{}
			if preview || refresh {
				processed = make(chan struct{})
			}
			reserved := pacer.reserve(time.Now(), gen, cur.MaxBitrateKbps, forceKF, maxFrameBytes)
			// Local watermark sampled BEFORE writing capture request. Does not prove app redraw.
			pointer, click := lastPointer.Load(), lastClick.Load()
			start := time.Now()
			cctx, ccancel := context.WithTimeout(ctx, 10*time.Second)
			wait, werr := ctrl.beginCaptureScreen(cctx, req)
			if werr != nil {
				ccancel()
				resCh <- frameJobResult{
					pointer:       pointer,
					click:         click,
					gen:           gen,
					reserved:      reserved,
					reqMaxWidth:   req.MaxWidth,
					cfgMaxWidth:   cur.MaxWidth,
					reqQuality:    req.Quality,
					reqWidthCause: reqCause,
					processed:     processed,
					idleRefresh:   refresh,
					preview:       preview,
					elapsed:       time.Since(start),
					err:           werr,
				}
			} else {
				inflightRPCs.Add(1)
				go func(
					waitFn func() (protocol.ScreenCaptureResp, []byte, error),
					cancelFn context.CancelFunc,
					r protocol.ScreenCaptureReq,
					g uint64,
					resv float64,
					cfgW int,
					rCause string,
					ptr, clk uint64,
					st time.Time,
					proc chan struct{},
					idleRef, prev bool,
					out chan<- frameJobResult,
				) {
					defer inflightRPCs.Done()
					defer cancelFn()
					resp, data, cerr := waitFn()
					out <- frameJobResult{
						pointer:       ptr,
						click:         clk,
						gen:           g,
						reserved:      resv,
						reqMaxWidth:   r.MaxWidth,
						cfgMaxWidth:   cfgW,
						reqQuality:    r.Quality,
						reqWidthCause: rCause,
						processed:     proc,
						idleRefresh:   idleRef,
						preview:       prev,
						resp:          resp,
						data:          data,
						elapsed:       time.Since(st),
						err:           cerr,
					}
				}(wait, ccancel, req, gen, reserved, cur.MaxWidth, reqCause, pointer, click, start, processed, refresh, preview, resCh)
			}

			if processed != nil {
				select {
				case <-ctx.Done():
					return
				case <-processed:
				}
			}
			targetGap := time.Second / time.Duration(cur.FPS)
			idle := consecutiveUnchanged.Load()
			if idle > 0 {
				idleGap := time.Duration(min(int(idle)*45+60, 180)) * time.Millisecond
				if idleGap > targetGap {
					targetGap = idleGap
				}
			}
			if !waitNext(targetGap, true) {
				return
			}
		}
	}()

	var refreshingScreens atomic.Bool
	conn.SetReadLimit(64 << 10)
	for {
		_, raw, rerr := conn.ReadMessage()
		if rerr != nil {
			break
		}
		var msg desktopClientMsg
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		switch msg.Type {
		case "config":
			cfgMu.Lock()
			if msg.DisplayID != nil {
				cfg.DisplayID = *msg.DisplayID
			}
			if msg.MaxWidth != nil {
				cfg.MaxWidth = *msg.MaxWidth
			}
			if msg.Quality != nil {
				cfg.Quality = *msg.Quality
			}
			if msg.FPS != nil {
				cfg.FPS = *msg.FPS
			}
			if msg.MaxBitrateKbps != nil {
				cfg.MaxBitrateKbps = *msg.MaxBitrateKbps
			}
			if msg.DrawCursor != nil {
				cfg.DrawCursor = *msg.DrawCursor
			}
			if msg.InputWindow != nil {
				next := inputWindow(*msg.InputWindow, 2)
				if requestedWindow != next && ordered.Load() {
					inQueue.interrupt()
				}
				requestedWindow = next
			}
			if msg.ConfigID != nil {
				if configID != *msg.ConfigID {
					if ordered.Load() {
						inQueue.interrupt()
					}
					lastRectMu.Lock()
					lastCaptureRect = nil
					lastRectMu.Unlock()
				}
				configID = *msg.ConfigID
			}
			if msg.Metrics != nil {
				metrics.Store(*msg.Metrics)
			}
			if msg.SeparateCursor != nil {
				wantSeparate = *msg.SeparateCursor
			}
			videoChanged := msg.ConfigID != nil || msg.SeparateCursor != nil || msg.DisplayID != nil || msg.MaxWidth != nil || msg.Quality != nil || msg.FPS != nil || msg.MaxBitrateKbps != nil || msg.DrawCursor != nil
			audioChanged := false
			if msg.AudioEnabled != nil {
				if cfg.AudioEnabled != *msg.AudioEnabled {
					audioChanged = true
				}
				cfg.AudioEnabled = *msg.AudioEnabled
			}
			if msg.MuteHost != nil {
				if cfg.MuteHost != *msg.MuteHost {
					audioChanged = true
				}
				cfg.MuteHost = *msg.MuteHost
			}
			cfg = NormalizeDesktopStreamConfig(cfg)
			if videoChanged {
				cfgGen++
				pacer.reset(cfgGen, time.Now())
				effQuality.Store(int32(cfg.Quality))
				effMaxWidth.Store(int32(cfg.MaxWidth))
				needKeyframe = true
				if !configured {
					configured = true
					close(firstVideoConfig)
				}
			}
			cfgMu.Unlock()
			if videoChanged {
				consecutiveUnchanged.Store(0)
				signalCtrlWake()
			}
			if audioChanged {
				signalAudioWake()
			}

		case "force_frame":
			cfgMu.Lock()
			cfgGen++
			pacer.reset(cfgGen, time.Now())
			effQuality.Store(int32(cfg.Quality))
			effMaxWidth.Store(int32(cfg.MaxWidth))
			needKeyframe = true
			resetErrNotice = true
			cfgMu.Unlock()
			consecutiveUnchanged.Store(0)
			streamErrBackoff.Store(false)
			signalCtrlWake()

		case "refresh_screens":
			if refreshingScreens.CompareAndSwap(false, true) {
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer refreshingScreens.Store(false)
					if ctx.Err() != nil {
						return
					}
					if fetchScreens() {
						cfgMu.Lock()
						cfgGen++
						pacer.reset(cfgGen, time.Now())
						effQuality.Store(int32(cfg.Quality))
						effMaxWidth.Store(int32(cfg.MaxWidth))
						needKeyframe = true
						resetErrNotice = true
						cfgMu.Unlock()
						consecutiveUnchanged.Store(0)
						streamErrBackoff.Store(false)
						signalCtrlWake()
					}
				}()
			}

		case "input_reset":
			if ordered.Load() {
				inQueue.interrupt()
			}
		case "mouse":
			select {
			case <-inputReady:
			default:
				sendError("not_ready", "桌面协商尚未完成")
				continue
			}
			cfgMu.Lock()
			dispID := cfg.DisplayID
			cfgMu.Unlock()
			req := protocol.MouseInputReq{
				Op:         msg.Op,
				X:          msg.X,
				Y:          msg.Y,
				ToX:        msg.ToX,
				ToY:        msg.ToY,
				Button:     msg.Button,
				Clicks:     msg.Clicks,
				DeltaX:     msg.DeltaX,
				DeltaY:     msg.DeltaY,
				CoordSpace: "image",
				RefWidth:   msg.RefWidth,
				RefHeight:  msg.RefHeight,
				DisplayID:  dispID,
			}
			if strings.EqualFold(strings.TrimSpace(msg.Op), "move") {
				if !inQueue.pushMove(req, msg.EventID, configID) {
					emitSample(samples, map[string]any{"type": "input_cancelled"})
				}
			} else {
				if !inQueue.PushEvent(DesktopInputItem{Mouse: &req, eventID: msg.EventID, configID: configID}) {
					sendError("input_full", "输入队列已满，已停止本次桌面操控")
					cancel()
				}
			}

		case "key":
			select {
			case <-inputReady:
			default:
				sendError("not_ready", "桌面协商尚未完成")
				continue
			}
			req := protocol.KeyboardInputReq{
				Op:        msg.Op,
				Key:       msg.Key,
				Modifiers: msg.Modifiers,
				Text:      msg.Text,
			}
			if !inQueue.PushEvent(DesktopInputItem{Key: &req, eventID: msg.EventID, configID: configID}) {
				sendError("input_full", "输入队列已满，已停止本次桌面操控")
				cancel()
			}
		}
	}

	cancel()
	inQueue.Close()
	wg.Wait()
	inflightRPCs.Wait()

	if ctrl.Connected() {
		m.mu.Lock()
		isLatest := m.streamID == myID
		m.mu.Unlock()
		if isLatest {
			// The original stream may finish draining after a new device connects.
			rctx, rcancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			_ = ctrl.ReleaseDesktop(rctx)
			rcancel()
		}
	}
}
