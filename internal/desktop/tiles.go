package desktop

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/jpeg"
)

const (
	// DefaultTileSize is the square tile grid dimension (in output pixels) for dirty-region diffing.
	DefaultTileSize = 128
	// maxDirtyAreaFraction falls back to a single full keyframe when more than 55% of the screen changed.
	maxDirtyAreaFraction = 0.55
)

// TilePatch describes one encoded dirty-region JPEG inside an incremental frame buffer.
type TilePatch struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	W      int `json:"w"`
	H      int `json:"h"`
	Offset int `json:"offset"`
	Length int `json:"length"`
}

// TileBaseline holds per-tile hashes of the previously encoded output frame.
type TileBaseline struct {
	Key     string
	Width   int
	Height  int
	TileSz  int
	Cols    int
	Rows    int
	Hashes  []uint64
	FrameID uint64
}

// ComputeTileHashes calculates a fast FNV-1a hash for every tile in img.
func ComputeTileHashes(img *image.RGBA, tileSize int) (cols, rows int, hashes []uint64) {
	if tileSize <= 0 {
		tileSize = DefaultTileSize
	}
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	cols = (w + tileSize - 1) / tileSize
	rows = (h + tileSize - 1) / tileSize
	hashes = make([]uint64, cols*rows)
	pix := img.Pix
	stride := img.Stride

	for ty := 0; ty < rows; ty++ {
		y0 := ty * tileSize
		y1 := y0 + tileSize
		if y1 > h {
			y1 = h
		}
		for tx := 0; tx < cols; tx++ {
			x0 := tx * tileSize
			x1 := x0 + tileSize
			if x1 > w {
				x1 = w
			}
			rowBytes := (x1 - x0) * 4
			hw := fnv.New64a()
			for y := y0; y < y1; y++ {
				off := y*stride + x0*4
				_, _ = hw.Write(pix[off : off+rowBytes])
			}
			hashes[ty*cols+tx] = hw.Sum64()
		}
	}
	return cols, rows, hashes
}

// DiffTileRects compares prev and next tile hashes and merges horizontally adjacent dirty tiles
// per row into coalesced dirty rectangles. Returns nil when no tiles changed.
func DiffTileRects(w, h, tileSize, cols, rows int, prev, next []uint64) (rects []image.Rectangle, dirtyArea int) {
	if len(prev) != len(next) || cols <= 0 || rows <= 0 {
		return nil, w * h
	}
	for ty := 0; ty < rows; ty++ {
		y0 := ty * tileSize
		y1 := y0 + tileSize
		if y1 > h {
			y1 = h
		}
		runStart := -1
		for tx := 0; tx <= cols; tx++ {
			changed := tx < cols && prev[ty*cols+tx] != next[ty*cols+tx]
			if changed && runStart < 0 {
				runStart = tx
			} else if !changed && runStart >= 0 {
				x0 := runStart * tileSize
				x1 := tx * tileSize
				if x1 > w {
					x1 = w
				}
				r := image.Rect(x0, y0, x1, y1)
				rects = append(rects, r)
				dirtyArea += r.Dx() * r.Dy()
				runStart = -1
			}
		}
	}
	return rects, dirtyArea
}

// EncodeDirtyTiles encodes each dirty rectangle as a JPEG into a single concatenated byte slice.
// Returns (nil, nil, false, nil) if encoding exceeds maxBytes or covers too much of the frame,
// signaling the caller to emit a single full keyframe instead.
func EncodeDirtyTiles(img *image.RGBA, rects []image.Rectangle, quality, maxBytes int) ([]byte, []TilePatch, bool, error) {
	if len(rects) == 0 {
		return nil, nil, false, nil
	}
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	totalArea := w * h
	dirtyArea := 0
	for _, r := range rects {
		dirtyArea += r.Dx() * r.Dy()
	}
	if totalArea > 0 && float64(dirtyArea) > float64(totalArea)*maxDirtyAreaFraction {
		return nil, nil, false, nil
	}

	var buf bytes.Buffer
	patches := make([]TilePatch, 0, len(rects))
	qOpts := &jpeg.Options{Quality: quality}
	for _, r := range rects {
		sub := img.SubImage(r)
		off := buf.Len()
		if err := jpeg.Encode(&buf, sub, qOpts); err != nil {
			return nil, nil, false, err
		}
		n := buf.Len() - off
		if maxBytes > 0 && buf.Len() > maxBytes {
			return nil, nil, false, nil
		}
		patches = append(patches, TilePatch{
			X:      r.Min.X,
			Y:      r.Min.Y,
			W:      r.Dx(),
			H:      r.Dy(),
			Offset: off,
			Length: n,
		})
	}
	return buf.Bytes(), patches, true, nil
}

// ScaleBGRAToRGBA converts top-down BGRA pixels (srcW x srcH) into RGBA (dstW x dstH)
// in a single pass using fixed-point bilinear interpolation, reusing dst when dimensions match.
func ScaleBGRAToRGBA(bgra []byte, srcW, srcH, dstW, dstH int, dst *image.RGBA) *image.RGBA {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 || len(bgra) < srcW*srcH*4 {
		return image.NewRGBA(image.Rect(0, 0, max(0, dstW), max(0, dstH)))
	}
	if dst == nil || dst.Bounds().Dx() != dstW || dst.Bounds().Dy() != dstH {
		dst = image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	}
	srcStride := srcW * 4
	dstPix := dst.Pix
	dstStride := dst.Stride

	// Fast 1:1 path: direct BGRA -> RGBA swap with zero interpolation.
	if srcW == dstW && srcH == dstH {
		for y := 0; y < dstH; y++ {
			sRow := y * srcStride
			dRow := y * dstStride
			for x := 0; x < dstW; x++ {
				si := sRow + x*4
				di := dRow + x*4
				dstPix[di+0] = bgra[si+2]
				dstPix[di+1] = bgra[si+1]
				dstPix[di+2] = bgra[si+0]
				dstPix[di+3] = 255
			}
		}
		return dst
	}

	// Precompute X source indices and 8-bit fixed-point weights [0..256].
	x0s := make([]int, dstW)
	x1s := make([]int, dstW)
	wxs := make([]int, dstW)
	xRatio := float64(srcW) / float64(dstW)
	yRatio := float64(srcH) / float64(dstH)

	for x := 0; x < dstW; x++ {
		sx := (float64(x)+0.5)*xRatio - 0.5
		if sx < 0 {
			sx = 0
		}
		x0 := int(sx)
		x1 := x0 + 1
		if x1 >= srcW {
			x1 = srcW - 1
		}
		x0s[x] = x0 * 4
		x1s[x] = x1 * 4
		wxs[x] = int((sx-float64(x0))*256.0 + 0.5)
	}

	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*yRatio - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= srcH {
			y1 = srcH - 1
		}
		wy := int((sy-float64(y0))*256.0 + 0.5)
		wy0 := 256 - wy

		row0 := y0 * srcStride
		row1 := y1 * srcStride
		dRow := y * dstStride

		for x := 0; x < dstW; x++ {
			wx := wxs[x]
			wx0 := 256 - wx

			w00 := wx0 * wy0
			w10 := wx * wy0
			w01 := wx0 * wy
			w11 := wx * wy

			i00 := row0 + x0s[x]
			i10 := row0 + x1s[x]
			i01 := row1 + x0s[x]
			i11 := row1 + x1s[x]

			di := dRow + x*4
			// BGRA source: index +2 = R, +1 = G, +0 = B.
			dstPix[di+0] = uint8((int(bgra[i00+2])*w00 + int(bgra[i10+2])*w10 + int(bgra[i01+2])*w01 + int(bgra[i11+2])*w11 + 32768) >> 16)
			dstPix[di+1] = uint8((int(bgra[i00+1])*w00 + int(bgra[i10+1])*w10 + int(bgra[i01+1])*w01 + int(bgra[i11+1])*w11 + 32768) >> 16)
			dstPix[di+2] = uint8((int(bgra[i00+0])*w00 + int(bgra[i10+0])*w10 + int(bgra[i01+0])*w01 + int(bgra[i11+0])*w11 + 32768) >> 16)
			dstPix[di+3] = 255
		}
	}
	return dst
}
