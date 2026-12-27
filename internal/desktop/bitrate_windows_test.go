//go:build windows

package desktop

import (
	"bytes"
	"image"
	"image/jpeg"
	"math"
	"math/rand"
	"testing"
)

func makeDeterministicNoiseRGBA(w, h int, seed int64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rand.New(rand.NewSource(seed)).Read(img.Pix)
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	return img
}

func TestSchemeD2EncodedDimensionsAllQualities(t *testing.T) {
	img := makeDeterministicNoiseRGBA(1280, 720, 123)
	for _, q := range []int{35, 70, 80, 81, 85, 90, 92} {
		for _, limit := range []int{64 << 10, 320 << 10} {
			data, mime, reported, err := encodeBoundedStreamD(img, q, limit)
			if err != nil {
				t.Fatalf("Q=%d limit=%d unexpected err: %v", q, limit, err)
			}
			if mime != "image/jpeg" {
				t.Fatalf("Q=%d limit=%d mime=%q want image/jpeg", q, limit, mime)
			}
			if len(data) == 0 || len(data) > streamProtocolHardCap {
				t.Fatalf("Q=%d limit=%d bytes=%d out of protocol cap %d", q, limit, len(data), streamProtocolHardCap)
			}
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("Q=%d limit=%d jpeg.DecodeConfig failed: %v", q, limit, err)
			}
			if cfg.Width != reported.Bounds().Dx() || cfg.Height != reported.Bounds().Dy() {
				t.Fatalf("Q=%d limit=%d size mismatch: actual=%dx%d reported=%dx%d bytes=%d",
					q, limit, cfg.Width, cfg.Height, reported.Bounds().Dx(), reported.Bounds().Dy(), len(data))
			}
			wantH := scaledHeightForWidth(1280, 720, cfg.Width)
			if cfg.Height != wantH {
				t.Fatalf("Q=%d limit=%d aspect rounding drift: actual=%dx%d wantH=%d", q, limit, cfg.Width, cfg.Height, wantH)
			}
		}
	}
}

func TestSchemeD2AspectRatiosOrientationsBaselineAndClickMapping(t *testing.T) {
	captureMu.Lock()
	defer captureMu.Unlock()
	origBase, origRGBA := tileBase, reusableRGBA
	defer func() { tileBase, reusableRGBA = origBase, origRGBA }()

	cases := []struct {
		name              string
		rect              Rect
		reqMaxW           int
		quality           int
		maxBytes          int
		probeScreenPoints [][2]int
	}{
		{
			name: "landscape_16_9_1920x1080",
			rect: Rect{Left: 0, Top: 0, Width: 1920, Height: 1080}, reqMaxW: 1280, quality: 92, maxBytes: 64 << 10,
			probeScreenPoints: [][2]int{{0, 0}, {960, 540}, {1919, 1079}, {1234, 678}},
		},
		{
			name: "landscape_nonint_1366x768",
			rect: Rect{Left: 0, Top: 0, Width: 1366, Height: 768}, reqMaxW: 1280, quality: 85, maxBytes: 64 << 10,
			probeScreenPoints: [][2]int{{0, 0}, {683, 384}, {1365, 767}, {321, 512}},
		},
		{
			name: "landscape_16_10_1920x1200",
			rect: Rect{Left: -1920, Top: 0, Width: 1920, Height: 1200}, reqMaxW: 1280, quality: 81, maxBytes: 64 << 10,
			probeScreenPoints: [][2]int{{-1920, 0}, {-960, 600}, {-1, 1199}},
		},
		{
			name: "landscape_ultrawide_2560x1080",
			rect: Rect{Left: 0, Top: 0, Width: 2560, Height: 1080}, reqMaxW: 1280, quality: 90, maxBytes: 64 << 10,
			probeScreenPoints: [][2]int{{0, 0}, {1280, 540}, {2559, 1079}},
		},
		{
			name: "portrait_9_16_1080x1920",
			rect: Rect{Left: 0, Top: 0, Width: 1080, Height: 1920}, reqMaxW: 720, quality: 90, maxBytes: 64 << 10,
			probeScreenPoints: [][2]int{{0, 0}, {540, 960}, {1079, 1919}, {270, 1440}},
		},
		{
			name: "portrait_nonint_768x1366",
			rect: Rect{Left: 1920, Top: 0, Width: 768, Height: 1366}, reqMaxW: 768, quality: 85, maxBytes: 64 << 10,
			probeScreenPoints: [][2]int{{1920, 0}, {2304, 683}, {2687, 1365}},
		},
		{
			name: "portrait_phone_1080x2400",
			rect: Rect{Left: 0, Top: 0, Width: 1080, Height: 2400}, reqMaxW: 640, quality: 80, maxBytes: 64 << 10,
			probeScreenPoints: [][2]int{{0, 0}, {540, 1200}, {1079, 2399}},
		},
	}

	for idx, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tileBase = TileBaseline{}
			reusableRGBA = nil
			raw := makeDeterministicBGRA(tc.rect.Width, tc.rect.Height, int64(500+idx))

			opts := NormalizeCaptureOptions(CaptureOptions{
				DisplayID:     0,
				MaxWidth:      tc.reqMaxW,
				Format:        "jpeg",
				Quality:       tc.quality,
				MaxBytes:      tc.maxBytes,
				DrawCursor:    false,
				Stream:        true,
				TileMode:      true,
				ForceKeyframe: true,
			})
			info := ScreenInfo{CursorX: tc.probeScreenPoints[1][0], CursorY: tc.probeScreenPoints[1][1]}
			res1, err := encodeWindowsBGRA(opts, info, tc.rect, 0, 1.0, raw)
			if err != nil {
				t.Fatalf("frame1 failed: %v", err)
			}
			cfg1, err := jpeg.DecodeConfig(bytes.NewReader(res1.Data))
			if err != nil {
				t.Fatalf("frame1 jpeg decode config failed: %v", err)
			}
			if cfg1.Width != res1.ImageWidth || cfg1.Height != res1.ImageHeight {
				t.Fatalf("frame1 dim mismatch: jpeg=%dx%d meta=%dx%d", cfg1.Width, cfg1.Height, res1.ImageWidth, res1.ImageHeight)
			}
			// Verify exact match with CaptureScreen's scaledHeightForWidth rounding
			nextH := scaledHeightForWidth(tc.rect.Width, tc.rect.Height, res1.ImageWidth)
			if nextH != res1.ImageHeight {
				t.Fatalf("aspect rounding mismatch with CaptureScreen: res=%dx%d CaptureScreen(MaxWidth=%d)=%dx%d",
					res1.ImageWidth, res1.ImageHeight, res1.ImageWidth, res1.ImageWidth, nextH)
			}
			// Verify tileBase matches actual encoded dimensions
			if tileBase.Width != res1.ImageWidth || tileBase.Height != res1.ImageHeight {
				t.Fatalf("tileBase=%dx%d != encoded=%dx%d", tileBase.Width, tileBase.Height, res1.ImageWidth, res1.ImageHeight)
			}

			// Verify cursor & click mapping round-trip on downscaled frame
			maxTolX := int(math.Ceil(float64(tc.rect.Width)/float64(res1.ImageWidth))) + 1
			maxTolY := int(math.Ceil(float64(tc.rect.Height)/float64(res1.ImageHeight))) + 1
			for _, pt := range tc.probeScreenPoints {
				ix, iy, ok := ScreenToImage(pt[0], pt[1], tc.rect, res1.ImageWidth, res1.ImageHeight)
				if !ok {
					t.Fatalf("ScreenToImage(%v) not in rect %+v", pt, tc.rect)
				}
				mx, my, merr := MapPoint(ix, iy, "image", res1.ImageWidth, res1.ImageHeight, tc.rect)
				if merr != nil {
					t.Fatalf("MapPoint(%d,%d ref=%dx%d) failed: %v", ix, iy, res1.ImageWidth, res1.ImageHeight, merr)
				}
				dx := mx - pt[0]
				if dx < 0 {
					dx = -dx
				}
				dy := my - pt[1]
				if dy < 0 {
					dy = -dy
				}
				if dx > maxTolX || dy > maxTolY {
					t.Fatalf("click round-trip drift too large: screen=%v -> img=(%d,%d) -> mapped=(%d,%d) tol=(%d,%d)",
						pt, ix, iy, mx, my, maxTolX, maxTolY)
				}
			}

			// Strict D3 assertion: Frame 2 with adopted MaxWidth = res1.ImageWidth and tight 24 KiB budget
			// (and changed Q=55) MUST immediately be Unchanged without reseeding or relaxing MaxBytes!
			reusableRGBA = nil
			opts2 := opts
			opts2.ForceKeyframe = false
			opts2.MaxWidth = res1.ImageWidth
			opts2.Quality = 55
			opts2.MaxBytes = 24 << 10
			res2, err := encodeWindowsBGRA(opts2, info, tc.rect, 0, 1.0, raw)
			if err != nil {
				t.Fatalf("frame2 unchanged failed: %v", err)
			}
			if !res2.Unchanged || len(res2.Data) != 0 || res2.FrameID != res1.FrameID {
				t.Fatalf("expected immediate Unchanged=true at adopted %dx%d, got Unchanged=%v Inc=%v bytes=%d size=%dx%d",
					res1.ImageWidth, res1.ImageHeight, res2.Unchanged, res2.Incremental, len(res2.Data), res2.ImageWidth, res2.ImageHeight)
			}
		})
	}
}

func TestSchemeD2NonStreamMaxBytesSemanticsAndHardCap(t *testing.T) {
	captureMu.Lock()
	defer captureMu.Unlock()
	origBase := tileBase
	defer func() { tileBase = origBase }()
	tileBase = TileBaseline{}

	noisy := makeDeterministicNoiseRGBA(1280, 720, 999)
	rect := Rect{Width: 1280, Height: 720}
	info := ScreenInfo{CursorX: 100, CursorY: 100}

	// 1. Non-stream (Stream=false) MUST preserve original hard-fail MaxBytes semantics (even with TileMode=true or false)
	for _, tm := range []bool{false, true} {
		opts := NormalizeCaptureOptions(CaptureOptions{
			DisplayID: 0,
			MaxWidth:  1280,
			Format:    "jpeg",
			Quality:   80,
			MaxBytes:  16 << 10, // impossibly tight for 1280x720 random noise
			Stream:    false,
			TileMode:  tm,
		})
		_, err := encodeWindowsFrame(opts, info, rect, 0, 1.0, noisy)
		if err == nil {
			t.Fatalf("Stream=false TileMode=%v expected hard error for tight MaxBytes=16KiB, got nil", tm)
		}
	}

	// 2. Stream=true with tight 64KiB MUST succeed cleanly and obey <= 1400 KiB hard cap with matching JPEG dimensions
	optsStream := NormalizeCaptureOptions(CaptureOptions{
		DisplayID:     0,
		MaxWidth:      1280,
		Format:        "jpeg",
		Quality:       92,
		MaxBytes:      64 << 10,
		Stream:        true,
		TileMode:      true,
		ForceKeyframe: true,
	})
	res, err := encodeWindowsFrame(optsStream, info, rect, 0, 1.0, noisy)
	if err != nil {
		t.Fatalf("Stream=true expected graceful degraded frame, got error: %v", err)
	}
	if len(res.Data) == 0 || len(res.Data) > streamProtocolHardCap {
		t.Fatalf("Stream=true bytes=%d exceeds protocol cap %d", len(res.Data), streamProtocolHardCap)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if cfg.Width != res.ImageWidth || cfg.Height != res.ImageHeight {
		t.Fatalf("Stream=true dim mismatch: jpeg=%dx%d meta=%dx%d", cfg.Width, cfg.Height, res.ImageWidth, res.ImageHeight)
	}

	// 3. Hard cap enforcement: a synthetic image whose Q=35 2x-downscaled JPEG still exceeds 1400 KiB MUST return error
	huge := makeDeterministicNoiseRGBA(4800, 3200, 777)
	data, _, _, herr := encodeBoundedStreamD(huge, 92, 2000<<10)
	if herr == nil && len(data) > streamProtocolHardCap {
		t.Fatalf("protocol hard cap violated: len=%d > %d", len(data), streamProtocolHardCap)
	}
}
