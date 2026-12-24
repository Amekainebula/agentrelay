package relay_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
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

func TestBinaryChunkUploadAndDownload(t *testing.T) {
	srv := httptest.NewServer(relay.New(relay.Config{}).Handler())
	defer srv.Close()

	root := t.TempDir()
	ag, err := agent.New(agent.Config{
		ServerURL:     srv.URL,
		RootDir:       root,
		NoInteractive: true,
		ProxyMode:     "direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	ag.SetOutput(io.Discard)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	defer ag.Stop()
	go ag.Run(ctx)

	for range 300 {
		if ag.Ready() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !ag.Ready() {
		t.Fatal("agent not ready")
	}

	c := controller.New()
	defer c.Close()
	target, err := c.Connect(ctx, controller.Profile{
		Server:         srv.URL,
		DeviceID:       ag.DeviceID(),
		AccessCode:     ag.AccessCode(),
		ProxyMode:      "direct",
		TransferWindow: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !target.BinaryFrames {
		t.Fatal("expected relay to negotiate BinaryFrames=true")
	}

	// 1.5 MiB random payload (3 chunks of 512 KiB)
	orig := make([]byte, 3*512*1024+123)
	if _, err := rand.Read(orig); err != nil {
		t.Fatal(err)
	}
	localSrc := filepath.Join(t.TempDir(), "src.bin")
	localDst := filepath.Join(t.TempDir(), "dst.bin")
	if err := os.WriteFile(localSrc, orig, 0600); err != nil {
		t.Fatal(err)
	}

	upRes, err := c.UploadFile(ctx, localSrc, "remote.bin")
	if err != nil {
		t.Fatalf("binary upload failed: %v", err)
	}
	if upRes.Size != int64(len(orig)) {
		t.Fatalf("upload size = %d, want %d", upRes.Size, len(orig))
	}

	// A paused, canceled download must not be reported as successfully verified.
	hold := new(controller.PauseGate)
	hold.SetPaused(true)
	paused, cancelDownload := context.WithCancel(controller.WithPauseGate(ctx, hold))
	started := make(chan struct{}, 1)
	aborted := make(chan error, 1)
	go func() {
		_, err := c.DownloadFileWithProgress(paused, "remote.bin", localDst, func(done, total int64) {
			if done == 0 {
				started <- struct{}{}
			}
		})
		aborted <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		cancelDownload()
		t.Fatal("missing download progress")
	}
	snap := ag.Snapshot()
	cancelDownload()
	if len(snap.Active) != 1 || snap.Active[0].Direction != "send" || snap.Active[0].Size != int64(len(orig)) || snap.Active[0].Bytes != 0 {
		t.Fatalf("invalid pending download: %+v", snap.Active)
	}
	if err := <-aborted; err == nil {
		t.Fatal("canceled download succeeded")
	}
	verifyCount := func() int {
		n := 0
		for _, entry := range ag.Snapshot().Logs {
			if strings.HasPrefix(entry.Message, "DOWNLOAD DONE ") {
				n++
			}
		}
		return n
	}
	if len(ag.Snapshot().Active) != 0 || verifyCount() != 0 {
		t.Fatal("canceled download remained active or reported success")
	}

	dlRes, err := c.DownloadFile(ctx, "remote.bin", localDst)
	if err != nil {
		t.Fatalf("binary download failed: %v", err)
	}
	if len(ag.Snapshot().Active) != 0 || verifyCount() != 1 {
		t.Fatal("expected a single completion after verification")
	}
	if dlRes.SHA256 != upRes.SHA256 {
		t.Fatalf("sha mismatch: dl=%s up=%s", dlRes.SHA256, upRes.SHA256)
	}
	got, err := os.ReadFile(localDst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, orig) {
		t.Fatal("downloaded content mismatch")
	}
}
