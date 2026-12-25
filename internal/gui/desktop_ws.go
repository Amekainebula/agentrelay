package gui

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

var desktopWSUpgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 64 << 10,
	CheckOrigin: func(r *http.Request) bool {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		host := strings.ToLower(u.Hostname())
		return host == "127.0.0.1" || host == "localhost" || host == "::1"
	},
}

type desktopStreamConfig struct {
	DisplayID  int
	MaxWidth   int
	Quality    int
	FPS        int
	DrawCursor bool
}

func defaultDesktopStreamConfig() desktopStreamConfig {
	return desktopStreamConfig{
		DisplayID:  0,
		MaxWidth:   1280,
		Quality:    70,
		FPS:        24,
		DrawCursor: true,
	}
}

func normalizeDesktopStreamConfig(cfg desktopStreamConfig) desktopStreamConfig {
	if cfg.MaxWidth < 640 {
		cfg.MaxWidth = 640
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
	} else if cfg.FPS > 30 {
		cfg.FPS = 30
	}
	if cfg.DisplayID < -1 {
		cfg.DisplayID = 0
	}
	return cfg
}

type desktopClientMsg struct {
	Type       string   `json:"type"` // config | mouse | key | refresh_screens | force_frame
	DisplayID  *int     `json:"display_id,omitempty"`
	MaxWidth   *int     `json:"max_width,omitempty"`
	Quality    *int     `json:"quality,omitempty"`
	FPS        *int     `json:"fps,omitempty"`
	DrawCursor *bool    `json:"draw_cursor,omitempty"`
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

type desktopInputItem struct {
	seq   uint64
	mouse *protocol.MouseInputReq
	key   *protocol.KeyboardInputReq
}

type desktopInputQueue struct {
	mu          sync.Mutex
	cond        *sync.Cond
	seq         uint64
	moveSeq     uint64
	pendingMove *protocol.MouseInputReq
	events      []desktopInputItem
	closed      bool
}

func newDesktopInputQueue() *desktopInputQueue {
	q := &desktopInputQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *desktopInputQueue) pushMove(req protocol.MouseInputReq) {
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

func isReleaseInput(item desktopInputItem) bool {
	if item.mouse != nil && strings.EqualFold(strings.TrimSpace(item.mouse.Op), "up") {
		return true
	}
	if item.key != nil && strings.EqualFold(strings.TrimSpace(item.key.Op), "up") {
		return true
	}
	return false
}

func (q *desktopInputQueue) pushEvent(item desktopInputItem) {
	q.mu.Lock()
	if !q.closed {
		// Never drop button/key release events on normal queue saturation so remote keys never stick.
		limit := 64
		if isReleaseInput(item) {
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

func (q *desktopInputQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
}

// pop returns the next input item, prioritizing ordered discrete events while
// coalescing rapid mouse moves.
func (q *desktopInputQueue) pop() (desktopInputItem, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for !q.closed && len(q.events) == 0 && q.pendingMove == nil {
		q.cond.Wait()
	}
	if q.closed {
		return desktopInputItem{}, false
	}
	if len(q.events) > 0 {
		item := q.events[0]
		q.events = q.events[1:]
		// Only drop a pending move if it arrived BEFORE this coordinate-bearing event
		// (preserve moves that arrived after a mouse down, such as drag motion).
		if item.mouse != nil && item.mouse.X != nil && item.mouse.Y != nil && q.moveSeq < item.seq {
			q.pendingMove = nil
		}
		return item, true
	}
	mv := q.pendingMove
	q.pendingMove = nil
	return desktopInputItem{mouse: mv}, true
}

func classifyDesktopError(err error) string {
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

func (a *App) cancelDesktopStream() {
	a.mu.Lock()
	fn := a.desktopStreamCancel
	a.desktopStreamCancel = nil
	a.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (a *App) handleDesktopWS(w http.ResponseWriter, r *http.Request) {
	conn, err := desktopWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Only keep one active interactive desktop stream at a time.
	a.mu.Lock()
	prevCancel := a.desktopStreamCancel
	a.desktopStreamID++
	myID := a.desktopStreamID
	a.desktopStreamCancel = cancel
	a.mu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	defer func() {
		a.mu.Lock()
		if a.desktopStreamID == myID {
			a.desktopStreamCancel = nil
		}
		a.mu.Unlock()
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

	if !a.ctrlClient.Connected() {
		sendError("disconnected", "尚未连接到目标设备，请先在首页配对连接。")
		return
	}

	var cfgMu sync.Mutex
	cfg := defaultDesktopStreamConfig()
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

	var lastRectMu sync.Mutex
	var lastCaptureRect *protocol.ScreenRect

	fetchScreens := func() bool {
		sctx, scancel := context.WithTimeout(ctx, 8*time.Second)
		defer scancel()
		info, serr := a.ctrlClient.ListScreens(sctx)
		if serr != nil {
			sendError(classifyDesktopError(serr), serr.Error())
			return false
		}
		_ = sendJSON(map[string]any{
			"type":         "screens",
			"displays":     info.Displays,
			"virtual_rect": info.VirtualRect,
		})
		return true
	}

	inQueue := newDesktopInputQueue()
	defer inQueue.close()

	// Immediately unblock conn.ReadMessage() and inQueue.pop() whenever ctx is cancelled
	// (e.g. controller disconnect, app shutdown, newer desktop stream, or write failure).
	stopClose := make(chan struct{})
	defer close(stopClose)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
			inQueue.close()
		case <-stopClose:
		}
	}()

	// Input worker goroutine: executes mouse/keyboard RPCs without blocking frame capture.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			item, ok := inQueue.pop()
			if !ok || ctx.Err() != nil {
				return
			}
			if !a.ctrlClient.Connected() {
				continue
			}
			ictx, icancel := context.WithTimeout(ctx, 4*time.Second)
			var ierr error
			if item.mouse != nil {
				req := *item.mouse
				req.Stream = true
				lastRectMu.Lock()
				if req.CaptureRect == nil && lastCaptureRect != nil {
					cp := *lastCaptureRect
					req.CaptureRect = &cp
				}
				lastRectMu.Unlock()
				_, ierr = a.ctrlClient.MouseInput(ictx, req)
			} else if item.key != nil {
				req := *item.key
				req.Stream = true
				_, ierr = a.ctrlClient.KeyboardInput(ictx, req)
			}
			icancel()
			if ierr != nil {
				code := classifyDesktopError(ierr)
				if code == "paused" || code == "denied" || code == "disconnected" {
					sendError(code, ierr.Error())
				}
			} else {
				signalWake()
			}
		}
	}()

	// Pipelined dirty-tile streaming: up to 2 in-flight capture RPCs delivered in strict FIFO order.
	type frameJobResult struct {
		gen     uint64
		resp    protocol.ScreenCaptureResp
		data    []byte
		elapsed time.Duration
		err     error
	}
	const pipelineDepth = 2
	inflight := make(chan chan frameJobResult, pipelineDepth)
	var inflightRPCs sync.WaitGroup
	var consecutiveUnchanged atomic.Int32
	var streamErrBackoff atomic.Bool

	// Delivery goroutine: consumes completed frames in dispatch order and writes to local WS.
	wg.Add(1)
	go func() {
		defer wg.Done()
		var lastErrSent string
		var lastSentFrameID uint64
		var lastDeliveredGen uint64
		var frameTimes []time.Time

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
			if resetErrNotice {
				lastErrSent = ""
				resetErrNotice = false
			}
			cfgMu.Unlock()

			if res.gen < curGen {
				// Discard stale frame from an earlier display/quality configuration.
				continue
			}

			if res.err != nil {
				streamErrBackoff.Store(true)
				code := classifyDesktopError(res.err)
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

			// Drop stale out-of-order frames if an older FrameID arrived after a newer one.
			if res.gen == lastDeliveredGen && res.resp.FrameID != 0 && res.resp.FrameID < lastSentFrameID {
				continue
			}

			// Guard against misaligned incremental patches (e.g. after transient error/reset).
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

			meta := map[string]any{
				"type":         "frame_meta",
				"display_id":   res.resp.DisplayID,
				"capture_rect": res.resp.CaptureRect,
				"image_width":  res.resp.ImageWidth,
				"image_height": res.resp.ImageHeight,
				"dpi_scale":    res.resp.DPIScale,
				"bytes":        len(res.data),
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

	// Dispatcher goroutine: schedules capture RPCs with 2-deep pipeline when active and gentle backoff when idle.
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
			if !a.ctrlClient.Connected() {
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
			req := protocol.ScreenCaptureReq{
				DisplayID:     cur.DisplayID,
				MaxWidth:      cur.MaxWidth,
				Format:        "jpeg",
				Quality:       cur.Quality,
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
				resp, data, cerr := a.ctrlClient.CaptureScreen(cctx, r)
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
			idle := consecutiveUnchanged.Load()
			if idle > 0 {
				// Screen is static: back off gently so idle bandwidth stays near zero.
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

	// Reader loop on current goroutine: receives config, mouse, and keyboard messages from WebView2.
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
			if msg.DrawCursor != nil {
				cfg.DrawCursor = *msg.DrawCursor
			}
			cfg = normalizeDesktopStreamConfig(cfg)
			cfgGen++
			needKeyframe = true
			cfgMu.Unlock()
			consecutiveUnchanged.Store(0)
			signalWake()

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
				inQueue.pushMove(req)
			} else {
				inQueue.pushEvent(desktopInputItem{mouse: &req})
			}

		case "key":
			req := protocol.KeyboardInputReq{
				Op:        msg.Op,
				Key:       msg.Key,
				Modifiers: msg.Modifiers,
				Text:      msg.Text,
			}
			inQueue.pushEvent(desktopInputItem{key: &req})
		}
	}

	cancel()
	inQueue.close()
	wg.Wait()
	inflightRPCs.Wait()

	// Notify the target agent immediately so its glowing border and HUD hide when we stop viewing.
	if a.ctrlClient.Connected() {
		a.mu.Lock()
		isLatest := a.desktopStreamID == myID
		a.mu.Unlock()
		if isLatest {
			rctx, rcancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = a.ctrlClient.ReleaseDesktop(rctx)
			rcancel()
		}
	}
}
