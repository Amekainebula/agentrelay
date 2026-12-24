package relay_test

import (
	"agentrelay/internal/agent"
	"agentrelay/internal/controller"
	"agentrelay/internal/relay"
	"bytes"
	"context"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReconnectResume(t *testing.T) {
	srv := httptest.NewServer(relay.New(relay.Config{}).Handler())
	defer srv.Close()
	root := t.TempDir()
	ag, err := agent.New(agent.Config{ServerURL: srv.URL, RootDir: root, NoInteractive: true, ProxyMode: "direct"})
	if err != nil {
		t.Fatal(err)
	}
	ag.SetOutput(io.Discard)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	defer ag.Stop()
	go ag.Run(ctx)
	wait := func(test func() bool) {
		t.Helper()
		for i := 0; i < 300; i++ {
			if test() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("state timeout")
	}
	wait(ag.Ready)
	c := controller.New()
	defer c.Close()
	defer c.ForgetTransfers("")
	connect := func() {
		t.Helper()
		wait(func() bool { return ag.Snapshot().Paired == "" })
		_, err := c.Connect(ctx, controller.Profile{Server: srv.URL, DeviceID: ag.DeviceID(), AccessCode: ag.AccessCode(), ProxyMode: "direct", TransferWindow: 1})
		if err != nil {
			t.Fatal(err)
		}
		wait(func() bool { return ag.Snapshot().Paired != "" })
	}
	connect()
	original := bytes.Repeat([]byte("source"), 320000)
	remote := "fixture.bin"
	local := filepath.Join(t.TempDir(), "fixture.bin")
	put := func(path string, data []byte) {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, upload := range []bool{true, false} {
		for _, change := range []bool{false, true} {
			source, dest := local, filepath.Join(root, remote)
			if !upload {
				source, dest = dest, source
			}
			put(source, original)
			put(dest, []byte("old"))
			scope := controller.WithResume(ctx, "task")
			transfer := func(cb func(int64, int64)) error {
				if upload {
					_, err := c.UploadFileWithProgress(scope, local, remote, cb)
					return err
				}
				_, err := c.DownloadFileWithProgress(scope, remote, local, cb)
				return err
			}
			err = transfer(func(n, total int64) {
				if n > 0 && n < total {
					c.Close()
				}
			})
			if err == nil || !c.HasCheckpoint("task") {
				t.Fatalf("no checkpoint upload=%v err=%v", upload, err)
			}
			if change {
				put(source, bytes.Repeat([]byte{'x'}, len(original)))
			}
			connect()
			first := int64(-1)
			err = transfer(func(n, total int64) {
				if first < 0 {
					first = n
				}
			})
			got, _ := os.ReadFile(dest)
			if change {
				if err == nil || !strings.Contains(err.Error(), "变化") || string(got) != "old" {
					t.Fatalf("changed source upload=%v: %v", upload, err)
				}
			} else if err != nil || first <= 0 || !bytes.Equal(got, original) {
				t.Fatalf("resume upload=%v offset=%d err=%v", upload, first, err)
			}
			if c.HasCheckpoint("task") {
				t.Fatal("checkpoint leaked")
			}
		}
	}
	put(local, nil)
	if _, err = c.UploadFile(ctx, local, remote); err != nil {
		t.Fatal(err)
	}
	if _, err = c.DownloadFile(ctx, remote, local); err != nil {
		t.Fatal(err)
	}
}
