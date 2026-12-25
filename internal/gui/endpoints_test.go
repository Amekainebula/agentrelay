package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestAllButtonEndpoints(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	app := New(Options{NoOpen: true, NoAutoExit: true})
	srv := httptest.NewServer(app.handler())
	defer srv.Close()

	doReq := func(method, path string, body any) (*http.Response, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, err := http.NewRequest(method, srv.URL+path, &buf)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-AgentRelay-Token", app.token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		return resp, out
	}

	// Auth gate works.
	unauth, err := http.Get(srv.URL + "/api/state")
	if err != nil || unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %v err=%v", unauth, err)
	}
	_ = unauth.Body.Close()

	// Core read/action endpoints.
	for _, tc := range []struct {
		method string
		path   string
		body   any
		want   int
	}{
		{"GET", "/api/state", nil, 200},
		{"POST", "/api/agent/refresh", nil, 409},
		{"POST", "/api/agent/kick", nil, 409},
		{"POST", "/api/agent/desktop/resume", nil, 409},
		{"POST", "/api/agent/logs/clear", nil, 200},
		{"POST", "/api/agent/confirm", map[string]any{"allow": false}, 200},
		{"POST", "/api/ctrl/notice/clear", nil, 200},
		{"POST", "/api/ctrl/cancel", nil, 200},
		{"POST", "/api/ctrl/upload/cancel", map[string]any{"id": "x"}, 200},
		{"POST", "/api/ctrl/upload/remove", map[string]any{"id": "x"}, 200},
		{"POST", "/api/ctrl/upload/clear", nil, 200},
		{"POST", "/api/ctrl/download/cancel", map[string]any{"id": "x"}, 200},
		{"POST", "/api/ctrl/download/remove", map[string]any{"id": "x"}, 200},
		{"POST", "/api/ctrl/download/clear", nil, 200},
		{"POST", "/api/mcp/events/clear", nil, 200},
		{"GET", "/api/mcp/skill", nil, 200},
		{"POST", "/api/mcp/skill/install", map[string]any{"force": true}, 200},
		{"GET", "/api/ime?mode=en", nil, 200},
		{"POST", "/api/ctrl/transfer-window", map[string]any{"window": 4}, 200},
		{"POST", "/api/ctrl/transfer-window", map[string]any{"window": 99}, 400},
		{"POST", "/api/ctrl/download/dir", map[string]any{"path": t.TempDir()}, 200},
		{"POST", "/api/ctrl/download/dir", map[string]any{"path": os.DevNull + "_missing_dir_xyz"}, 400},
		{"POST", "/api/ctrl/download/enqueue", map[string]any{"items": []any{}}, 400},
		{"POST", "/api/ctrl/upload", nil, 400},
	} {
		resp, out := doReq(tc.method, tc.path, tc.body)
		if resp.StatusCode != tc.want {
			t.Errorf("%s %s -> status %d, want %d (body=%v)", tc.method, tc.path, resp.StatusCode, tc.want, out)
		}
	}

	// Verify /api/ctrl/transfer-window updated settings & controller window.
	if app.settings.TransferWindow != 4 || app.ctrlClient.Target().DeviceID != "" {
		if app.settings.TransferWindow != 4 {
			t.Fatalf("expected transfer_window=4, got %d", app.settings.TransferWindow)
		}
	}
	// Reset invalid proxy rejected cleanly.
	resp, _ := doReq("POST", "/api/agent/settings", map[string]any{
		"server":     "wss://example.invalid:9443",
		"proxy_mode": "custom",
		"proxy_url":  "ftp://127.0.0.1:21",
	})
	if resp.StatusCode != 400 {
		t.Fatalf("expected invalid proxy to return 400, got %d", resp.StatusCode)
	}
}
