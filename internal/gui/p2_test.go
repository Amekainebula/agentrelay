package gui

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestUIListenAddrPriority(t *testing.T) {
	cases := []struct {
		name     string
		explicit string
		saved    int
		want     string
	}{
		{"explicit overrides saved", "127.0.0.1:19999", 18888, "127.0.0.1:19999"},
		{"saved used when explicit empty", "", 18888, "127.0.0.1:18888"},
		{"whitespace explicit falls back to saved", "   ", 18888, "127.0.0.1:18888"},
		{"random loopback when neither set", "", 0, "127.0.0.1:0"},
		{"invalid saved port ignored", "", 80, "127.0.0.1:0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveListenAddr(tc.explicit, tc.saved); got != tc.want {
				t.Fatalf("resolveListenAddr(%q, %d) = %q, want %q", tc.explicit, tc.saved, got, tc.want)
			}
		})
	}

	// End-to-end check: App.Run honors saved ui_port when ListenAddr is empty.
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()

	a := testGUI(t)
	a.settings.UIPort = port
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- a.Run(ctx, Options{NoOpen: true, NoAutoExit: true})
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", port)
	var ok bool
	for range 100 {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			ok = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if !ok {
		t.Fatalf("App.Run did not bind saved ui_port %d", port)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("App.Run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("App.Run did not shut down cleanly")
	}
}

func TestCloseBehaviorChoiceAndRemember(t *testing.T) {
	a := testGUI(t)
	a.nativeMode = true
	if got := a.settings.effectiveCloseBehavior(); got != "ask" {
		t.Fatalf("default close_behavior = %q, want ask", got)
	}
	raw := requestGUI(t, a, "/api/win/close", map[string]any{"action": "tray", "remember": true}, 200)
	if string(raw) == "" {
		t.Fatal("empty response")
	}
	if a.settings.CloseBehavior != "tray" || !a.settings.KeepBackground {
		t.Fatalf("remember tray failed: %+v", a.settings)
	}
	loaded := loadSettings()
	if loaded.effectiveCloseBehavior() != "tray" {
		t.Fatalf("persisted close_behavior = %q, want tray", loaded.effectiveCloseBehavior())
	}
	// Ensure minimizing to tray did not shut down the app.
	time.Sleep(100 * time.Millisecond)
	select {
	case <-a.shutdownCh:
		t.Fatal("tray minimize unexpectedly triggered shutdown")
	default:
	}
}
