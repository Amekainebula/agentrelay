package controller

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"agentrelay/internal/relay"
)

func TestMCPRelaySwitch(t *testing.T) {
	// The new relay accepts only a known explicit key. A missing key must be
	// rejected before device lookup, even if the previous profile used that key.
	ts := httptest.NewServer(relay.New(relay.Config{ServerKey: "example"}).Handler())
	defer ts.Close()
	m := NewMCPServer(Profile{Server: "wss://example.invalid", ServerKey: "example", TLSPin: strings.Repeat("a", 64), ProxyMode: "direct"})
	defer m.client.Close()
	args := map[string]any{"id": "123456789", "code": "TESTTEST", "server": ts.URL}
	expect := func(reason string) {
		t.Helper()
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		msg, failed := m.callTool(context.Background(), "remote_connect", raw)
		if !failed || !strings.Contains(msg, reason) {
			t.Fatalf("want %q, got %q", reason, msg)
		}
	}
	expect("invalid server key")
	args["server_key"] = "example"
	expect("offline")
	args["insecure_tls"] = true
	expect("tls_pin")
}
