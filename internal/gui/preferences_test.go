package gui

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"agentrelay/internal/controller"
	"agentrelay/internal/protocol"
)

func TestAppearanceAndPrivateHistory(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME", "USERPROFILE"} {
		t.Setenv(key, root)
	}
	a := New(Options{NoOpen: true, NoAutoExit: true})
	const server = "wss://relay.invalid/"
	a.settings.Server = server
	a.settings.StaticCode = "TESTCODE"
	a.settings.ServerKey = "private-key"
	if a.prefs.Theme != "system" {
		t.Fatal("theme should default to system")
	}
	app := a.handler()
	request := func(path, body string, authorized bool, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/ui/"+path, strings.NewReader(body))
		if authorized {
			r.Header.Set("X-AgentRelay-Token", a.token)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d", path, w.Code, want)
		}
	}
	request("preferences", `{"theme":"dark"}`, false, 401)
	request("preferences", `{"theme":"invalid"}`, true, 400)
	request("preferences", `{"theme":"dark"}`, true, 200)
	peer := protocol.PairOKPayload{DeviceID: "123456789", Hostname: "laptop"}
	for _, srv := range []string{server, strings.TrimSuffix(server, "/"), "wss://other.invalid"} {
		a.mu.Lock()
		err := a.rememberLocked(srv, peer)
		a.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := a.buildState()["recent"].([]recentDevice); len(got) != 1 || got[0].ID != peer.DeviceID {
		t.Fatalf("relay scoping: %v", got)
	}
	saved := readPreferences()
	if saved.Theme != "dark" || len(saved.Recent) != 2 {
		t.Fatal("persistence or deduplication failed")
	}
	b, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"TESTCODE", "private-key", "relay.invalid", "access_code", "server_key", "static_code"} {
		if strings.Contains(string(b), s) {
			t.Fatal("sensitive data in preferences")
		}
	}
	request("preferences", `{"clear":true}`, true, 200)
	if p := readPreferences(); len(p.Recent) != 0 || p.Theme != "dark" {
		t.Fatal("clear did not preserve theme")
	}
	a.uploads = []*uploadEntry{{task: UploadTask{ID: "upload", Status: "uploading"}, gate: &controller.PauseGate{}}}
	a.downloads = []*downloadEntry{{task: DownloadTask{ID: "download", Status: "downloading"}, gate: &controller.PauseGate{}}}
	request("pause", `{"id":"upload","paused":true}`, false, 401)
	request("pause", `{"id":"stale","paused":true}`, true, 409)
	request("pause", `{"id":"upload","paused":true}`, true, 200)
	request("pause", `{"id":"download","paused":true}`, true, 200)
	if !a.uploads[0].task.Paused || !a.downloads[0].task.Paused {
		t.Fatal("missing pause state")
	}
	request("pause", `{"id":"download","paused":false}`, true, 200)
	if a.downloads[0].task.Paused {
		t.Fatal("resume failed")
	}
}
