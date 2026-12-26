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

func TestProtectedConfigPathsBlocked(t *testing.T) {
	base := t.TempDir()
	cfgDir := filepath.Join(base, "AgentRelayCfg")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	secretFile := filepath.Join(cfgDir, "trusted_peers.json")
	if err := os.WriteFile(secretFile, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr, err := New("", false)
	if err != nil {
		t.Fatal(err)
	}
	mgr.AddProtectedPaths(cfgDir)

	if _, err := mgr.ReadFile(protocol.ReadFileReq{Path: secretFile}); err == nil {
		t.Fatal("expected read of protected trusted_peers.json to be blocked")
	}
	if _, err := mgr.WriteFile(protocol.WriteFileReq{Path: secretFile, Content: "hacked"}); err == nil {
		t.Fatal("expected write to protected trusted_peers.json to be blocked")
	}
	if _, err := mgr.ListDir(protocol.ListDirReq{Path: cfgDir}); err == nil {
		t.Fatal("expected listing protected config dir to be blocked")
	}
	if _, err := mgr.Delete(protocol.DeleteReq{Path: base, Recursive: true, Permanent: true}); err == nil {
		t.Fatal("expected recursive delete of ancestor containing protected dir to be blocked")
	}
	if _, err := os.Stat(secretFile); err != nil {
		t.Fatalf("protected file should remain untouched: %v", err)
	}

	// Empty path "." when cwd/root is protected must also be blocked.
	protMgr, err := New(cfgDir, false)
	if err != nil {
		t.Fatal(err)
	}
	protMgr.AddProtectedPaths(cfgDir)
	if _, err := protMgr.Resolve(""); err == nil {
		t.Fatal("expected Resolve(\"\") inside protected dir to be blocked")
	}
	if _, err := protMgr.Resolve("."); err == nil {
		t.Fatal("expected Resolve(\".\") inside protected dir to be blocked")
	}

	// Windows extended-length device path prefix must not bypass protection.
	if filepath.VolumeName(secretFile) != "" {
		extPath := `\\?\` + secretFile
		if _, err := mgr.ReadFile(protocol.ReadFileReq{Path: extPath}); err == nil {
			t.Fatalf("expected extended-length path %q to be blocked", extPath)
		}
	}
}
