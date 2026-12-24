package relay_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/protocol"
	"agentrelay/internal/relay"
)

func TestEndToEndPairingExecAndFileTransfer(t *testing.T) {
	srv := relay.New(relay.Config{ServerKey: "test-secret"})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http")
	root := t.TempDir()

	ag, err := agent.New(agent.Config{
		ServerURL:     wsURL,
		ServerKey:     "test-secret",
		RootDir:       root,
		NoInteractive: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = ag.Run(ctx)
	}()

	// Wait for pairing ID and auth hash to be registered on relay.
	deadline := time.Now().Add(5 * time.Second)
	for !ag.Ready() && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if !ag.Ready() {
		t.Fatal("agent failed to register and become ready with relay")
	}

	ctrl := controller.New()
	defer ctrl.Close()

	// Wrong code must fail.
	if _, err := ctrl.Connect(ctx, controller.Profile{
		Server:     wsURL,
		ServerKey:  "test-secret",
		DeviceID:   protocol.FormatDeviceID(ag.DeviceID()),
		AccessCode: "BADCODE1",
	}); err == nil {
		t.Fatal("expected pairing with wrong access code to fail")
	}

	// Formatted valid ID + code must succeed.
	target, err := ctrl.Connect(ctx, controller.Profile{
		Server:     wsURL,
		ServerKey:  "test-secret",
		DeviceID:   protocol.FormatDeviceID(ag.DeviceID()),
		AccessCode: protocol.FormatAccessCode(ag.AccessCode()),
	})
	if err != nil {
		t.Fatalf("pair failed: %v", err)
	}
	if target.DeviceID != ag.DeviceID() {
		t.Fatalf("device id mismatch: got %s want %s", target.DeviceID, ag.DeviceID())
	}

	// SysInfo
	info, err := ctrl.SysInfo(ctx)
	if err != nil {
		t.Fatalf("sysinfo failed: %v", err)
	}
	if info.RootDir == "" {
		t.Fatal("expected sandbox root dir in sysinfo")
	}

	// The file root must disable the shell even for a direct RPC client.
	if !info.FilesOnly {
		t.Fatal("rooted host advertised command execution")
	}
	if _, err := ctrl.Exec(ctx, protocol.ExecReq{Command: "echo agentrelay-ok"}); err == nil || !strings.Contains(err.Error(), "禁止执行") {
		t.Fatalf("rooted exec: %v", err)
	}

	// Write / Read / List / Stat / Mkdir
	if _, err := ctrl.Mkdir(ctx, "sub/dir"); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if _, err := ctrl.WriteFile(ctx, protocol.WriteFileReq{
		Path:    "sub/dir/note.txt",
		Content: "测试中文写入\nline2",
	}); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	readResp, err := ctrl.ReadFile(ctx, protocol.ReadFileReq{Path: "sub/dir/note.txt"})
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if readResp.Content != "测试中文写入\nline2" {
		t.Fatalf("read content mismatch: %q", readResp.Content)
	}
	lsResp, err := ctrl.ListDir(ctx, "sub/dir")
	if err != nil || len(lsResp.Entries) != 1 || lsResp.Entries[0].Name != "note.txt" {
		t.Fatalf("unexpected list_dir: resp=%+v err=%v", lsResp, err)
	}

	// Binary multi-chunk upload & download (640 KiB > 256 KiB chunk size)
	payload := make([]byte, 640*1024)
	if _, err := rand.Read(payload); err != nil {
		t.Fatal(err)
	}
	localSrc := filepath.Join(t.TempDir(), "src.bin")
	if err := os.WriteFile(localSrc, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	upResp, err := ctrl.UploadFile(ctx, localSrc, "bin/data.bin")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	if upResp.Size != int64(len(payload)) {
		t.Fatalf("upload size mismatch: got %d want %d", upResp.Size, len(payload))
	}

	localDst := filepath.Join(t.TempDir(), "dst.bin")
	dlResp, err := ctrl.DownloadFile(ctx, "bin/data.bin", localDst)
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	if dlResp.SHA256 != upResp.SHA256 {
		t.Fatalf("sha256 mismatch: up=%s dl=%s", upResp.SHA256, dlResp.SHA256)
	}
	gotBytes, err := os.ReadFile(localDst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatal("downloaded binary payload differs from uploaded payload")
	}

	// Delete (permanent in test so developer Recycle Bin stays clean)
	delResp, err := ctrl.DeleteWithOptions(ctx, protocol.DeleteReq{
		Path:      "bin",
		Recursive: true,
		Permanent: true,
	})
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if delResp.Trashed {
		t.Fatalf("expected permanent delete not to report trashed=true")
	}
	st, err := ctrl.Stat(ctx, "bin/data.bin")
	if err != nil || st.Exists {
		t.Fatalf("expected deleted file not to exist: %+v err=%v", st, err)
	}

	// Verify target kick triggers controller disconnect callback with clear notice.
	reasonCh := make(chan string, 1)
	ctrl.SetOnDisconnect(func(reason string) {
		reasonCh <- reason
	})
	ag.Kick()
	select {
	case reason := <-reasonCh:
		if !strings.Contains(reason, "解除") {
			t.Fatalf("expected localized disconnect notice, got %q", reason)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("expected controller disconnect callback when target kicks")
	}
}

func TestPinnedTLSAndHostPermissions(t *testing.T) {
	ts := httptest.NewTLSServer(relay.New(relay.Config{}).Handler())
	defer ts.Close()
	pin := fmt.Sprintf("%x", sha256.Sum256(ts.Certificate().Raw))
	for _, tc := range []struct {
		name                string
		filesOnly, readOnly bool
	}{
		{"full", false, false}, {"files", true, false}, {"readonly", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ag, err := agent.New(agent.Config{ServerURL: ts.URL, TLSPin: pin, NoInteractive: true, FilesOnly: tc.filesOnly, ReadOnly: tc.readOnly, ProxyMode: "direct"})
			if err != nil {
				t.Fatal(err)
			}
			ag.SetOutput(io.Discard)
			defer ag.Stop()
			go ag.Run(ctx)
			for i := 0; i < 200 && !ag.Ready(); i++ {
				time.Sleep(20 * time.Millisecond)
			}
			if !ag.Ready() {
				t.Fatal(ag.Snapshot().LastError)
			}
			c := controller.New()
			defer c.Close()
			p := controller.Profile{Server: ts.URL, ProxyMode: "direct", DeviceID: ag.DeviceID(), AccessCode: ag.AccessCode(), TLSPin: strings.Repeat("0", 64)}
			if _, err := c.Connect(ctx, p); err == nil || !strings.Contains(err.Error(), "指纹") {
				t.Fatalf("wrong pin: %v", err)
			}
			p.TLSPin = pin
			if _, err := c.Connect(ctx, p); err != nil {
				t.Fatal(err)
			}
			info, err := c.SysInfo(ctx)
			if err != nil || info.FilesOnly != (tc.readOnly || tc.filesOnly) || info.ReadOnly != tc.readOnly {
				t.Fatalf("sysinfo: %+v %v", info, err)
			}
			resp, err := c.Exec(ctx, protocol.ExecReq{Command: "echo agentrelay-ok"})
			if tc.filesOnly || tc.readOnly {
				if err == nil {
					t.Fatal("command allowed")
				}
			} else if err != nil || resp.ExitCode != 0 || !strings.Contains(resp.Stdout, "agentrelay-ok") {
				t.Fatalf("full control: %+v %v", resp, err)
			}
			path := filepath.Join(t.TempDir(), "edit.txt")
			_, err = c.WriteFile(ctx, protocol.WriteFileReq{Path: path, Content: "test"})
			if (err != nil) != tc.readOnly {
				t.Fatalf("write: %v", err)
			}
		})
	}
}
