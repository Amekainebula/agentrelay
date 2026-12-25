package mobilebridge

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestMobileBridgeAuthCORSAndWS(t *testing.T) {
	dir := t.TempDir()
	b := New(Config{DefaultDownloadDir: dir})
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	// Unauthenticated request rejected.
	resp, err := http.Get(srv.URL + "/api/status")
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got resp=%v err=%v", resp, err)
	}
	_ = resp.Body.Close()

	// WebView file:// ("null") preflight allowed, untrusted origin rejected.
	optReq, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/status", nil)
	optReq.Header.Set("Origin", "null")
	optResp, err := http.DefaultClient.Do(optReq)
	if err != nil || optResp.StatusCode != http.StatusNoContent || optResp.Header.Get("Access-Control-Allow-Origin") != "null" {
		t.Fatalf("expected null origin preflight 204, got %v err=%v", optResp, err)
	}
	_ = optResp.Body.Close()

	badOpt, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/status", nil)
	badOpt.Header.Set("Origin", "https://evil.example")
	badResp, err := http.DefaultClient.Do(badOpt)
	if err != nil || badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected untrusted origin 403, got %v err=%v", badResp, err)
	}
	_ = badResp.Body.Close()

	// Authenticated status returns connected=false.
	stReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/status", nil)
	stReq.Header.Set("X-AgentRelay-Token", b.Token())
	stResp, err := http.DefaultClient.Do(stReq)
	if err != nil || stResp.StatusCode != http.StatusOK {
		t.Fatalf("status failed: %v err=%v", stResp, err)
	}
	var st map[string]any
	_ = json.NewDecoder(stResp.Body).Decode(&st)
	_ = stResp.Body.Close()
	if st["connected"] != false {
		t.Fatalf("expected connected=false, got %+v", st)
	}

	// Authenticated WS from Origin: null returns structured disconnected error.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/desktop/ws?token=" + b.Token()
	hdr := http.Header{"Origin": {"null"}}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("authorized mobile ws dial failed: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var wsMsg map[string]any
	if err := conn.ReadJSON(&wsMsg); err != nil {
		t.Fatalf("read ws error msg: %v", err)
	}
	if wsMsg["type"] != "error" || wsMsg["code"] != "disconnected" {
		t.Fatalf("unexpected ws message: %+v", wsMsg)
	}
}

func TestUniqueLocalPathAndRemoteJoin(t *testing.T) {
	dir := t.TempDir()
	p1 := uniqueLocalPath(dir, "report.pdf")
	if filepath.Base(p1) != "report.pdf" {
		t.Fatalf("unexpected p1: %s", p1)
	}
	if err := os.WriteFile(p1, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p2 := uniqueLocalPath(dir, "report.pdf")
	if filepath.Base(p2) != "report (1).pdf" {
		t.Fatalf("unexpected collision path: %s", p2)
	}

	if got := joinRemotePath(`C:\Users\Demo`, "a.txt"); got != `C:\Users\Demo\a.txt` {
		t.Fatalf("windows join = %q", got)
	}
	if got := joinRemotePath("/home/user", "a.txt"); got != "/home/user/a.txt" {
		t.Fatalf("unix join = %q", got)
	}
	if got := remoteBaseName(`C:\Users\Demo\photo.png`); got != "photo.png" {
		t.Fatalf("remoteBaseName = %q", got)
	}

	// Ensure invalid connect body returns 400.
	b := New(Config{TempDir: dir})
	tf, err := b.createTempUploadFile()
	if err != nil {
		t.Fatalf("createTempUploadFile failed: %v", err)
	}
	if filepath.Dir(tf.Name()) != dir {
		t.Fatalf("expected temp upload file inside %q, got %q", dir, tf.Name())
	}
	_ = tf.Close()
	_ = os.Remove(tf.Name())
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/connect", bytes.NewBufferString(`{"id":"123"}`))
	req.Header.Set("X-AgentRelay-Token", b.Token())
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on missing server, got %v err=%v", resp, err)
	}
	_ = resp.Body.Close()
}
