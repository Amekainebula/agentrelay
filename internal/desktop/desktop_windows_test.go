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
	if res.FrameHash == "" {
		t.Fatalf("expected non-empty FrameHash")
	}
	res2, err := CaptureScreen(CaptureOptions{DisplayID: 0, MaxWidth: 640, Format: "jpeg", Quality: 70, DrawCursor: true, PrevHash: res.FrameHash, Stream: true})
	if err != nil {
		t.Fatalf("stream CaptureScreen with PrevHash failed: %v", err)
	}
	if res2.FrameHash == "" {
		t.Fatalf("expected non-empty FrameHash on second capture")
	}

	// Verify dirty-tile streaming mode: keyframe -> subsequent frame (unchanged or small incremental tiles).
	kf, err := CaptureScreen(CaptureOptions{DisplayID: 0, MaxWidth: 1280, Format: "jpeg", Quality: 70, DrawCursor: true, Stream: true, TileMode: true, ForceKeyframe: true})
	if err != nil {
		t.Fatalf("tile keyframe failed: %v", err)
	}
	if kf.FrameID == 0 || kf.Incremental || len(kf.Data) == 0 {
		t.Fatalf("expected full keyframe, got id=%d inc=%v bytes=%d", kf.FrameID, kf.Incremental, len(kf.Data))
	}
	f2, err := CaptureScreen(CaptureOptions{DisplayID: 0, MaxWidth: 1280, Format: "jpeg", Quality: 70, DrawCursor: true, Stream: true, TileMode: true})
	if err != nil {
		t.Fatalf("tile second frame failed: %v", err)
	}
	t.Logf("1280p tile keyframe=%d bytes; next frame unchanged=%v incremental=%v tiles=%d bytes=%d",
		len(kf.Data), f2.Unchanged, f2.Incremental, len(f2.Tiles), len(f2.Data))
}

func TestInspectUITree(t *testing.T) {
	wins, fg := ListWindows()
	if len(wins) == 0 {
		t.Skip("no visible desktop windows in this test session")
	}
	target := fg
	for _, w := range wins {
		if !w.Minimized && (w.Process == "msedge.exe" || w.Process == "explorer.exe" || w.Process == "Antigravity.exe") {
			target = w.HWND
		}
	}
	res, err := InspectUITree(UITreeOptions{HWND: target, MaxDepth: 5, MaxElements: 30})
	if err != nil {
		t.Fatalf("InspectUITree failed: %v", err)
	}
	t.Logf("target=%d title=%q windows=%d elements=%d", res.TargetHWND, res.TargetTitle, len(res.Windows), len(res.Elements))
	for i, el := range res.Elements {
		if i >= 6 {
			break
		}
		t.Logf("  [%d] %s name=%q aid=%q center=(%d,%d)", i, el.ControlType, el.Name, el.AutomationID, el.CenterX, el.CenterY)
	}
}

func TestMouseValidationGuards(t *testing.T) {
	if _, err := MouseAction(MouseOptions{Op: "move"}); err == nil {
		t.Fatal("expected move without coordinates to fail")
	}
	if _, err := MouseAction(MouseOptions{Op: "drag", ToX: 10, ToY: 10}); err == nil {
		t.Fatal("expected drag without start coordinates to fail")
	}
	if _, err := MouseAction(MouseOptions{Op: "click", PartialPos: true}); err == nil {
		t.Fatal("expected partial coordinate click to fail")
	}
}
