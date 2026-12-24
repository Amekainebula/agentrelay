package netutil

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func relayHealthURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if strings.HasPrefix(u, "wss://") {
		u = "https://" + strings.TrimPrefix(u, "wss://")
	} else if strings.HasPrefix(u, "ws://") {
		u = "http://" + strings.TrimPrefix(u, "ws://")
	} else if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	u = strings.TrimSuffix(u, "/ws/agent")
	u = strings.TrimSuffix(u, "/ws/ctrl")
	if !strings.HasSuffix(u, "/healthz") {
		u += "/healthz"
	}
	return u
}

// PingRelay uses the same certificate policy for desktop and Android.
func PingRelay(raw, pin string, opts OutboundOptions) map[string]any {
	healthURL := relayHealthURL(raw)
	config, err := RelayTLS(raw, pin)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	tr, err := NewHTTPTransport(opts, config)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error(), "latency_ms": 0}
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := time.Now()
	resp, err := client.Get(healthURL)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error(), "latency_ms": ms}
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	out := map[string]any{
		"ok":         resp.StatusCode == http.StatusOK,
		"status":     resp.StatusCode,
		"latency_ms": ms,
		"url":        healthURL,
	}
	if v, ok := body["online_devices"]; ok {
		out["online_devices"] = v
	}
	if resp.StatusCode != http.StatusOK {
		out["error"] = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return out
}
