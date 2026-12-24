package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/protocol"
	"agentrelay/internal/relay"
)

func testGUI(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	// Keep Unix tests independent of the login session and the real OS keyring.
	if runtime.GOOS != "windows" {
		tool := filepath.Join(root, "secret-tool")
		if err := os.WriteFile(tool, []byte(`#!/bin/sh
case "$1" in
 store) cat > "$HOME/key-$4" ;;
 lookup) cat "$HOME/key-$3" ;;
 clear) rm -f "$HOME/key-$3" ;;
 *) exit 1 ;;
esac
`), 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	}
	app := New(Options{NoOpen: true, NoAutoExit: true})
	t.Cleanup(func() { app.ctrlClient.Close(); app.stopAgent() })
	return app
}

func requestGUI(t *testing.T, a *App, path string, body any, status int) []byte {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", path, bytes.NewReader(data))
	req.Header.Set("X-AgentRelay-Token", a.token)
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("%s returned %d: %.200s", path, w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}

func TestPauseAndRelaySettings(t *testing.T) {
	ts := httptest.NewServer(relay.New(relay.Config{}).Handler())
	defer ts.Close()
	a := testGUI(t)
	if a.settings.AutoStart || a.settings.AllowExec || !a.settings.RequireConfirm {
		t.Fatal("unsafe new settings")
	}
	s := a.settings
	s.Server = ts.URL
	s.AutoStart = true
	s.RequireConfirm = false
	s.ServerKey = "test-only"
	requestGUI(t, a, "/api/agent/settings", s, 200)
	if a.buildState()["agent_running"] != false || loadSettings().RequireConfirm {
		t.Fatal("saving started host or changed confirmation")
	}
	requestGUI(t, a, "/api/agent/start", nil, 200)
	if a.buildState()["agent_running"] != true {
		t.Fatal("host did not start")
	}
	requestGUI(t, a, "/api/agent/stop", nil, 200)
	s = loadSettings()
	if s.AutoStart {
		t.Fatal("pause not persisted")
	}
	s.RequireConfirm = true
	s.ProxyMode = "direct"
	s.AllowExec = true
	s.RootDir = t.TempDir()
	requestGUI(t, a, "/api/agent/settings", s, 200)
	if a.buildState()["agent_running"] != false || loadSettings().AutoStart || loadSettings().AllowExec {
		t.Fatal("settings undid pause or root restriction")
	}
	s.Server = "wss://new.invalid"
	requestGUI(t, a, "/api/agent/settings", s, 400)
	if loadSettings().Server != ts.URL {
		t.Fatal("rejected profile was saved")
	}
	s.ServerKey = ""
	s.TLSPin = "invalid"
	requestGUI(t, a, "/api/agent/settings", s, 400)
	s.TLSPin = strings.Repeat("b", 64)
	s.ServerKey = "distinct"
	requestGUI(t, a, "/api/agent/settings", s, 200)
	p := loadSettings().profileFor(ts.URL)
	if p.TLSPin != "" || p.ServerKey != "" {
		t.Fatal("inherited key or pin on temporary switch")
	}
}

func TestEditorIntegrity(t *testing.T) {
	ts := httptest.NewServer(relay.New(relay.Config{}).Handler())
	defer ts.Close()
	root := t.TempDir()
	ag, err := agent.New(agent.Config{ServerURL: ts.URL, RootDir: root, NoInteractive: true, ProxyMode: "direct"})
	if err != nil {
		t.Fatal(err)
	}
	ag.SetOutput(io.Discard)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	defer ag.Stop()
	go ag.Run(ctx)
	for i := 0; i < 200 && !ag.Ready(); i++ {
		time.Sleep(time.Millisecond * 20)
	}
	if !ag.Ready() {
		t.Fatal("agent not ready")
	}
	a := testGUI(t)
	if _, err := a.ctrlClient.Connect(ctx, controller.Profile{Server: ts.URL, DeviceID: ag.DeviceID(), AccessCode: ag.AccessCode(), ProxyMode: "direct"}); err != nil {
		t.Fatal(err)
	}
	const path = "edit.txt"
	full := filepath.Join(root, path)
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(full, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		if data, err := os.ReadFile(full); err != nil || string(data) != want {
			t.Fatalf("file changed unexpectedly: %d %v", len(data), err)
		}
	}
	for _, size := range []int{0, protocol.MaxReadLimitBytes - 1, protocol.MaxReadLimitBytes, protocol.MaxReadLimitBytes + 1, 1200004} {
		original := strings.Repeat("a", size)
		write(original)
		var read protocol.ReadFileResp
		if err := json.Unmarshal(requestGUI(t, a, "/api/ctrl/read?path="+path, nil, 200), &read); err != nil {
			t.Fatal(err)
		}
		edit := protocol.WriteFileReq{Path: path, Content: "saved", ExpectedRevision: read.Revision}
		if size > protocol.MaxReadLimitBytes {
			if read.EOF || read.Revision != "" {
				t.Fatal("partial read was editable")
			}
			requestGUI(t, a, "/api/ctrl/write", edit, 400)
			check(original)
			continue
		}
		if !read.EOF || read.Revision == "" {
			t.Fatal("complete text not editable")
		}
		requestGUI(t, a, "/api/ctrl/write", edit, 200)
		check("saved")
		write("external change")
		requestGUI(t, a, "/api/ctrl/write", edit, 400)
		check("external change")
	}
}
