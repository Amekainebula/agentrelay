//go:build linux

package desktop

import (
	"bytes"
	"image/jpeg"
	"testing"
)

func TestAndroidRootLiveCaptureAndInput(t *testing.T) {
	if !Supported() {
		t.Skip("Android Root screencap/input not available in this environment")
	}
	defer ReleaseCaptureBuffers()

	info, err := ListScreens()
	if err != nil {
		t.Fatalf("ListScreens failed: %v", err)
	}
	if len(info.Displays) != 1 || info.VirtualRect.Width < 16 || info.VirtualRect.Height < 16 {
		t.Fatalf("unexpected ScreenInfo: %+v", info)
	}
	t.Logf("Android screen: %dx%d", info.VirtualRect.Width, info.VirtualRect.Height)

	// Keyframe capture in TileMode.
	f1, err := CaptureScreen(CaptureOptions{
		DisplayID:     0,
		MaxWidth:      1280,
		Format:        "jpeg",
		Quality:       70,
		Stream:        true,
		TileMode:      true,
		ForceKeyframe: true,
	})
	if err != nil {
		t.Fatalf("CaptureScreen keyframe failed: %v", err)
	}
	if len(f1.Data) == 0 || f1.ImageWidth <= 0 || f1.ImageHeight <= 0 || f1.FrameID == 0 {
		t.Fatalf("invalid keyframe result: bytes=%d %dx%d frameID=%d", len(f1.Data), f1.ImageWidth, f1.ImageHeight, f1.FrameID)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(f1.Data))
	if err != nil {
		t.Fatalf("JPEG decode failed: %v", err)
	}
	if decoded.Bounds().Dx() != f1.ImageWidth || decoded.Bounds().Dy() != f1.ImageHeight {
		t.Fatalf("decoded size %v != reported %dx%d", decoded.Bounds(), f1.ImageWidth, f1.ImageHeight)
	}
	t.Logf("Keyframe OK: capture=%dx%d -> out=%dx%d, jpeg=%d bytes, frameID=%d",
		f1.CaptureRect.Width, f1.CaptureRect.Height, f1.ImageWidth, f1.ImageHeight, len(f1.Data), f1.FrameID)

	// Second capture in TileMode (expect Unchanged or Incremental dirty tiles or valid keyframe).
	f2, err := CaptureScreen(CaptureOptions{
		DisplayID: 0,
		MaxWidth:  1280,
		Format:    "jpeg",
		Quality:   70,
		Stream:    true,
		TileMode:  true,
	})
	if err != nil {
		t.Fatalf("CaptureScreen second frame failed: %v", err)
	}
	t.Logf("Second frame OK: unchanged=%v incremental=%v tiles=%d bytes=%d frameID=%d",
		f2.Unchanged, f2.Incremental, len(f2.Tiles), len(f2.Data), f2.FrameID)

	// Non-destructive mouse move coordinate mapping test.
	mr, err := MouseAction(MouseOptions{
		Op:          "move",
		X:           f1.ImageWidth / 2,
		Y:           f1.ImageHeight / 2,
		HasPos:      true,
		CoordSpace:  "image",
		RefWidth:    f1.ImageWidth,
		RefHeight:   f1.ImageHeight,
		CaptureRect: &f1.CaptureRect,
	})
	if err != nil {
		t.Fatalf("MouseAction move failed: %v", err)
	}
	t.Logf("Mouse move mapped (%d,%d) -> (%d,%d)", f1.ImageWidth/2, f1.ImageHeight/2, mr.MappedX, mr.MappedY)
}
