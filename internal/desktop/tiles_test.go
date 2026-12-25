package desktop

import (
	"bytes"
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
