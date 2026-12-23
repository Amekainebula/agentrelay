//go:build windows && (amd64 || arm64)

package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"agentrelay/internal/protocol"
)

func TestSHFileOpStructLayout(t *testing.T) {
	var op shFileOpStructW
	if got := unsafe.Sizeof(op); got != 56 {
		t.Fatalf("unexpected shFileOpStructW size: got %d, want 56", got)
	}
	if off := unsafe.Offsetof(op.wFunc); off != 8 {
		t.Fatalf("wFunc offset=%d, want 8", off)
	}
	if off := unsafe.Offsetof(op.pFrom); off != 16 {
		t.Fatalf("pFrom offset=%d, want 16", off)
	}
	if off := unsafe.Offsetof(op.fFlags); off != 32 {
		t.Fatalf("fFlags offset=%d, want 32", off)
	}
	if off := unsafe.Offsetof(op.fAnyOperationsAborted); off != 36 {
		t.Fatalf("fAnyOperationsAborted offset=%d, want 36", off)
	}
	if off := unsafe.Offsetof(op.hNameMappings); off != 40 {
		t.Fatalf("hNameMappings offset=%d, want 40", off)
	}
}

func TestDeleteGuardsAndPermanent(t *testing.T) {
	root := t.TempDir()
	mgr, err := New(root, false)
	if err != nil {
		t.Fatal(err)
	}

	// Refuse deleting sandbox root.
	if _, err := mgr.Delete(protocol.DeleteReq{Path: ".", Recursive: true, Permanent: true}); err == nil {
		t.Fatal("expected sandbox root delete to be rejected")
	}

	// Refuse deleting drive root even when unsandboxed.
	unrestricted, err := New("", false)
	if err != nil {
		t.Fatal(err)
	}
	driveRoot := filepath.VolumeName(root) + `\`
	if _, err := unrestricted.Delete(protocol.DeleteReq{Path: driveRoot, Recursive: true, Permanent: true}); err == nil {
		t.Fatalf("expected drive root %q delete to be rejected", driveRoot)
	}

	// Refuse non-empty directory without recursive=true.
	dir := filepath.Join(root, "nonempty")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(f, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Delete(protocol.DeleteReq{Path: "nonempty", Recursive: false, Permanent: true}); err == nil {
		t.Fatal("expected non-empty dir delete with recursive=false to fail")
	} else if !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("unexpected error: %v", err)
	}

	// Permanent recursive delete removes directory and reports Trashed=false.
	resp, err := mgr.Delete(protocol.DeleteReq{Path: "nonempty", Recursive: true, Permanent: true})
	if err != nil {
		t.Fatalf("permanent delete failed: %v", err)
	}
	if resp.Trashed {
		t.Fatal("expected Trashed=false for Permanent=true")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected directory to be removed, stat err=%v", err)
	}
}
