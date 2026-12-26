package gui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"agentrelay/internal/protocol"
)

func TestDesktopInputQueueCoalescingAndOrder(t *testing.T) {
	q := newDesktopInputQueue()
	defer q.Close()

	intPtr := func(v int) *int { return &v }
	for i := 1; i <= 5; i++ {
		q.PushMove(protocol.MouseInputReq{Op: "move", X: intPtr(i * 10), Y: intPtr(i * 20)})
	}
	item, ok := q.Pop()
	if !ok || item.Mouse == nil || *item.Mouse.X != 50 || *item.Mouse.Y != 100 {
		t.Fatalf("expected coalesced latest move (50,100), got ok=%v item=%+v", ok, item)
	}

	// Discrete down/up events stay ordered and supersede stale move when carrying coords.
	q.PushMove(protocol.MouseInputReq{Op: "move", X: intPtr(1), Y: intPtr(2)})
	q.PushEvent(desktopInputItem{Mouse: &protocol.MouseInputReq{Op: "down", X: intPtr(80), Y: intPtr(90), Button: "left"}})
	q.PushEvent(desktopInputItem{Key: &protocol.KeyboardInputReq{Op: "press", Key: "enter"}})

	first, ok := q.Pop()
	if !ok || first.Mouse == nil || first.Mouse.Op != "down" || *first.Mouse.X != 80 {
		t.Fatalf("expected down first, got %+v", first)
	}
	second, ok := q.Pop()
	if !ok || second.Key == nil || second.Key.Key != "enter" {
		t.Fatalf("expected enter second, got %+v", second)
	}

	// A drag move arriving AFTER mouse down must NOT be wiped when popping down.
	q.PushEvent(desktopInputItem{Mouse: &protocol.MouseInputReq{Op: "down", X: intPtr(10), Y: intPtr(10), Button: "left"}})
	q.PushMove(protocol.MouseInputReq{Op: "move", X: intPtr(120), Y: intPtr(140)})
	evDown, ok := q.Pop()
	if !ok || evDown.Mouse == nil || evDown.Mouse.Op != "down" {
		t.Fatalf("expected down, got %+v", evDown)
	}
	evDrag, ok := q.Pop()
	if !ok || evDrag.Mouse == nil || evDrag.Mouse.Op != "move" || *evDrag.Mouse.X != 120 {
		t.Fatalf("expected post-down drag move (120,140) preserved, got ok=%v item=%+v", ok, evDrag)
	}
}

func TestNormalizeDesktopStreamConfig(t *testing.T) {
	cfg := normalizeDesktopStreamConfig(desktopStreamConfig{
		DisplayID:      -5,
		MaxWidth:       100,
		Quality:        10,
		FPS:            99,
		MaxBitrateKbps: 100,
	})
	if cfg.DisplayID != 0 || cfg.MaxWidth != 480 || cfg.Quality != 35 || cfg.FPS != 60 || cfg.MaxBitrateKbps != 300 {
		t.Fatalf("unexpected clamped config: %+v", cfg)
	}
	hi := normalizeDesktopStreamConfig(desktopStreamConfig{
		MaxWidth:       4096,
		Quality:        99,
		FPS:            60,
		MaxBitrateKbps: 99999,
	})
	if hi.MaxWidth != 2560 || hi.Quality != 92 || hi.FPS != 60 || hi.MaxBitrateKbps != 20000 {
		t.Fatalf("unexpected upper clamped config: %+v", hi)
	}
}

func TestClassifyDesktopError(t *testing.T) {
	cases := []struct {
		err  string
		want string
	}{
		{"本机用户已取消本次会话的画面获取与键鼠操控", "paused"},
		{"目标未开启桌面画面与键鼠操控", "denied"},
		{"not connected to target", "disconnected"},
		{"capture timeout", "error"},
	}
	for _, tc := range cases {
		if got := classifyDesktopError(errors.New(tc.err)); got != tc.want {
			t.Errorf("classifyDesktopError(%q) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestDesktopWSAuthAndDisconnectedHandshake(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)

	app := New(Options{NoOpen: true, NoAutoExit: true})
	srv := httptest.NewServer(app.handler())
	defer srv.Close()

	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/ctrl/desktop/ws"

	// Unauthorized request must be rejected before upgrade.
	_, resp, err := websocket.DefaultDialer.Dial(wsBase, nil)
	if err == nil {
		t.Fatal("expected unauthorized websocket dial to fail")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on missing token, got resp=%v err=%v", resp, err)
	}

	// Authorized request while not paired should return a structured disconnected error JSON.
	conn, _, err := websocket.DefaultDialer.Dial(wsBase+"?token="+app.token, nil)
	if err != nil {
		t.Fatalf("authorized dial failed: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var msg map[string]any
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("read initial ws error message failed: %v", err)
	}
	if msg["type"] != "error" || msg["code"] != "disconnected" {
		t.Fatalf("unexpected ws message: %+v", msg)
	}
}
