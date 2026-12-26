package fsutil

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"agentrelay/internal/protocol"
)

func TestCopyPreservesAncestor(t *testing.T) {
	root := t.TempDir()
	m, err := New(root, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"A/B/A/content.txt", "A/keep.txt"} {
		if _, err = m.WriteFile(protocol.WriteFileReq{Path: p, Content: "fixture", MkdirParents: true}); err != nil {
			t.Fatal(err)
		}
	}
	req := protocol.CopyReq{Src: "A/B/A", Dst: "A"}
	_, err = m.Copy(req)
	if err == nil || protocol.FileErrorResponse(err).Code != protocol.TargetExistsCode {
		t.Fatalf("missing conflict: %v", err)
	}
	req.Overwrite = true
	if _, err = m.Copy(req); err == nil {
		t.Fatal("overwrote ancestor")
	}
	req.AutoRename = true
	result, err := m.Copy(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(root, "A/B/A/content.txt"), filepath.Join(root, "A/keep.txt"), filepath.Join(result.Dst, "content.txt")} {
		if b, e := os.ReadFile(p); e != nil || string(b) != "fixture" {
			t.Fatalf("%s: %v", p, e)
		}
	}
}

func TestMovePreservesAncestor(t *testing.T) {
	root := t.TempDir()
	m, err := New(root, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"A/B/A/content.txt", "A/keep.txt"} {
		if _, err = m.WriteFile(protocol.WriteFileReq{Path: p, Content: "fixture", MkdirParents: true}); err != nil {
			t.Fatal(err)
		}
	}
	req := protocol.MoveReq{Src: "A/B/A", Dst: "A"}
	_, err = m.Move(req)
	if err == nil || protocol.FileErrorResponse(err).Code != protocol.TargetExistsCode {
		t.Fatalf("missing conflict: %v", err)
	}
	req.Overwrite = true
	if _, err = m.Move(req); err == nil {
		t.Fatal("overwrote ancestor")
	}
	req.AutoRename = true
	result, err := m.Move(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(root, "A/keep.txt"), filepath.Join(result.Dst, "content.txt")} {
		if b, e := os.ReadFile(p); e != nil || string(b) != "fixture" {
			t.Fatalf("%s: %v", p, e)
		}
	}
	if _, err = os.Stat(filepath.Join(root, "A/B/A")); !os.IsNotExist(err) {
		t.Fatalf("expected source moved away, got: %v", err)
	}
}

func TestMoveManifestPreservesConcurrentChanges(t *testing.T) {
	for _, kind := range []string{"added", "edited", "unchanged", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			m, err := New(root, false)
			if err != nil {
				t.Fatal(err)
			}
			src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
			if err = os.Mkdir(src, 0700); err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(src, "a")
			if err = os.WriteFile(p, []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			op := &stagedCopy{ctx: ctx, moving: true}
			if err = m.copyEntryRecursive(src, dst, dst, op); err != nil {
				t.Fatal(err)
			}
			want := "new"
			switch kind {
			case "added":
				p = filepath.Join(src, "late")
			case "cancelled":
				cancel()
				want = "old"
			case "unchanged":
				if err = op.cleanSource(); err != nil {
					t.Fatal(err)
				}
				if _, err = os.Stat(src); !os.IsNotExist(err) {
					t.Fatal("source retained")
				}
				return
			}
			if kind != "cancelled" {
				if err = os.WriteFile(p, []byte("new"), 0600); err != nil {
					t.Fatal(err)
				}
				if kind == "edited" {
					stamp := op.manifest[0].info.ModTime()
					if err = os.Chtimes(p, stamp, stamp); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err = op.cleanSource(); err == nil {
				t.Fatal("expected partial move")
			}
			if data, e := os.ReadFile(p); e != nil || string(data) != want {
				t.Fatalf("lost %s: %v", p, e)
			}
			if data, e := os.ReadFile(filepath.Join(dst, "a")); e != nil || string(data) != "old" {
				t.Fatal("destination changed")
			}
		})
	}
}

type stopAfterWrite struct{ cancel context.CancelFunc }

func (w stopAfterWrite) Write(p []byte) (int, error) { w.cancel(); return len(p), nil }

func TestFileOperationCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	op := &stagedCopy{ctx: ctx, buf: make([]byte, 16)}
	if n, err := op.stream(stopAfterWrite{cancel}, bytes.NewReader(make([]byte, 64))); !errors.Is(err, context.Canceled) || n != 16 {
		t.Fatalf("continued after cancel: %d %v", n, err)
	}
	root := t.TempDir()
	m, err := New(root, false)
	if err != nil {
		t.Fatal(err)
	}
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	if err = os.WriteFile(src, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = m.CopyContext(ctx, protocol.CopyReq{Src: src, Dst: dst}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = m.MoveContext(ctx, protocol.MoveReq{Src: src, Dst: dst}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = m.commitPath(ctx, src, src, dst, true, false, false, false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("cancelled operation committed")
	}
	if _, err = op.stream(io.Discard, bytes.NewReader(nil)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
