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

func TestCopyAndMove(t *testing.T) {
	root := t.TempDir()
	mgr, err := New(root, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := mgr.WriteFile(protocol.WriteFileReq{
		Path:         "a/hello.txt",
		Content:      "hello world",
		MkdirParents: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.WriteFile(protocol.WriteFileReq{
		Path:         "a/sub/nested.txt",
		Content:      "nested",
		MkdirParents: true,
	}); err != nil {
		t.Fatal(err)
	}

	// Copy file to another folder.
	cpResp, err := mgr.Copy(protocol.CopyReq{Src: "a/hello.txt", Dst: "b/hello.txt"})
	if err != nil {
		t.Fatalf("copy file failed: %v", err)
	}
	if cpResp.IsDir || cpResp.Bytes != int64(len("hello world")) {
		t.Fatalf("unexpected copy resp: %+v", cpResp)
	}
	// Duplicate without overwrite/auto_rename must fail.
	if _, err := mgr.Copy(protocol.CopyReq{Src: "a/hello.txt", Dst: "b/hello.txt"}); err == nil {
		t.Fatal("expected copy conflict error")
	}
	// Copy into same path with AutoRename must create sibling copy.
	cpSame, err := mgr.Copy(protocol.CopyReq{Src: "a/hello.txt", Dst: "a/hello.txt", AutoRename: true})
	if err != nil {
		t.Fatalf("copy auto-rename failed: %v", err)
	}
	if filepath.Base(cpSame.Dst) != "hello - 副本.txt" {
		t.Fatalf("expected 'hello - 副本.txt', got %q", filepath.Base(cpSame.Dst))
	}

	// Copy directory recursively.
	cpDir, err := mgr.Copy(protocol.CopyReq{Src: "a", Dst: "a_copy"})
	if err != nil {
		t.Fatalf("copy dir failed: %v", err)
	}
	if !cpDir.IsDir || cpDir.Entries < 4 {
		t.Fatalf("unexpected copy dir resp: %+v", cpDir)
	}
	if _, err := os.Stat(filepath.Join(root, "a_copy", "sub", "nested.txt")); err != nil {
		t.Fatalf("copied nested file missing: %v", err)
	}

	// Copying a folder into its own descendant must be rejected.
	if _, err := mgr.Copy(protocol.CopyReq{Src: "a", Dst: "a/sub/self", AutoRename: true}); err == nil {
		t.Fatal("expected copying dir into itself to fail")
	}

	// Move / rename file.
	mvResp, err := mgr.Move(protocol.MoveReq{Src: "b/hello.txt", Dst: "b/renamed.txt"})
	if err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if filepath.Base(mvResp.Dst) != "renamed.txt" {
		t.Fatalf("unexpected move dst: %s", mvResp.Dst)
	}
	if _, err := os.Stat(filepath.Join(root, "b", "hello.txt")); !os.IsNotExist(err) {
		t.Fatal("source file should be removed after move")
	}

	// Moving directory into itself must be rejected.
	if _, err := mgr.Move(protocol.MoveReq{Src: "a", Dst: "a/sub/inside"}); err == nil {
		t.Fatal("expected moving dir into itself to fail")
	}

	// Moving a child onto its own ancestor directory (even with Overwrite) must be rejected.
	if _, err := mgr.Move(protocol.MoveReq{Src: "a/sub", Dst: "a", Overwrite: true}); err == nil {
		t.Fatal("expected moving child onto ancestor dir to fail")
	}
	if _, err := os.Stat(filepath.Join(root, "a", "sub", "nested.txt")); err != nil {
		t.Fatalf("ancestor overwrite rejection must preserve files: %v", err)
	}

	// Move with overwrite.
	if _, err := mgr.WriteFile(protocol.WriteFileReq{Path: "b/target.txt", Content: "old"}); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Move(protocol.MoveReq{Src: "b/renamed.txt", Dst: "b/target.txt", Overwrite: true}); err != nil {
		t.Fatalf("move overwrite failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "b", "target.txt"))
	if err != nil || string(got) != "hello world" {
		t.Fatalf("expected overwritten content 'hello world', got %q (%v)", string(got), err)
	}

	// Read-only manager rejects both copy and move.
	ro, err := New(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ro.Copy(protocol.CopyReq{Src: "a_copy", Dst: "ro_copy"}); err == nil {
		t.Fatal("expected read-only copy to fail")
	}
	if _, err := ro.Move(protocol.MoveReq{Src: "a_copy", Dst: "ro_move"}); err == nil {
		t.Fatal("expected read-only move to fail")
	}
}
