package relay_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/gorilla/websocket"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/protocol"
	"agentrelay/internal/relay"
)

func TestDesktopControlPermissionAndScreenshotOverRelay(t *testing.T) {
	srv := httptest.NewServer(relay.New(relay.Config{}).Handler())
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	// 1. Default agent (AllowDesktop=false) must reject desktop RPCs cleanly.
	agDenied, err := agent.New(agent.Config{
		ServerURL:     wsURL,
		DeviceID:      "411222333",
		StaticCode:    "ABCD2345",
		NoInteractive: true,
		ProxyMode:     "direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	agDenied.SetOutput(io.Discard)
	ctx1, cancel1 := context.WithCancel(context.Background())
	go agDenied.Run(ctx1)
	waitReady(t, agDenied)

	ctrl1 := controller.New()
	if _, err := ctrl1.Connect(ctx1, controller.Profile{
		Server:     wsURL,
		DeviceID:   "411222333",
		AccessCode: "ABCD2345",
		ProxyMode:  "direct",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl1.ListScreens(ctx1); err == nil || !strings.Contains(err.Error(), "未开启") {
		t.Fatalf("expected permission denial when AllowDesktop=false, got: %v", err)
	}
	if _, _, err := ctrl1.CaptureScreen(ctx1, protocol.ScreenCaptureReq{}); err == nil || !strings.Contains(err.Error(), "未开启") {
		t.Fatalf("expected screenshot denial when AllowDesktop=false, got: %v", err)
	}
	if err := ctrl1.Call(ctx1, protocol.ActionDesktopPing, protocol.DesktopPing{Probe: 1}, nil); err == nil || !strings.Contains(err.Error(), "未开启") {
		t.Fatalf("expected desktop probe denial, got %v", err)
	}
	ctrl1.Close()
	cancel1()
	agDenied.Stop()

	// 2. Agent with AllowDesktop=true exposes screen_list and screen_capture over MCP & binary frames.
	agOK, err := agent.New(agent.Config{
		ServerURL:     wsURL,
		DeviceID:      "411222444",
		StaticCode:    "ABCD2345",
		AllowDesktop:  true,
		FilesOnly:     true, // verify desktop control works even when shell exec is off
		NoInteractive: true,
		ProxyMode:     "direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	agOK.SetOutput(io.Discard)
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer func() {
		cancel2()
		agOK.Stop()
	}()
	go agOK.Run(ctx2)
	waitReady(t, agOK)

	ctrl2 := controller.New()
	defer ctrl2.Close()
	if _, err := ctrl2.Connect(ctx2, controller.Profile{
		Server:     wsURL,
		DeviceID:   "411222444",
		AccessCode: "ABCD2345",
		ProxyMode:  "direct",
	}); err != nil {
		t.Fatal(err)
	}
	sysInfo, err := ctrl2.SysInfo(ctx2)
	if err != nil {
		t.Fatal(err)
	}
	if !sysInfo.AllowDesktop {
		t.Fatalf("expected sysInfo.AllowDesktop=true")
	}
	if runtime.GOOS != "windows" {
		if _, err := ctrl2.ListScreens(ctx2); err == nil {
			t.Fatalf("expected non-windows unsupported error")
		}
		return
	}

	screens, err := ctrl2.ListScreens(ctx2)
	if err != nil {
		t.Fatalf("ListScreens failed: %v", err)
	}
	if len(screens.Displays) == 0 {
		t.Skip("no interactive display in CI/headless Windows session")
	}

	if !slices.Contains(screens.DesktopCaps, protocol.DesktopInputFIFO) || !slices.Contains(screens.DesktopCaps, protocol.DesktopTimingV1) || !slices.Contains(screens.DesktopCaps, protocol.DesktopCursorV1) {
		t.Fatal("missing desktop features")
	}
	t.Run("legacy preview then explicit auto", func(t *testing.T) { testPreviewSwitch(t, ctrl2) })
	testStreamMetrics(t, ctrl2)

	// Test MCP Server end-to-end multimodal image return!
	ctrl2.Close()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	mcpSrv := controller.NewMCPServer(controller.Profile{
		Server:     wsURL,
		DeviceID:   "411222444",
		AccessCode: "ABCD2345",
		ProxyMode:  "direct",
	})
	mcpDone := make(chan error, 1)
	go func() {
		mcpDone <- mcpSrv.ServeStreams(ctx2, inR, outW)
	}()
	dec := json.NewDecoder(outR)

	sendMCP := func(id int, method string, params any) map[string]any {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if _, err := inW.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
		var resp map[string]any
		if err := dec.Decode(&resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}

	resp := sendMCP(1, "tools/call", map[string]any{
		"name":      "remote_screenshot",
		"arguments": map[string]any{"display_id": 0, "max_width": 640, "quality": 70},
	})
	resObj, _ := resp["result"].(map[string]any)
	if isErr, _ := resObj["isError"].(bool); isErr {
		t.Skipf("remote_screenshot skipped (possibly locked/headless desktop): %v", resObj["content"])
	}
	blocks, _ := resObj["content"].([]any)
	if len(blocks) < 2 {
		t.Fatalf("expected 2 MCP content blocks (image + text), got %d", len(blocks))
	}
	imgBlock, _ := blocks[0].(map[string]any)
	if imgBlock["type"] != "image" || imgBlock["mimeType"] != "image/jpeg" {
		t.Fatalf("unexpected image block: %#v", imgBlock)
	}
	rawImg, err := base64.StdEncoding.DecodeString(imgBlock["data"].(string))
	if err != nil || len(rawImg) < 100 {
		t.Fatalf("invalid base64 JPEG from MCP remote_screenshot: len=%d err=%v", len(rawImg), err)
	}

	// Verify remote_ui_tree returns windows over MCP.
	uiResp := sendMCP(2, "tools/call", map[string]any{
		"name":      "remote_ui_tree",
		"arguments": map[string]any{"max_depth": 4, "max_elements": 20},
	})
	uiObj, _ := uiResp["result"].(map[string]any)
	if isErr, _ := uiObj["isError"].(bool); isErr {
		t.Fatalf("remote_ui_tree failed: %v", uiObj)
	}

	// Verify remote_desktop_batch executes wait + trailing screenshot in a single RPC.
	batchResp := sendMCP(3, "tools/call", map[string]any{
		"name": "remote_desktop_batch",
		"arguments": map[string]any{
			"steps":      []map[string]any{{"type": "wait", "wait_ms": 20}},
			"screenshot": map[string]any{"display_id": 0, "max_width": 640, "quality": 70},
		},
	})
	batchObj, _ := batchResp["result"].(map[string]any)
	if isErr, _ := batchObj["isError"].(bool); isErr {
		t.Fatalf("remote_desktop_batch failed: %v", batchObj)
	}
	batchBlocks, _ := batchObj["content"].([]any)
	if len(batchBlocks) < 2 {
		t.Fatalf("expected 2 MCP blocks from batch+screenshot, got %d", len(batchBlocks))
	}

	// Verify StopDesktopControl revokes screenshot/input WITHOUT dropping the main connection!
	agOK.StopDesktopControl()
	deniedResp := sendMCP(4, "tools/call", map[string]any{
		"name":      "remote_screenshot",
		"arguments": map[string]any{"display_id": 0},
	})
	deniedObj, _ := deniedResp["result"].(map[string]any)
	if isErr, _ := deniedObj["isError"].(bool); !isErr {
		t.Fatalf("expected remote_screenshot to fail after StopDesktopControl")
	}
	statusResp := sendMCP(5, "tools/call", map[string]any{
		"name":      "remote_status",
		"arguments": map[string]any{},
	})
	statusObj, _ := statusResp["result"].(map[string]any)
	if isErr, _ := statusObj["isError"].(bool); isErr {
		t.Fatalf("expected main connection to stay alive after StopDesktopControl, got error: %v", statusObj)
	}
	statusBlocks, _ := statusObj["content"].([]any)
	statusText, _ := statusBlocks[0].(map[string]any)["text"].(string)
	if !strings.Contains(statusText, `"connected": true`) {
		t.Fatalf("expected connected=true after StopDesktopControl, got: %s", statusText)
	}

	_ = inW.Close()
	select {
	case <-mcpDone:
	case <-time.After(3 * time.Second):
	}
}

func waitReady(t *testing.T, ag *agent.Client) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ag.Snapshot().Ready {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("agent did not become ready in time")
}

// Exercise the actual relay, controller and Windows agent, never injecting input.
// Read and discard image bytes in memory. Verify opt-in and full-frame transitions.
func testStreamMetrics(t *testing.T, ctrl *controller.Client) {
	t.Helper()
	manager := controller.NewDesktopStreamManager(false)
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		manager.ServeWS(w, r, ctrl)
	}))
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(12 * time.Second))
	var probe bool
	for index, enabled := range []bool{false, true, false} {
		id := index + 1
		window := 1
		if index == 2 {
			window = 2
		}
		var ordered bool
		acked := 0
		cfg := map[string]any{"type": "config", "draw_cursor": true, "max_width": 640, "fps": 8, "config_id": id, "metrics": true}
		if index == 0 {
			cfg["max_bitrate_kbps"] = 500
		} else if index == 1 {
			cfg["max_bitrate_kbps"] = 0
		}
		if enabled {
			cfg["separate_cursor"] = true
			delete(cfg, "draw_cursor") // independent optional fields
		}
		if index == 2 {
			cfg["separate_cursor"] = false
			cfg["input_window"] = 2
		}
		if err := ws.WriteJSON(cfg); err != nil {
			t.Fatal(err)
		}
		full := false
		for !full || (enabled && !probe) || !ordered || acked < window {
			var m struct {
				Seq            int                     `json:"input_seq"`
				Window         int                     `json:"input_window"`
				OK             bool                    `json:"ok"`
				EventID        int                     `json:"event_id"`
				Type           string                  `json:"type"`
				ConfigID       int                     `json:"config_id"`
				Separate       bool                    `json:"separate_cursor"`
				Timing         *protocol.CaptureTiming `json:"target_timing"`
				RPC            *float64                `json:"capture_rpc_ms"`
				Session        *float64                `json:"session_rtt_ms"`
				Legacy         *int64                  `json:"rtt_ms"`
				CursorX        *int                    `json:"cursor_image_x"`
				Incremental    bool                    `json:"incremental"`
				Unchanged      bool                    `json:"unchanged"`
				RequestWidth   int                     `json:"req_max_width"`
				RequestQuality int                     `json:"eff_quality"`
				Bytes          int                     `json:"bytes"`
			}
			if err := ws.ReadJSON(&m); err != nil {
				t.Fatal(err)
			}
			switch m.Type {
			case "input_state":
				ordered = m.Window == window
			case "input_ack":
				if !m.OK || m.EventID != 77+acked || m.Seq != 1+acked || m.Window != window {
					t.Fatalf("bad input ack: event=%d seq=%d window=%d", m.EventID, m.Seq, m.Window)
				}
				acked++
			case "desktop_probe":
				if m.Session == nil || *m.Session < 0 {
					t.Fatal("bad session measurement")
				}
				probe = true
			case "error":
				t.Fatal("stream error")
			case "frame_meta":
				if !m.Unchanged {
					kind, data, err := ws.ReadMessage()
					if err != nil || kind != websocket.BinaryMessage || len(data) != m.Bytes || m.Bytes == 0 {
						t.Fatal("unmatched frame payload", err)
					}
				}
				if m.ConfigID != id {
					if index == 0 {
						t.Fatalf("first frame leaked before config: id=%d", m.ConfigID)
					}
					continue
				}
				if !full && (m.RequestWidth != 640 || m.RequestQuality != 70) {
					t.Fatalf("unexpected first capture after config %d: width=%d q=%d", id, m.RequestWidth, m.RequestQuality)
				}
				if m.Timing == nil || m.RPC == nil || m.Legacy == nil || m.CursorX == nil || int64(*m.RPC) != *m.Legacy || m.Separate != enabled {
					t.Fatalf("invalid metadata, config %d", id)
				}
				if m.Timing.QueueUS < 0 || m.Timing.CaptureUS <= 0 || m.Timing.EncodeUS < 0 {
					t.Fatal("invalid capture stages")
				}
				if !full && (m.Incremental || m.Unchanged) {
					t.Fatal("mode switch lacks a full frame")
				}
				if !full {
					// An unmatched up is acknowledged but never passed to the OS by a FIFO peer.
					for i := 0; i < window; i++ {
						if err := ws.WriteJSON(map[string]any{"type": "key", "op": "up", "key": "shift", "event_id": 77 + i}); err != nil {
							t.Fatal(err)
						}
					}
				}
				full = true
			}
		}
	}
	ws.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("desktop stream cleanup timeout")
	}
}

// Exercise a real no-config stream, followed by a late explicit unlimited
// config. The preview must not leak its width or quality into the new stream.
func testPreviewSwitch(t *testing.T, ctrl *controller.Client) {
	manager := controller.NewDesktopStreamManager(false)
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		manager.ServeWS(w, r, ctrl)
	}))
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(12 * time.Second))
	// Metrics alone must not be treated as video settings.
	if err := ws.WriteJSON(map[string]any{"type": "config", "metrics": true}); err != nil {
		t.Fatal(err)
	}
	previews := 0
	for {
		var m struct {
			Type        string `json:"type"`
			Config      int    `json:"config_id"`
			Preview     bool   `json:"preview"`
			ReqWidth    int    `json:"req_max_width"`
			Width       int    `json:"image_width"`
			Quality     int    `json:"eff_quality"`
			Bytes       int    `json:"bytes"`
			Unchanged   bool   `json:"unchanged"`
			Incremental bool   `json:"incremental"`
		}
		if err := ws.ReadJSON(&m); err != nil {
			t.Fatal(err)
		}
		if m.Type == "error" {
			t.Fatal("preview error")
		}
		if m.Type != "frame_meta" {
			continue
		}
		if !m.Unchanged {
			typ, data, err := ws.ReadMessage()
			if err != nil || typ != websocket.BinaryMessage || len(data) != m.Bytes {
				t.Fatal("invalid binary frame", err)
			}
		}
		if m.Config == 0 {
			if !m.Preview || m.ReqWidth > 640 || m.Width > 640 || m.Quality > 50 {
				t.Fatalf("unexpected preview %+v", m)
			}
			previews++
			if previews == 3 {
				if err := ws.WriteJSON(map[string]any{"type": "config", "config_id": 1, "max_bitrate_kbps": 0}); err != nil {
					t.Fatal(err)
				}
			}
			continue
		}
		if m.Config != 1 || m.Preview || m.ReqWidth != 1280 || m.Quality != 70 || m.Unchanged || m.Incremental {
			t.Fatalf("bad first configured frame %+v", m)
		}
		break
	}
	ws.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("preview shutdown stalled")
	}
}
