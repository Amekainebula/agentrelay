//go:build windows

package desktop

import (
	"bytes"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"math/rand"
	"testing"
)

func makeDeterministicBGRA(w, h int, seed int64) []byte {
	raw := make([]byte, w*h*4)
	rand.New(rand.NewSource(seed)).Read(raw)
	for i := 3; i < len(raw); i += 4 {
		raw[i] = 255
	}
	return raw
}

func applyTilesToCanvas(t *testing.T, canvas *image.RGBA, data []byte, tiles []TilePatch) {
	t.Helper()
	for _, tp := range tiles {
		if tp.Offset < 0 || tp.Length <= 0 || tp.Offset+tp.Length > len(data) {
			t.Fatalf("invalid tile bounds: %+v dataLen=%d", tp, len(data))
		}
		tileImg, err := jpeg.Decode(bytes.NewReader(data[tp.Offset : tp.Offset+tp.Length]))
		if err != nil {
			t.Fatalf("decode tile %+v failed: %v", tp, err)
		}
		dstRect := image.Rect(tp.X, tp.Y, tp.X+tp.W, tp.Y+tp.H)
		draw.Draw(canvas, dstRect, tileImg, tileImg.Bounds().Min, draw.Src)
	}
}

func TestStaticAdoptedWidth(t *testing.T) {
	captureMu.Lock()
	defer captureMu.Unlock()
	old := tileBase
	oldRGBA := reusableRGBA
	defer func() {
		tileBase = old
		reusableRGBA = oldRGBA
	}()

	const sw, sh = 2048, 1152
	raw := makeDeterministicBGRA(sw, sh, 123)
	rect := Rect{Width: sw, Height: sh}

	for _, startWidth := range []int{480, 1280} {
		tileBase = TileBaseline{}
		reusableRGBA = nil
		width := startWidth
		opts := NormalizeCaptureOptions(CaptureOptions{
			MaxWidth: width, Format: "jpeg", Quality: 70, Stream: true, TileMode: true,
		})
		var firstW, firstH int
		for i := 0; i < 6; i++ {
			opts.MaxWidth = width
			opts.ForceKeyframe = i == 0
			opts.MaxBytes = 24 << 10
			if i == 0 {
				opts.MaxBytes = 96 << 10
			}
			res, err := encodeWindowsBGRA(opts, ScreenInfo{}, rect, 0, 1.0, raw)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("start=%d frame=%d input=%d returned=%dx%d bytes=%d unchanged=%t inc=%t",
				startWidth, i+1, width, res.ImageWidth, res.ImageHeight, len(res.Data), res.Unchanged, res.Incremental)
			if i == 0 {
				firstW, firstH = res.ImageWidth, res.ImageHeight
				cfg, err := jpeg.DecodeConfig(bytes.NewReader(res.Data))
				if err != nil {
					t.Fatalf("frame 1 decode config failed: %v", err)
				}
				if cfg.Width != firstW || cfg.Height != firstH {
					t.Fatalf("frame 1 dim mismatch: jpeg=%dx%d meta=%dx%d", cfg.Width, cfg.Height, firstW, firstH)
				}
			} else {
				// Strict D3 assertion: Frame 2 MUST be Unchanged immediately with 24 KiB budget, no reseeding!
				if !res.Unchanged || len(res.Data) != 0 {
					t.Fatalf("start=%d frame=%d expected immediate Unchanged (0 bytes), got unchanged=%v inc=%v bytes=%d size=%dx%d",
						startWidth, i+1, res.Unchanged, res.Incremental, len(res.Data), res.ImageWidth, res.ImageHeight)
				}
				if res.ImageWidth != firstW || res.ImageHeight != firstH {
					t.Fatalf("start=%d frame=%d width drifted from %dx%d to %dx%d",
						startWidth, i+1, firstW, firstH, res.ImageWidth, res.ImageHeight)
				}
			}
			width = res.ImageWidth
		}
	}
}

func TestStaticAdoptedWidthSingleDoubleDownscalePatchCursorCoordsAndConfigSwitch(t *testing.T) {
	captureMu.Lock()
	defer captureMu.Unlock()
	old := tileBase
	oldRGBA := reusableRGBA
	defer func() {
		tileBase = old
		reusableRGBA = oldRGBA
	}()

	cases := []struct {
		name       string
		sw, sh     int
		startMaxW  int
		kfMaxBytes int
		drawCursor bool
		expectDown int // minimum expected downscales: 1 or 2
	}{
		{"single_downscale_16_9_sep_cursor", 2048, 1152, 1280, 145 << 10, false, 1},
		{"double_downscale_16_9_sep_cursor", 2048, 1152, 1280, 82 << 10, false, 2},
		{"single_downscale_16_9_emb_cursor", 2048, 1152, 1280, 145 << 10, true, 1},
		{"double_downscale_16_9_emb_cursor", 2048, 1152, 1280, 82 << 10, true, 2},
		{"nonint_1366x768_emb_cursor", 1366, 768, 1280, 72 << 10, true, 1},
		{"nonint_1920x1200_sep_cursor", 1920, 1200, 1280, 78 << 10, false, 1},
		{"portrait_1080x1920_emb_cursor", 1080, 1920, 720, 72 << 10, true, 1},
	}

	for idx, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tileBase = TileBaseline{}
			reusableRGBA = nil
			raw := makeDeterministicBGRA(tc.sw, tc.sh, int64(2000+idx))
			rect := Rect{Left: 0, Top: 0, Width: tc.sw, Height: tc.sh}
			cursorInfo := ScreenInfo{CursorX: tc.sw * 2 / 3, CursorY: tc.sh * 2 / 3}

			// Frame 1: cold-start keyframe -> downscales cleanly from raw BGRA
			opts1 := NormalizeCaptureOptions(CaptureOptions{
				DisplayID:     0,
				MaxWidth:      tc.startMaxW,
				Format:        "jpeg",
				Quality:       70,
				MaxBytes:      tc.kfMaxBytes,
				DrawCursor:    tc.drawCursor,
				Stream:        true,
				TileMode:      true,
				ForceKeyframe: true,
			})
			res1, err := encodeWindowsBGRA(opts1, cursorInfo, rect, 0, 1.0, raw)
			if err != nil {
				t.Fatalf("frame1 failed: %v", err)
			}
			if res1.ImageWidth >= tc.startMaxW {
				t.Fatalf("expected downscale from %d, got %dx%d (bytes=%d limit=%d)",
					tc.startMaxW, res1.ImageWidth, res1.ImageHeight, len(res1.Data), tc.kfMaxBytes)
			}
			if tc.expectDown >= 2 && res1.ImageWidth > int(math.Round(float64(tc.startMaxW)*0.78))-1 {
				t.Fatalf("expected >=2 downscales from %d, got %dx%d (bytes=%d)", tc.startMaxW, res1.ImageWidth, res1.ImageHeight, len(res1.Data))
			}
			dec1, err := jpeg.Decode(bytes.NewReader(res1.Data))
			if err != nil {
				t.Fatalf("frame1 jpeg decode failed: %v", err)
			}
			if dec1.Bounds().Dx() != res1.ImageWidth || dec1.Bounds().Dy() != res1.ImageHeight {
				t.Fatalf("frame1 size mismatch: jpeg=%dx%d meta=%dx%d", dec1.Bounds().Dx(), dec1.Bounds().Dy(), res1.ImageWidth, res1.ImageHeight)
			}
			if wantH := scaledHeightForWidth(tc.sw, tc.sh, res1.ImageWidth); wantH != res1.ImageHeight {
				t.Fatalf("aspect rounding mismatch: got %dx%d wantH=%d", res1.ImageWidth, res1.ImageHeight, wantH)
			}

			// Build client canvas from Frame 1 decoded JPEG
			canvas := image.NewRGBA(image.Rect(0, 0, res1.ImageWidth, res1.ImageHeight))
			draw.Draw(canvas, canvas.Bounds(), dec1, dec1.Bounds().Min, draw.Src)

			// Frame 2: same raw BGRA, adopted MaxWidth = res1.ImageWidth, tight 24 KiB budget, Q changed to 55
			// MUST immediately be Unchanged (NO reseeding, NO 320 KiB relaxation, NO reusableRGBA cheat!)
			reusableRGBA = nil // force fresh buffer allocation to prove no buffer reuse cheating
			opts2 := opts1
			opts2.ForceKeyframe = false
			opts2.MaxWidth = res1.ImageWidth
			opts2.Quality = 55
			opts2.MaxBytes = 24 << 10
			res2, err := encodeWindowsBGRA(opts2, cursorInfo, rect, 0, 1.0, raw)
			if err != nil {
				t.Fatalf("frame2 failed: %v", err)
			}
			if !res2.Unchanged || len(res2.Data) != 0 || res2.ImageWidth != res1.ImageWidth || res2.ImageHeight != res1.ImageHeight {
				t.Fatalf("frame2 MUST be immediately Unchanged: got unchanged=%v inc=%v bytes=%d size=%dx%d",
					res2.Unchanged, res2.Incremental, len(res2.Data), res2.ImageWidth, res2.ImageHeight)
			}

			// Frame 3: mutate a single small bright green 48x48 region in raw BGRA near top-left (away from cursor).
			// MUST emit Incremental referencing res1.FrameID, and applying tile patches MUST update that region with zero stale pixels!
			raw3 := append([]byte(nil), raw...)
			patchX0, patchY0, patchSz := 32, 32, 48
			for y := patchY0; y < patchY0+patchSz; y++ {
				for x := patchX0; x < patchX0+patchSz; x++ {
					off := (y*tc.sw + x) * 4
					raw3[off+0] = 10  // B
					raw3[off+1] = 250 // G
					raw3[off+2] = 10  // R
					raw3[off+3] = 255 // A
				}
			}
			// Sample untouched far corner before patch
			farX, farY := res1.ImageWidth-12, res1.ImageHeight-12
			beforeFar := canvas.RGBAAt(farX, farY)

			res3, err := encodeWindowsBGRA(opts2, cursorInfo, rect, 0, 1.0, raw3)
			if err != nil {
				t.Fatalf("frame3 failed: %v", err)
			}
			if !res3.Incremental || res3.Unchanged || res3.BaseFrameID != res1.FrameID || len(res3.Tiles) == 0 {
				t.Fatalf("frame3 expected Incremental patch on base=%d, got inc=%v unch=%v base=%d tiles=%d",
					res1.FrameID, res3.Incremental, res3.Unchanged, res3.BaseFrameID, len(res3.Tiles))
			}
			if res3.ImageWidth != res1.ImageWidth || res3.ImageHeight != res1.ImageHeight {
				t.Fatalf("frame3 size changed unexpectedly: %dx%d vs %dx%d", res3.ImageWidth, res3.ImageHeight, res1.ImageWidth, res1.ImageHeight)
			}
			applyTilesToCanvas(t, canvas, res3.Data, res3.Tiles)

			// Verify center of mutated patch in canvas is now bright green (not stale random noise!)
			px, py, ok := ScreenToImage(patchX0+patchSz/2, patchY0+patchSz/2, rect, res1.ImageWidth, res1.ImageHeight)
			if !ok {
				t.Fatalf("patch center ScreenToImage failed")
			}
			gotPix := canvas.RGBAAt(px, py)
			if gotPix.G < 180 || gotPix.R > 80 || gotPix.B > 80 {
				t.Fatalf("stale/wrong pixel after incremental tile apply at (%d,%d): got RGBA=%+v want bright green", px, py, gotPix)
			}
			// Verify far untouched corner did not corrupt
			afterFar := canvas.RGBAAt(farX, farY)
			if afterFar != beforeFar {
				t.Fatalf("far untouched pixel corrupted: before=%+v after=%+v", beforeFar, afterFar)
			}

			// Verify mouse coordinate round-trip accuracy at adopted downscaled dimensions
			tolX := int(math.Ceil(float64(tc.sw)/float64(res1.ImageWidth))) + 1
			tolY := int(math.Ceil(float64(tc.sh)/float64(res1.ImageHeight))) + 1
			for _, pt := range [][2]int{{0, 0}, {tc.sw / 2, tc.sh / 2}, {tc.sw - 1, tc.sh - 1}, {patchX0 + 16, patchY0 + 16}} {
				ix, iy, in := ScreenToImage(pt[0], pt[1], rect, res1.ImageWidth, res1.ImageHeight)
				if !in {
					t.Fatalf("ScreenToImage(%v) out of rect", pt)
				}
				mx, my, merr := MapPoint(ix, iy, "image", res1.ImageWidth, res1.ImageHeight, rect)
				if merr != nil {
					t.Fatalf("MapPoint failed: %v", merr)
				}
				if absInt(mx-pt[0]) > tolX || absInt(my-pt[1]) > tolY {
					t.Fatalf("coord drift: pt=%v -> img=(%d,%d) -> mapped=(%d,%d) tol=(%d,%d)", pt, ix, iy, mx, my, tolX, tolY)
				}
			}

			// Frame 4: Config switch (ForceKeyframe=true, new MaxWidth=640, generous budget) -> clean fresh baseline, Frame 5 Unchanged!
			optsCfg := opts1
			optsCfg.MaxWidth = 640
			optsCfg.MaxBytes = 320 << 10
			optsCfg.ForceKeyframe = true
			res4, err := encodeWindowsBGRA(optsCfg, cursorInfo, rect, 0, 1.0, raw3)
			if err != nil {
				t.Fatalf("frame4 config switch failed: %v", err)
			}
			if res4.Incremental || res4.Unchanged || res4.ImageWidth != 640 || res4.ImageHeight != scaledHeightForWidth(tc.sw, tc.sh, 640) {
				t.Fatalf("frame4 config switch bad output: inc=%v unch=%v size=%dx%d", res4.Incremental, res4.Unchanged, res4.ImageWidth, res4.ImageHeight)
			}
			optsCfg.ForceKeyframe = false
			optsCfg.MaxBytes = 24 << 10
			res5, err := encodeWindowsBGRA(optsCfg, cursorInfo, rect, 0, 1.0, raw3)
			if err != nil {
				t.Fatalf("frame5 post-switch unchanged failed: %v", err)
			}
			if !res5.Unchanged || len(res5.Data) != 0 {
				t.Fatalf("frame5 post-switch expected Unchanged, got unch=%v bytes=%d", res5.Unchanged, len(res5.Data))
			}
		})
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestStreamStrongReduction(t *testing.T) {
	// A single-pixel checkerboard aliases badly under sparse point sampling.
	// Every 4x4 sample must be neutral, including at the right and bottom edges.
	const sw, sh = 1851, 1041
	raw := make([]byte, sw*sh*4)
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			i := (y*sw + x) * 4
			raw[i], raw[i+1], raw[i+2] = byte(255*((x+y)%2)), 17, 234
		}
	}
	img := scaleStreamBGRA(raw, sw, sh, 369, 208, nil)
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 234 || img.Pix[i+1] != 17 || img.Pix[i+2] != 128 || img.Pix[i+3] != 255 {
			t.Fatalf("unexpected filtered pixel %d: %v", i/4, img.Pix[i:i+4])
		}
	}
	if scaleStreamBGRA(raw, sw, sh, 369, 208, img) != img {
		t.Fatal("lost reusable buffer")
	}
	normal := scaleStreamBGRA(raw, sw, sh, 778, 438, nil)
	if !bytes.Equal(normal.Pix, ScaleBGRAToRGBA(raw, sw, sh, 778, 438, nil).Pix) {
		t.Fatal("ordinary scaling changed")
	}
}

func TestFilteredStreamAdoption(t *testing.T) {
	captureMu.Lock()
	defer captureMu.Unlock()
	old, prev := tileBase, reusableRGBA
	defer func() { tileBase, reusableRGBA = old, prev }()
	tileBase = TileBaseline{}
	const sw, sh = 2048, 1152
	raw := makeDeterministicBGRA(sw, sh, 123)
	rect := Rect{Width: sw, Height: sh}
	opts := CaptureOptions{MaxWidth: 473, Format: "jpeg", Quality: 70, Stream: true, TileMode: true, MaxBytes: 24 << 10, ForceKeyframe: true}
	res, err := encodeWindowsBGRA(opts, ScreenInfo{}, rect, 0, 1, raw)
	if err != nil || res.ImageWidth != 369 {
		t.Fatalf("expected 473 to 369, got %d (%v)", res.ImageWidth, err)
	}
	opts.MaxWidth = res.ImageWidth
	opts.ForceKeyframe = false
	opts.Quality = 35
	next, err := encodeWindowsBGRA(opts, ScreenInfo{}, rect, 0, 1, raw)
	if err != nil || !next.Unchanged || len(next.Data) != 0 || next.FrameID != res.FrameID {
		t.Fatalf("unstable filtered baseline: %v %v", next.Unchanged, err)
	}
}
