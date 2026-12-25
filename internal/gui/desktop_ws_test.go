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
	defer q.close()

	intPtr := func(v int) *int { return &v }
	for i := 1; i <= 5; i++ {
		q.pushMove(protocol.MouseInputReq{Op: "move", X: intPtr(i * 10), Y: intPtr(i * 20)})
	}
	item, ok := q.pop()
	if !ok || item.mouse == nil || *item.mouse.X != 50 || *item.mouse.Y != 100 {
		t.Fatalf("expected coalesced latest move (50,100), got ok=%v item=%+v", ok, item)
	}

	// Discrete down/up events stay ordered and supersede stale move when carrying coords.
	q.pushMove(protocol.MouseInputReq{Op: "move", X: intPtr(1), Y: intPtr(2)})
	q.pushEvent(desktopInputItem{mouse: &protocol.MouseInputReq{Op: "down", X: intPtr(80), Y: intPtr(90), Button: "left"}})
	q.pushEvent(desktopInputItem{key: &protocol.KeyboardInputReq{Op: "press", Key: "enter"}})

	first, ok := q.pop()
	if !ok || first.mouse == nil || first.mouse.Op != "down" || *first.mouse.X != 80 {
		t.Fatalf("expected down first, got %+v", first)
	}
	second, ok := q.pop()
	if !ok || second.key == nil || second.key.Key != "enter" {
		t.Fatalf("expected enter second, got %+v", second)
	}

	// A drag move arriving AFTER mouse down must NOT be wiped when popping down.
	q.pushEvent(desktopInputItem{mouse: &protocol.MouseInputReq{Op: "down", X: intPtr(10), Y: intPtr(10), Button: "left"}})
	q.pushMove(protocol.MouseInputReq{Op: "move", X: intPtr(120), Y: intPtr(140)})
	evDown, ok := q.pop()
	if !ok || evDown.mouse == nil || evDown.mouse.Op != "down" {
		t.Fatalf("expected down, got %+v", evDown)
	}
	evDrag, ok := q.pop()
	if !ok || evDrag.mouse == nil || evDrag.mouse.Op != "move" || *evDrag.mouse.X != 120 {
		t.Fatalf("expected post-down drag move (120,140) preserved, got ok=%v item=%+v", ok, evDrag)
	}
}

func TestNormalizeDesktopStreamConfig(t *testing.T) {
	cfg := normalizeDesktopStreamConfig(desktopStreamConfig{
		DisplayID: -5,
		MaxWidth:  100,
		Quality:   10,
		FPS:       99,
	})
	if cfg.DisplayID != 0 || cfg.MaxWidth != 640 || cfg.Quality != 35 || cfg.FPS != 30 {
		t.Fatalf("unexpected clamped config: %+v", cfg)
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
