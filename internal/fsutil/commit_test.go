package fsutil

import (
	"agentrelay/internal/protocol"
	"os"
	"path/filepath"
	"testing"
)

func TestKeepOriginalOnCommitFailure(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "original")
	if err := os.WriteFile(dst, []byte("old"), 0400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dst, 0600) })
	if err := ReplaceFile(filepath.Join(root, "missing"), dst); err == nil {
		t.Fatal("rename should fail")
	}
	m, err := New(root, false)
	if err != nil {
		t.Fatal(err)
	}
	defer m.CleanupAll()
	b, err := m.UploadBegin(protocol.UploadBeginReq{Path: "original", Size: 0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.UploadCommit(protocol.UploadCommitReq{TransferID: b.TransferID}); err == nil {
		t.Fatal("missing SHA accepted")
	}
	if data, err := os.ReadFile(dst); err != nil || string(data) != "old" {
		t.Fatal("lost old file", err)
	}
	if err = os.Chmod(dst, 0600); err != nil {
		t.Fatal(err)
	}
	d, err := m.DownloadBegin(protocol.DownloadBeginReq{Path: "original", WantDigest: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dst, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = m.DownloadChunk(protocol.DownloadChunkReq{TransferID: d.TransferID}); err == nil {
		t.Fatal("changed source verified")
	}
}
