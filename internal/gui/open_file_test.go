package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenLocalFileAllowlist(t *testing.T) {
	dir := t.TempDir()
	doneFile := filepath.Join(dir, "report.txt")
	otherFile := filepath.Join(dir, "secret.txt")
	pendingFile := filepath.Join(dir, "partial.txt")
	for _, p := range []string{doneFile, otherFile, pendingFile} {
		if err := os.WriteFile(p, []byte("hello"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	app := New(Options{NoOpen: true, NoAutoExit: true})
	app.downloads = []*downloadEntry{
		{task: DownloadTask{ID: "d1", Name: "report.txt", LocalPath: doneFile, Status: "done"}},
		{task: DownloadTask{ID: "d2", Name: "partial.txt", LocalPath: pendingFile, Status: "downloading"}},
	}

	if got, ok := app.resolveAllowedLocalOpenFile(doneFile); !ok || got != doneFile {
		t.Fatalf("expected completed download to be allowed, got (%q, %v)", got, ok)
	}
	if _, ok := app.resolveAllowedLocalOpenFile(pendingFile); ok {
		t.Fatal("in-progress download must not be allowed to open")
	}
	if _, ok := app.resolveAllowedLocalOpenFile(otherFile); ok {
		t.Fatal("untracked local file must not be allowed to open")
	}

	// Verify HTTP handler rejects untracked paths with 403 and rejects GET with 405.
	h := app.handler()
	body, _ := json.Marshal(map[string]string{"path": otherFile})
	req := httptest.NewRequest(http.MethodPost, "/api/local/open-file", bytes.NewReader(body))
	req.Header.Set("X-AgentRelay-Token", app.token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("untracked path status = %d, want 403", rec.Code)
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/api/local/open-file", nil)
	reqGet.Header.Set("X-AgentRelay-Token", app.token)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", recGet.Code)
	}
}
