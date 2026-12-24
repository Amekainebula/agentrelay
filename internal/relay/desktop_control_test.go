package relay_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http/httptest"
	"runtime"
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
