package desktop

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestDirtyTilesDiffCoalesceAndEncode(t *testing.T) {
	w, h := 640, 360
	img1 := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img1.SetRGBA(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 120, 255})
		}
	}
	cols, rows, h1 := ComputeTileHashes(img1, DefaultTileSize)
	if cols != 5 || rows != 3 || len(h1) != 15 {
		t.Fatalf("unexpected grid %dx%d len=%d", cols, rows, len(h1))
	}

	// Identical image yields zero dirty rects.
	rects, area := DiffTileRects(w, h, DefaultTileSize, cols, rows, h1, h1)
	if len(rects) != 0 || area != 0 {
		t.Fatalf("expected 0 dirty rects for identical frame, got %v area=%d", rects, area)
	}

	// Modify two horizontally adjacent tiles in row 1 -> should coalesce into 1 strip rect of width 256.
	img2 := image.NewRGBA(img1.Rect)
	copy(img2.Pix, img1.Pix)
	for y := 140; y < 180; y++ {
		for x := 150; x < 310; x++ {
			img2.SetRGBA(x, y, color.RGBA{255, 40, 40, 255})
		}
	}
	_, _, h2 := ComputeTileHashes(img2, DefaultTileSize)
	rects, _ = DiffTileRects(w, h, DefaultTileSize, cols, rows, h1, h2)
	if len(rects) != 1 || rects[0] != image.Rect(128, 128, 384, 256) {
		t.Fatalf("expected 1 coalesced dirty strip (128,128)-(384,256), got %v", rects)
	}

	data, patches, ok, err := EncodeDirtyTiles(img2, rects, 70, 512<<10)
	if err != nil || !ok || len(patches) != 1 {
		t.Fatalf("EncodeDirtyTiles failed: ok=%v patches=%v err=%v", ok, patches, err)
	}
	p := patches[0]
	if p.X != 128 || p.Y != 128 || p.W != 256 || p.H != 128 || p.Offset != 0 || p.Length != len(data) {
		t.Fatalf("unexpected tile patch: %+v (len=%d)", p, len(data))
	}
	decoded, err := jpeg.Decode(bytes.NewReader(data[p.Offset : p.Offset+p.Length]))
	if err != nil {
		t.Fatalf("decode tile JPEG failed: %v", err)
	}
	if decoded.Bounds().Dx() != 256 || decoded.Bounds().Dy() != 128 {
		t.Fatalf("decoded tile size = %v, want 256x128", decoded.Bounds())
	}

	// Full-frame JPEG comparison should confirm incremental tile is substantially smaller.
	var fullBuf bytes.Buffer
	_ = jpeg.Encode(&fullBuf, img2, &jpeg.Options{Quality: 70})
	t.Logf("full JPEG=%d bytes, dirty-tile JPEG=%d bytes (%.1f%%)", fullBuf.Len(), len(data), float64(len(data))*100/float64(fullBuf.Len()))
}

func TestScaleBGRAToRGBA(t *testing.T) {
	// 4x4 solid BGRA (B=10, G=120, R=230, A=0) -> 2x2 RGBA should be (R=230, G=120, B=10, A=255).
	bgra := make([]byte, 4*4*4)
	for i := 0; i < len(bgra); i += 4 {
		bgra[i+0] = 10
		bgra[i+1] = 120
		bgra[i+2] = 230
		bgra[i+3] = 0
	}
	out := ScaleBGRAToRGBA(bgra, 4, 4, 2, 2, nil)
	if out.Bounds().Dx() != 2 || out.Bounds().Dy() != 2 {
		t.Fatalf("unexpected scaled bounds: %v", out.Bounds())
	}
	c := out.RGBAAt(1, 1)
	if c.R != 230 || c.G != 120 || c.B != 10 || c.A != 255 {
		t.Fatalf("unexpected RGBA pixel: %+v, want {230 120 10 255}", c)
	}
}

func TestScaleRGBAToRGBAAndCrop(t *testing.T) {
	// 4x4 RGBA where pixel (x,y) = (x*60, y*60, 100, 0).
	rgba := make([]byte, 4*4*4)
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			off := (y*4 + x) * 4
			rgba[off+0] = uint8(x * 60)
			rgba[off+1] = uint8(y * 60)
			rgba[off+2] = 100
			rgba[off+3] = 0
		}
	}
	// 1:1 path preserves RGB and forces opaque alpha.
	same := ScaleRGBAToRGBA(rgba, 4, 4, 4, 4, nil)
	if c := same.RGBAAt(2, 3); c.R != 120 || c.G != 180 || c.B != 100 || c.A != 255 {
		t.Fatalf("unexpected 1:1 RGBA pixel: %+v", c)
	}
	// Crop 2x2 from (2,2) and downscale to 1x1.
	cropped := CropPixelBuffer(rgba, 4, 4, Rect{Left: 2, Top: 2, Width: 2, Height: 2})
	scaled := ScaleRGBAToRGBA(cropped, 2, 2, 1, 1, nil)
	if c := scaled.RGBAAt(0, 0); c.R != 150 || c.G != 150 || c.B != 100 || c.A != 255 {
		t.Fatalf("unexpected cropped+scaled RGBA pixel: %+v, want {150 150 100 255}", c)
	}
}

func TestParseAndroidRawScreencapAndFitBounded(t *testing.T) {
	// Android 10+ 16-byte header.
	w, h := 32, 64
	raw16 := make([]byte, 16+w*h*4)
	binary.LittleEndian.PutUint32(raw16[0:4], uint32(w))
	binary.LittleEndian.PutUint32(raw16[4:8], uint32(h))
	binary.LittleEndian.PutUint32(raw16[8:12], 1)
	binary.LittleEndian.PutUint32(raw16[12:16], 1)
	raw16[16] = 0xAB
	pw, ph, fmtCode, pix, err := ParseAndroidRawScreencap(raw16)
	if err != nil || pw != w || ph != h || fmtCode != 1 || len(pix) != w*h*4 || pix[0] != 0xAB {
		t.Fatalf("ParseAndroidRawScreencap 16-byte failed: %dx%d fmt=%d len=%d err=%v", pw, ph, fmtCode, len(pix), err)
	}

	// Legacy Android 12-byte header.
	raw12 := make([]byte, 12+w*h*4)
	binary.LittleEndian.PutUint32(raw12[0:4], uint32(w))
	binary.LittleEndian.PutUint32(raw12[4:8], uint32(h))
	binary.LittleEndian.PutUint32(raw12[8:12], 1)
	raw12[12] = 0xCD
	pw, ph, fmtCode, pix, err = ParseAndroidRawScreencap(raw12)
	if err != nil || pw != w || ph != h || fmtCode != 1 || len(pix) != w*h*4 || pix[0] != 0xCD {
		t.Fatalf("ParseAndroidRawScreencap 12-byte failed: %dx%d fmt=%d len=%d err=%v", pw, ph, fmtCode, len(pix), err)
	}

	// Truncated buffer must fail.
	if _, _, _, _, err := ParseAndroidRawScreencap(raw16[:100]); err == nil {
		t.Fatal("expected truncated raw screencap to fail")
	}

	// Portrait 1080x2400 bounded by 1280 -> 576x1280; landscape 1920x1080 bounded by 1280 -> 1280x720.
	dw, dh := FitBoundedDimensions(1080, 2400, 1280)
	if dw != 576 || dh != 1280 {
		t.Fatalf("FitBoundedDimensions portrait = %dx%d, want 576x1280", dw, dh)
	}
	dw, dh = FitBoundedDimensions(1920, 1080, 1280)
	if dw != 1280 || dh != 720 {
		t.Fatalf("FitBoundedDimensions landscape = %dx%d, want 1280x720", dw, dh)
	}
}
