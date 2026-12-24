package relay_test

import (
	"context"
	"errors"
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

func TestUploadProgressAndCancel(t *testing.T) {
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

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ag.Ready() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ag.Ready() {
		t.Fatal("agent failed to register")
	}

	ctrl := controller.New()
	defer ctrl.Close()
	// Includes pairing and four transfers. The race detector can add substantial time to base64/JSON encoding.
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	if _, err := ctrl.Connect(ctx, controller.Profile{
		Server:     wsBase,
		DeviceID:   ag.DeviceID(),
		AccessCode: ag.AccessCode(),
	}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	ctrl.SetTransferWindow(4)
	// 1. Progress callback reports monotonic chunks ending at total size (8 x 512 KiB parallel chunks).
	src := filepath.Join(t.TempDir(), "progress.bin")
	payload := make([]byte, 4<<20) // 4 MiB = 8 x FastChunkBytes (512 KiB)
	for i := range payload {
		payload[i] = byte((i*31 + 17) % 251)
	}
	if err := os.WriteFile(src, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	var updates []int64
	if _, err := ctrl.UploadFileWithProgress(ctx, src, "ok/progress.bin", func(sent, total int64) {
		if total != int64(len(payload)) {
			t.Errorf("unexpected total: %d != %d", total, len(payload))
		}
		if len(updates) > 0 && sent < updates[len(updates)-1] {
			t.Errorf("progress went backwards: %d < %d", sent, updates[len(updates)-1])
		}
		updates = append(updates, sent)
	}); err != nil {
		t.Fatalf("upload with progress failed: %v", err)
	}
	if len(updates) < 3 || updates[len(updates)-1] != int64(len(payload)) {
		t.Fatalf("expected multi-chunk progress ending at %d, got %v", len(payload), updates)
	}

	// 2. Canceling mid-upload returns canceled error and cleans up target temp file.
	cancelCtx, doCancel := context.WithCancel(context.Background())
	_, err = ctrl.UploadFileWithProgress(cancelCtx, src, "aborted/cancel.bin", func(sent, total int64) {
		if sent > 0 {
			doCancel()
		}
	})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if _, serr := os.Stat(filepath.Join(root, "aborted", "cancel.bin")); !os.IsNotExist(serr) {
		t.Fatalf("aborted file should not be committed, stat err=%v", serr)
	}
	time.Sleep(100 * time.Millisecond)
	leftovers, _ := filepath.Glob(filepath.Join(root, "aborted", ".agentrelay-upload-*"))
	if len(leftovers) > 0 {
		t.Fatalf("expected aborted temp files to be removed, found %v", leftovers)
	}

	// 3. DownloadFileWithProgress reports monotonic progress and cleans up on cancel.
	dlDir := t.TempDir()
	dst := filepath.Join(dlDir, "got.bin")
	var dlUpdates []int64
	if _, err := ctrl.DownloadFileWithProgress(ctx, "ok/progress.bin", dst, func(got, total int64) {
		if total != int64(len(payload)) {
			t.Errorf("unexpected download total: %d != %d", total, len(payload))
		}
		if len(dlUpdates) > 0 && got < dlUpdates[len(dlUpdates)-1] {
			t.Errorf("download progress went backwards: %d < %d", got, dlUpdates[len(dlUpdates)-1])
		}
		dlUpdates = append(dlUpdates, got)
	}); err != nil {
		t.Fatalf("download with progress failed: %v", err)
	}
	if len(dlUpdates) < 3 || dlUpdates[len(dlUpdates)-1] != int64(len(payload)) {
		t.Fatalf("expected multi-chunk download progress ending at %d, got %v", len(payload), dlUpdates)
	}
	gotBytes, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBytes) != len(payload) || string(gotBytes) != string(payload) {
		t.Fatalf("parallel downloaded bytes mismatch (got len=%d, want len=%d)", len(gotBytes), len(payload))
	}

	dlCancelCtx, doDlCancel := context.WithCancel(context.Background())
	abortedDst := filepath.Join(dlDir, "aborted.bin")
	_, err = ctrl.DownloadFileWithProgress(dlCancelCtx, "ok/progress.bin", abortedDst, func(got, total int64) {
		if got > 0 {
			doDlCancel()
		}
	})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected download context.Canceled, got %v", err)
	}
	if _, serr := os.Stat(abortedDst); !os.IsNotExist(serr) {
		t.Fatalf("canceled download should not produce final file, stat err=%v", serr)
	}
	dlLeftovers, _ := filepath.Glob(filepath.Join(dlDir, ".agentrelay-dl-*"))
	if len(dlLeftovers) > 0 {
		t.Fatalf("expected canceled download temp files removed, found %v", dlLeftovers)
	}
}
