//go:build windows

package desktop

import (
	"testing"
	"unsafe"
)

func TestWinInputStructSize(t *testing.T) {
	if sz := unsafe.Sizeof(winInput{}); sz != 40 {
		t.Fatalf("sizeof(winInput) = %d, want 40 on windows/amd64", sz)
	}
}

func TestListScreensAndCapture(t *testing.T) {
	info, err := ListScreens()
	if err != nil {
		t.Fatalf("ListScreens failed: %v", err)
	}
	if len(info.Displays) == 0 || info.VirtualRect.Width <= 0 || info.VirtualRect.Height <= 0 {
		t.Skip("no interactive desktop available in this test session")
	}
	res, err := CaptureScreen(CaptureOptions{DisplayID: 0, MaxWidth: 640, Format: "jpeg", Quality: 70, DrawCursor: true})
	if err != nil {
		t.Skipf("CaptureScreen skipped (likely headless/locked desktop): %v", err)
	}
	if len(res.Data) == 0 || res.ImageWidth <= 0 || res.ImageHeight <= 0 {
		t.Fatalf("invalid screenshot result: bytes=%d size=%dx%d", len(res.Data), res.ImageWidth, res.ImageHeight)
	}
}
