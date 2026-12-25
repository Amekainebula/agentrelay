package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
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
	Type           string   `json:"type"` // config | mouse | key | refresh_screens | force_frame
	DisplayID      *int     `json:"display_id,omitempty"`
	MaxWidth       *int     `json:"max_width,omitempty"`
	Quality        *int     `json:"quality,omitempty"`
	FPS            *int     `json:"fps,omitempty"`
	MaxBitrateKbps *int     `json:"max_bitrate_kbps,omitempty"`
	DrawCursor     *bool    `json:"draw_cursor,omitempty"`
	AudioEnabled   *bool    `json:"audio_enabled,omitempty"`
	MuteHost       *bool    `json:"mute_host,omitempty"`
	Op         string   `json:"op,omitempty"`
	X          *int     `json:"x,omitempty"`
	Y          *int     `json:"y,omitempty"`
	ToX        int      `json:"to_x,omitempty"`
	ToY        int      `json:"to_y,omitempty"`
	Button     string   `json:"button,omitempty"`
	Clicks     int      `json:"clicks,omitempty"`
	DeltaX     int      `json:"dx,omitempty"`
	DeltaY     int      `json:"dy,omitempty"`
	RefWidth   int      `json:"ref_w,omitempty"`
	RefHeight  int      `json:"ref_h,omitempty"`
	Key        string   `json:"key,omitempty"`
	Modifiers  []string `json:"modifiers,omitempty"`
	Text       string   `json:"text,omitempty"`
}

// DesktopInputItem is one queued input event (either mouse or keyboard).
type DesktopInputItem struct {
	seq   uint64
	Mouse *protocol.MouseInputReq
	Key   *protocol.KeyboardInputReq
}

// DesktopInputQueue coalesces rapid mouse moves while keeping discrete/release events ordered.
type DesktopInputQueue struct {
	mu          sync.Mutex
	cond        *sync.Cond
	seq         uint64
	moveSeq     uint64
	pendingMove *protocol.MouseInputReq
	events      []DesktopInputItem
	closed      bool
}

// NewDesktopInputQueue creates a ready-to-use input queue.
func NewDesktopInputQueue() *DesktopInputQueue {
	q := &DesktopInputQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

// PushMove records the latest mouse move, overwriting any older unconsumed move.
func (q *DesktopInputQueue) PushMove(req protocol.MouseInputReq) {
	q.mu.Lock()
	if !q.closed {
		q.seq++
		q.moveSeq = q.seq
		cp := req
		q.pendingMove = &cp
		q.cond.Signal()
	}
	q.mu.Unlock()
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

// PushEvent appends a discrete mouse/keyboard event without ever dropping release events under normal load.
func (q *DesktopInputQueue) PushEvent(item DesktopInputItem) {
	q.mu.Lock()
	if !q.closed {
		limit := 64
		if isReleaseInputItem(item) {
			limit = 128
		}
		if len(q.events) < limit {
			q.seq++
			item.seq = q.seq
			q.events = append(q.events, item)
			q.cond.Signal()
		}
	}
	q.mu.Unlock()
}

// Close wakes all waiters and prevents further enqueueing.
func (q *DesktopInputQueue) Close() {
	q.mu.Lock()
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
}

// Pop returns the next input event in order, preserving post-down drag moves.
func (q *DesktopInputQueue) Pop() (DesktopInputItem, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for !q.closed && len(q.events) == 0 && q.pendingMove == nil {
		q.cond.Wait()
	}
	if q.closed {
		return DesktopInputItem{}, false
	}
	if len(q.events) > 0 {
		item := q.events[0]
		q.events = q.events[1:]
		if item.Mouse != nil && item.Mouse.X != nil && item.Mouse.Y != nil && q.moveSeq < item.seq {
			q.pendingMove = nil
		}
		return item, true
	}
	mv := q.pendingMove
	q.pendingMove = nil
	return DesktopInputItem{Mouse: mv}, true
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

// DesktopStreamManager tracks a single active interactive WebSocket stream over a controller Client.
type DesktopStreamManager struct {
	mu           sync.Mutex
	cancel       context.CancelFunc
	streamID     uint64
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

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	m.mu.Lock()
	prevCancel := m.cancel
	m.streamID++
	myID := m.streamID
	m.cancel = cancel
	m.mu.Unlock()
	if prevCancel != nil {
		prevCancel()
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

	if ctrl == nil || !ctrl.Connected() {
		sendError("disconnected", "尚未连接到目标设备，请先配对连接。")
		return
	}

	var cfgMu sync.Mutex
	cfg := DefaultDesktopStreamConfig()
	var cfgGen uint64 = 1
	needKeyframe := true
	resetErrNotice := false
	wakeCh := make(chan struct{}, 1)
	signalWake := func() {
		select {
		case wakeCh <- struct{}{}:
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

	fetchScreens := func() bool {
		sctx, scancel := context.WithTimeout(ctx, 8*time.Second)
		defer scancel()
		info, serr := ctrl.ListScreens(sctx)
		if serr != nil {
			sendError(ClassifyDesktopError(serr), serr.Error())
			return false
		}
		_ = sendJSON(map[string]any{
			"type":         "screens",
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
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			item, ok := inQueue.Pop()
			if !ok || ctx.Err() != nil {
				return
			}
			if !ctrl.Connected() {
				continue
			}
			ictx, icancel := context.WithTimeout(ctx, 4*time.Second)
			var ierr error
			if item.Mouse != nil {
				req := *item.Mouse
				req.Stream = true
				lastRectMu.Lock()
				if req.CaptureRect == nil && lastCaptureRect != nil {
					cp := *lastCaptureRect
					req.CaptureRect = &cp
				}
				lastRectMu.Unlock()
				_, ierr = ctrl.MouseInput(ictx, req)
			} else if item.Key != nil {
				req := *item.Key
				req.Stream = true
				_, ierr = ctrl.KeyboardInput(ictx, req)
			}
			icancel()
			if ierr != nil {
				code := ClassifyDesktopError(ierr)
				if code == "paused" || code == "denied" || code == "disconnected" {
					sendError(code, ierr.Error())
				}
			} else {
				signalWake()
			}
		}
	}()

	type frameJobResult struct {
		gen     uint64
		resp    protocol.ScreenCaptureResp
		data    []byte
		elapsed time.Duration
		err     error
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
	var measuredKbps atomic.Int64
	var effQuality atomic.Int32
	effQuality.Store(int32(cfg.Quality))

	wg.Add(1)
	go func() {
		defer wg.Done()
		var lastErrSent string
		var lastSentFrameID uint64
		var lastDeliveredGen uint64
		var frameTimes []time.Time
		var byteSamples []byteSample
		var rollingBytes int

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

			cfgMu.Lock()
			curGen := cfgGen
			curCfg := cfg
			if resetErrNotice {
				lastErrSent = ""
				resetErrNotice = false
			}
			cfgMu.Unlock()

			if res.gen < curGen {
				continue
			}

			if res.err != nil {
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
				continue
			}

			streamErrBackoff.Store(false)
			lastErrSent = ""

			if res.gen == lastDeliveredGen && res.resp.FrameID != 0 && res.resp.FrameID < lastSentFrameID {
				continue
			}
			if res.resp.Incremental && (res.gen != lastDeliveredGen || res.resp.BaseFrameID == 0 || res.resp.BaseFrameID != lastSentFrameID) {
				cfgMu.Lock()
				needKeyframe = true
				cfgMu.Unlock()
				signalWake()
				continue
			}

			lastDeliveredGen = res.gen
			if res.resp.FrameID != 0 {
				lastSentFrameID = res.resp.FrameID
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
			measuredKbps.Store(kbps)

			// Closed-loop bitrate quality adaptation when a target bitrate cap is configured.
			if curCfg.MaxBitrateKbps > 0 && !res.resp.Unchanged {
				target := int64(curCfg.MaxBitrateKbps)
				q := int(effQuality.Load())
				if kbps > target*115/100 && q > 35 {
					q -= 6
					if q < 35 {
						q = 35
					}
					effQuality.Store(int32(q))
				} else if kbps < target*75/100 && q < curCfg.Quality {
					q += 3
					if q > curCfg.Quality {
						q = curCfg.Quality
					}
					effQuality.Store(int32(q))
				}
			}

			meta := map[string]any{
				"type":         "frame_meta",
				"display_id":   res.resp.DisplayID,
				"capture_rect": res.resp.CaptureRect,
				"image_width":  res.resp.ImageWidth,
				"image_height": res.resp.ImageHeight,
				"dpi_scale":    res.resp.DPIScale,
				"bytes":        len(res.data),
				"bitrate_kbps": kbps,
				"rtt_ms":       res.elapsed.Milliseconds(),
				"fps":          fps,
				"unchanged":    res.resp.Unchanged,
				"incremental":  res.resp.Incremental,
				"tiles":        res.resp.Tiles,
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
			actx, acancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, _, _ = ctrl.AudioPull(actx, protocol.AudioPullReq{Enable: false, MuteHost: false})
			acancel()
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(inflight)
		ready := fetchScreens()

		waitNext := func(d time.Duration) bool {
			if d <= 0 {
				return ctx.Err() == nil
			}
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return false
			case <-wakeCh:
				return ctx.Err() == nil
			case <-t.C:
				return ctx.Err() == nil
			}
		}

		for ctx.Err() == nil {
			if !ctrl.Connected() {
				sendError("disconnected", "远程连接已断开")
				return
			}
			if !ready {
				if !waitNext(1000 * time.Millisecond) {
					return
				}
				ready = fetchScreens()
				continue
			}
			if streamErrBackoff.Load() {
				if !waitNext(900 * time.Millisecond) {
					return
				}
			}

			cfgMu.Lock()
			cur := cfg
			gen := cfgGen
			forceKF := needKeyframe
			needKeyframe = false
			cfgMu.Unlock()

			dc := cur.DrawCursor
			q := cur.Quality
			maxFrameBytes := 0
			if cur.MaxBitrateKbps > 0 {
				if eq := int(effQuality.Load()); eq >= 35 && eq <= cur.Quality {
					q = eq
				}
				perFrame := (cur.MaxBitrateKbps * 1000 / 8) / max(1, cur.FPS)
				if forceKF {
					perFrame = perFrame * 5 / 2
				}
				if perFrame < 16<<10 {
					perFrame = 16 << 10
				} else if perFrame > 1400<<10 {
					perFrame = 1400 << 10
				}
				maxFrameBytes = perFrame
			}
			req := protocol.ScreenCaptureReq{
				DisplayID:     cur.DisplayID,
				MaxWidth:      cur.MaxWidth,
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

			inflightRPCs.Add(1)
			go func(r protocol.ScreenCaptureReq, g uint64, out chan<- frameJobResult) {
				defer inflightRPCs.Done()
				start := time.Now()
				cctx, ccancel := context.WithTimeout(ctx, 10*time.Second)
				resp, data, cerr := ctrl.CaptureScreen(cctx, r)
				ccancel()
				out <- frameJobResult{
					gen:     g,
					resp:    resp,
					data:    data,
					elapsed: time.Since(start),
					err:     cerr,
				}
			}(req, gen, resCh)

			targetGap := time.Second / time.Duration(cur.FPS)
			if cur.MaxBitrateKbps > 0 {
				if curKbps := measuredKbps.Load(); curKbps > int64(cur.MaxBitrateKbps)*125/100 {
					ratio := float64(curKbps) / float64(cur.MaxBitrateKbps)
					if ratio > 3.0 {
						ratio = 3.0
					}
					paced := time.Duration(float64(targetGap) * ratio)
					if paced > targetGap {
						targetGap = paced
					}
				}
			}
			idle := consecutiveUnchanged.Load()
			if idle > 0 {
				idleGap := time.Duration(min(int(idle)*45+60, 180)) * time.Millisecond
				if idleGap > targetGap {
					targetGap = idleGap
				}
			}
			if !waitNext(targetGap) {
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
			videoChanged := msg.DisplayID != nil || msg.MaxWidth != nil || msg.Quality != nil || msg.FPS != nil || msg.MaxBitrateKbps != nil || msg.DrawCursor != nil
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
				effQuality.Store(int32(cfg.Quality))
				cfgGen++
				needKeyframe = true
			}
			cfgMu.Unlock()
			if videoChanged {
				consecutiveUnchanged.Store(0)
				signalWake()
			}
			if audioChanged {
				signalAudioWake()
			}

		case "force_frame":
			cfgMu.Lock()
			cfgGen++
			needKeyframe = true
			resetErrNotice = true
			cfgMu.Unlock()
			consecutiveUnchanged.Store(0)
			streamErrBackoff.Store(false)
			signalWake()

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
						needKeyframe = true
						resetErrNotice = true
						cfgMu.Unlock()
						consecutiveUnchanged.Store(0)
						streamErrBackoff.Store(false)
						signalWake()
					}
				}()
			}

		case "mouse":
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
				inQueue.PushMove(req)
			} else {
				inQueue.PushEvent(DesktopInputItem{Mouse: &req})
			}

		case "key":
			req := protocol.KeyboardInputReq{
				Op:        msg.Op,
				Key:       msg.Key,
				Modifiers: msg.Modifiers,
				Text:      msg.Text,
			}
			inQueue.PushEvent(DesktopInputItem{Key: &req})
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
			rctx, rcancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = ctrl.ReleaseDesktop(rctx)
			rcancel()
		}
	}
}
