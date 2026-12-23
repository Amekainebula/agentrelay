package gui

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/relay"
)

func TestSanitizeRelUploadPath(t *testing.T) {
	cases := map[string]string{
		"":                        "",
		"dir/sub/file.txt":        "dir/sub/file.txt",
		`dir\sub\file.txt`:        "dir/sub/file.txt",
		"../../etc/passwd":        "etc/passwd",
		"/abs/./a/../b/c.txt":     "abs/a/b/c.txt",
	}
	for in, want := range cases {
		if got := sanitizeRelUploadPath(in); got != want {
			t.Errorf("sanitizeRelUploadPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDeleteUploadedFileGuardAndPermanentDelete(t *testing.T) {
	srv := relay.New(relay.Config{})
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()
	wsBase := "ws" + strings.TrimPrefix(httpSrv.URL, "http")

	root := t.TempDir()
	ag, err := agent.New(agent.Config{
		ServerURL:     wsBase,
		RootDir:       root,
		NoInteractive: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	actx, acancel := context.WithCancel(context.Background())
	defer acancel()
	go ag.Run(actx)
	for i := 0; i < 100 && !ag.Ready(); i++ {
		time.Sleep(25 * time.Millisecond)
	}
	if !ag.Ready() {
		t.Fatal("agent failed to register")
	}

	app := New(Options{NoOpen: true, NoAutoExit: true})
	defer app.ctrlClient.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	target, err := app.ctrlClient.Connect(ctx, controller.Profile{
		Server:     wsBase,
		DeviceID:   ag.DeviceID(),
		AccessCode: ag.AccessCode(),
	})
	if err != nil {
		t.Fatal(err)
	}
	app.mu.Lock()
	app.ctrlLastID = target.DeviceID
	app.mu.Unlock()

	// Create a file and register it as a completed upload from this session.
	uploaded := filepath.Join(root, "up.txt")
	if err := os.WriteFile(uploaded, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.mu.Lock()
	app.uploads = append(app.uploads, &uploadEntry{
		task: UploadTask{
			ID:         "u1",
			TargetID:   target.DeviceID,
			Name:       "up.txt",
			RemotePath: "up.txt",
			Size:       5,
			Sent:       5,
			Percent:    100,
			Status:     "done",
		},
	}, &uploadEntry{
		task: UploadTask{
			ID:         "u2",
			TargetID:   "999999999", // different device
			Name:       "other.txt",
			RemotePath: "other.txt",
			Status:     "done",
		},
	})
	app.mu.Unlock()

	// Reject deleting record belonging to a different target device.
	if _, err := app.deleteUploadedFile(ctx, "u2"); err == nil {
		t.Fatal("expected deleteUploadedFile to reject mismatched target device")
	}
	// Reject deleting unknown upload id.
	if _, err := app.deleteUploadedFile(ctx, "nonexistent"); err == nil {
		t.Fatal("expected deleteUploadedFile to reject unknown id")
	}
	// Allow permanently deleting matching uploaded file.
	if alreadyGone, err := app.deleteUploadedFile(ctx, "u1"); err != nil || alreadyGone {
		t.Fatalf("deleteUploadedFile(u1) failed: alreadyGone=%v err=%v", alreadyGone, err)
	}
	if _, err := os.Stat(uploaded); !os.IsNotExist(err) {
		t.Fatalf("expected uploaded file to be deleted, stat err=%v", err)
	}
	snaps := app.uploadSnapshots()
	var gotStatus string
	for _, s := range snaps {
		if s.ID == "u1" {
			gotStatus = s.Status
		}
	}
	if gotStatus != "deleted" {
		t.Fatalf("expected status=deleted, got %q", gotStatus)
	}

	// Already-deleted remote file flips cleanly to deleted with alreadyGone=true.
	app.mu.Lock()
	app.uploads = append(app.uploads, &uploadEntry{
		task: UploadTask{
			ID:         "u3",
			TargetID:   target.DeviceID,
			Name:       "gone.txt",
			RemotePath: "gone.txt",
			Status:     "done",
		},
	})
	app.mu.Unlock()
	if alreadyGone, err := app.deleteUploadedFile(ctx, "u3"); err != nil || !alreadyGone {
		t.Fatalf("expected alreadyGone=true err=nil for missing remote file, got %v %v", alreadyGone, err)
	}
	if !app.removeUploadRecord("u3") {
		t.Fatal("expected removeUploadRecord to remove finished record u3")
	}
}

func TestBuildAgentTransfersMarksDeleted(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "alive.txt")
	if err := os.WriteFile(existing, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	trashed := filepath.Join(dir, "trashed.txt")
	if err := os.WriteFile(trashed, []byte("bye"), 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "gone.txt") // does not exist on disk

	logs := []agent.LogEntry{
		{Time: "10:00:01", Kind: "UPLOAD", Message: "UPLOAD DONE " + existing + " (2 bytes)"},
		{Time: "10:00:02", Kind: "UPLOAD", Message: "UPLOAD DONE " + trashed + " (3 bytes)"},
		{Time: "10:00:03", Kind: "UPLOAD", Message: "UPLOAD DONE " + gone + " (4 bytes)"},
		{Time: "10:00:04", Kind: "DELETE", Message: "DELETE [回收站] " + trashed + " (recursive=false)"},
	}
	tx := buildAgentTransfers(logs)
	byName := map[string]AgentTransfer{}
	for _, it := range tx {
		byName[it.Name] = it
	}
	if byName["alive.txt"].Deleted {
		t.Fatalf("alive.txt should not be marked deleted: %+v", byName["alive.txt"])
	}
	if !byName["trashed.txt"].Deleted || byName["trashed.txt"].DeleteMode != "回收站" {
		t.Fatalf("trashed.txt expected deleted/回收站: %+v", byName["trashed.txt"])
	}
	if !byName["gone.txt"].Deleted {
		t.Fatalf("gone.txt missing on disk should be marked deleted: %+v", byName["gone.txt"])
	}
}

func TestUniqueLocalPathAndDownloadScan(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "demo.txt")
	if got := uniqueLocalPath(orig); got != orig {
		t.Fatalf("expected %q when missing, got %q", orig, got)
	}
	if err := os.WriteFile(orig, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "demo (1).txt")
	if got := uniqueLocalPath(orig); got != want {
		t.Fatalf("expected %q when collision exists, got %q", want, got)
	}
}
