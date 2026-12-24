package gui

import (
	"agentrelay/internal/controller"
	"agentrelay/internal/relay"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestGrantScopeLifetimeAndConsumption(t *testing.T) {
	a := testGUI(t)
	srv := httptest.NewServer(a.handler())
	defer srv.Close()
	const server = "wss://relay.invalid"
	issue := func() string {
		body, _ := json.Marshal(map[string]string{"server": server, "id": "123456789", "code": "ABCD1234"})
		req, _ := http.NewRequest("POST", srv.URL+"/api/mcp/grant", bytes.NewReader(body))
		req.Header.Set("X-AgentRelay-Token", a.token)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || bytes.Contains(b, []byte("ABCD1234")) {
			t.Fatal("grant exposed secrets or failed")
		}
		var r struct{ Authorization string }
		if json.Unmarshal(b, &r) != nil {
			t.Fatal("grant malformed")
		}
		_, token, _ := strings.Cut(r.Authorization, ":")
		return token
	}
	redeem := func(token, relay string) bool {
		req, _ := http.NewRequest("POST", srv.URL+"/api/mcp/redeem", strings.NewReader(`{"server":"`+relay+`","nonce":"test"}`))
		req.Header.Set("X-AgentRelay-Grant", token)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Error(err)
			return false
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if bytes.Contains(b, []byte("ABCD1234")) {
			t.Error("code leaked")
		}
		return res.StatusCode == 200
	}
	token := issue()
	if redeem(token, "wss://other.invalid") {
		t.Fatal("wrong relay")
	}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 8 {
		wg.Go(func() {
			if redeem(token, server) {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("consumed %d times", wins.Load())
	}
	token = issue()
	requestGUI(t, a, "/api/mcp/revoke", nil, 200)
	if redeem(token, server) {
		t.Fatal("revoked")
	}
	token = issue()
	a.mu.Lock()
	a.grant.until = time.Now().Add(-time.Second)
	a.mu.Unlock()
	if redeem(token, server) {
		t.Fatal("expired")
	}
	requestGUI(t, a, "/api/mcp/revoke", nil, 200)
}

func TestKickStateAndConfirmation(t *testing.T) {
	for _, static := range []bool{true, false} {
		t.Run(strconv.FormatBool(static), func(t *testing.T) {
			a := testGUI(t)
			srv := httptest.NewServer(relay.New(relay.Config{}).Handler())
			defer srv.Close()
			a.settings.Server = srv.URL
			a.settings.RequireConfirm = true
			if static {
				a.settings.StaticCode = "ABCD1234"
			}
			if err := a.startAgent(); err != nil {
				t.Fatal(err)
			}
			ag := a.agentClient
			wait := func(fn func() bool) {
				t.Helper()
				for i := 0; i < 400; i++ {
					if fn() {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatal("state timeout")
			}
			wait(ag.Ready)
			before := ag.Snapshot()
			if static {
				requestGUI(t, a, "/api/agent/refresh", nil, 409)
			}
			c := controller.New()
			defer c.Close()
			done := make(chan error, 1)
			var waiting atomic.Bool
			go func() {
				_, err := c.ConnectWithStatus(t.Context(), controller.Profile{Server: srv.URL, DeviceID: before.DeviceID, AccessCode: before.AccessCode, ProxyMode: "direct"}, waiting.Store)
				done <- err
			}()
			wait(func() bool { return waiting.Load() && ag.Snapshot().PendingConfirm != nil })
			ag.RespondConfirm(true)
			if err := <-done; err != nil || waiting.Load() {
				t.Fatal("confirmation", err)
			}
			wait(func() bool { return ag.Snapshot().Paired != "" })
			raw := requestGUI(t, a, "/api/agent/kick", nil, 200)
			var result struct {
				Rotated bool `json:"code_rotated"`
			}
			if json.Unmarshal(raw, &result) != nil || result.Rotated == static || !ag.Ready() || ag.Snapshot().Paired != "" || (before.AccessCode == ag.AccessCode()) != static {
				t.Fatal("wrong kick outcome")
			}
		})
	}
}

func TestCoalescedState(t *testing.T) {
	a := testGUI(t)
	ch := make(chan struct{}, 1)
	a.sseClients[ch] = struct{}{}
	a.uploads = []*uploadEntry{{task: UploadTask{ID: "a", Status: "uploading"}}, {task: UploadTask{ID: "b", Status: "queued"}}}
	for i := range 40 {
		a.history = append(a.history, controller.MCPEvent{ID: int64(i + 1), Stdout: strings.Repeat("x", 8192)})
	}
	before := a.buildState()
	for i := range 500 {
		a.uploads[0].task.Sent = int64(i)
		a.broadcastState()
	}
	a.uploads[0].task.Status = "done"
	a.broadcastState()
	if len(ch) != 1 {
		t.Fatal("lost wakeup")
	}
	<-ch
	end := a.buildState()
	data, err := json.Marshal(stateDelta(before, end))
	if err != nil || len(data) > 450 || !bytes.Contains(data, []byte("done")) || bytes.Contains(data, []byte("mcp_events")) {
		t.Fatalf("delta %d: %.80s", len(data), data)
	}
	t.Logf("progress delta %d bytes", len(data))
	a.history = append(a.history[1:], controller.MCPEvent{ID: 41, Cmd: "new"})
	data, err = json.Marshal(stateDelta(end, a.buildState()))
	if err != nil || !bytes.Contains(data, []byte("new")) || len(data) > 600 {
		t.Fatalf("history delta %d bytes", len(data))
	}
}

func TestProtectedProfile(t *testing.T) {
	a := testGUI(t)
	s := a.settings
	s.Server = "wss://local.invalid"
	s.StaticCode = "TESTONLY"
	s.ServerKey = "test-only-secret"
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	p := DesktopProfile(s.Server)
	if p.ServerKey != s.ServerKey || p.AccessCode != "" || DesktopProfile("wss://other.invalid").ServerKey != "" {
		t.Fatal("desktop scope")
	}
	p.AccessCode = s.StaticCode
	if err := controller.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	path, _ := controller.ConfigPath()
	check := func(path string) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil || bytes.Contains(raw, []byte(s.ServerKey)) || bytes.Contains(raw, []byte(s.StaticCode)) || !bytes.Contains(raw, []byte("protected_credentials")) {
			t.Fatal("plaintext stored", err)
		}
	}
	check(settingsPath())
	check(path)
	raw, _ := json.Marshal(p)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := controller.LoadProfile(); err != nil || got != p {
		t.Fatal("migration", err)
	}
	check(path)
}

func BenchmarkProgressWithHistory(b *testing.B) {
	for _, count := range []int{0, 110} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			root := b.TempDir()
			for _, name := range []string{"USERPROFILE", "HOME", "APPDATA", "XDG_CONFIG_HOME"} {
				b.Setenv(name, root)
			}
			var history bytes.Buffer
			for i := range count {
				json.NewEncoder(&history).Encode(controller.MCPEvent{ID: int64(i + 1), Kind: "exec", Stdout: strings.Repeat("x", 8192)})
			}
			if err := os.MkdirAll(root+"/AgentRelay", 0700); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(controller.MCPHistoryPath(), history.Bytes(), 0600); err != nil {
				b.Fatal(err)
			}
			a := New(Options{NoAutoExit: true})
			a.uploads = []*uploadEntry{{task: UploadTask{ID: "a", Status: "uploading"}}}
			prev := a.buildState()
			var data []byte
			for b.Loop() {
				a.uploads[0].task.Sent++
				next := a.buildState()
				data, _ = json.Marshal(map[string]any{"delta": stateDelta(prev, next)})
				prev = next
			}
			b.ReportMetric(float64(len(data)), "B/event")
		})
	}
}

// Real MCP stdio exchange against the local desktop and an isolated relay.
func TestMCPDesktopGrant(t *testing.T) {
	a := testGUI(t)
	relaySrv := httptest.NewServer(relay.New(relay.Config{ServerKey: "local-key"}).Handler())
	defer relaySrv.Close()
	a.settings.Server = relaySrv.URL
	a.settings.ServerKey = "local-key"
	a.settings.RequireConfirm = false
	a.settings.ProxyMode = "direct"
	if err := a.startAgent(); err != nil {
		t.Fatal(err)
	}
	ag := a.agentClient
	for i := 0; i < 200 && !ag.Ready(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !ag.Ready() {
		t.Fatal("agent not ready")
	}
	gui := httptest.NewServer(a.handler())
	defer gui.Close()
	body, _ := json.Marshal(map[string]string{"server": relaySrv.URL, "id": ag.DeviceID(), "code": ag.AccessCode()})
	req, _ := http.NewRequest("POST", gui.URL+"/api/mcp/grant", bytes.NewReader(body))
	req.Header.Set("X-AgentRelay-Token", a.token)
	res, err := gui.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var auth map[string]string
	if err = json.NewDecoder(res.Body).Decode(&auth); err != nil || auth["authorization"] == "" {
		t.Fatal("missing authorization")
	}
	input, _ := json.Marshal(map[string]any{"id": 1, "jsonrpc": "2.0", "method": "tools/call", "params": map[string]any{"name": "remote_connect", "arguments": auth}})
	client := controller.NewMCPServer(a.settings.profileFor(relaySrv.URL))
	var output bytes.Buffer
	if err := client.ServeStreams(t.Context(), bytes.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `"isError":false`) || strings.Contains(output.String(), ag.AccessCode()) {
		t.Fatal("handoff unsuccessful or code exposed")
	}
}

func TestRetryQueueScopeAndCleanup(t *testing.T) {
	a := testGUI(t)
	srv := httptest.NewServer(relay.New(relay.Config{}).Handler())
	defer srv.Close()
	root := t.TempDir()
	a.settings.Server = srv.URL
	a.settings.RequireConfirm = false
	a.settings.RootDir = root
	a.settings.ProxyMode = "direct"
	if err := a.startAgent(); err != nil {
		t.Fatal(err)
	}
	ag := a.agentClient
	for i := 0; i < 200 && !ag.Ready(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !ag.Ready() {
		t.Fatal("host offline")
	}
	profile := controller.Profile{Server: srv.URL, DeviceID: ag.DeviceID(), AccessCode: ag.AccessCode(), ProxyMode: "direct"}
	if _, err := a.ctrlClient.Connect(t.Context(), profile); err != nil {
		t.Fatal(err)
	}
	path := root + "/staged"
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	u := &uploadEntry{task: UploadTask{ID: "task", Status: "queued", RemotePath: "done.txt", Size: 7}, tmpPath: path, peer: "different"}
	a.mu.Lock()
	a.uploads = []*uploadEntry{u}
	a.mu.Unlock()
	a.runUploadQueue()
	if !a.uploadSnapshots()[0].Retryable {
		t.Fatal("did not retain queued upload")
	}
	requestGUI(t, a, "/api/ctrl/retry", map[string]string{"id": "task"}, 409)
	a.mu.Lock()
	u.peer = a.ctrlClient.Peer()
	a.mu.Unlock()
	requestGUI(t, a, "/api/ctrl/retry", map[string]string{"id": "task"}, 200)
	for i := 0; i < 300 && a.uploadSnapshots()[0].Status != "done"; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if a.uploadSnapshots()[0].Status != "done" {
		t.Fatal("retry did not complete")
	}
	if data, err := os.ReadFile(root + "/done.txt"); err != nil || string(data) != "fixture" {
		t.Fatal("wrong content", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("temporary file retained")
	}
}
