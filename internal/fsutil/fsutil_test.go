package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentrelay/internal/protocol"
)

func TestSandboxTraversalBlocked(t *testing.T) {
	root := t.TempDir()
	mgr, err := New(root, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := mgr.Resolve("../outside.txt"); err == nil {
		t.Fatal("expected traversal outside root to be rejected")
	}
	outside := filepath.Join(filepath.Dir(root), "other.txt")
	if _, err := mgr.Resolve(outside); err == nil {
		t.Fatal("expected absolute path outside root to be rejected")
	}
	inside, err := mgr.Resolve("sub/file.txt")
	if err != nil {
		t.Fatalf("expected valid relative path inside root, got %v", err)
	}
	if !strings.HasPrefix(inside, mgr.RootDir()) {
		t.Fatalf("resolved path %q not under root %q", inside, mgr.RootDir())
	}
}

func TestReadWriteAndReadOnly(t *testing.T) {
	root := t.TempDir()
	mgr, err := New(root, false)
	if err != nil {
		t.Fatal(err)
	}
	w, err := mgr.WriteFile(protocol.WriteFileReq{
		Path:         "notes/hello.txt",
		Content:      "你好世界",
		MkdirParents: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if w.BytesWritten == 0 {
		t.Fatal("expected bytes written > 0")
	}
	r, err := mgr.ReadFile(protocol.ReadFileReq{Path: "notes/hello.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Content != "你好世界" || r.IsBinary || !r.EOF {
		t.Fatalf("unexpected read response: %+v", r)
	}
	ro, err := New(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ro.WriteFile(protocol.WriteFileReq{Path: "x.txt", Content: "no"}); err == nil {
		t.Fatal("expected read-only manager to reject write")
	}
	if _, err := os.Stat(filepath.Join(root, "x.txt")); err == nil {
		t.Fatal("x.txt should not exist")
	}
}
