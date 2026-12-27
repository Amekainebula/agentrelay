package desktop

import (
	"bytes"
	"image"
	"image/jpeg"
	"math/rand"
	"testing"
)

func TestSchemeDEncodedDimensions(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	rand.New(rand.NewSource(123)).Read(img.Pix)
	for _, q := range []int{70, 80, 81, 85, 90, 92} {
		for _, limit := range []int{64 << 10, 320 << 10} {
			data, _, reported, err := encodeBoundedStreamD(img, q, limit)
			if err != nil {
				t.Error(err)
				continue
			}
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("Q=%d limit=%d actual=%dx%d metadata=%dx%d bytes=%d", q, limit, cfg.Width, cfg.Height, reported.Rect.Dx(), reported.Rect.Dy(), len(data))
			if cfg.Width != reported.Rect.Dx() || cfg.Height != reported.Rect.Dy() {
				t.Errorf("size mismatch Q=%d limit=%d", q, limit)
			}
		}
	}
}

// Test the stream encoder without access to the original raw surface.
func encodeBoundedStreamD(img *image.RGBA, quality, maxBytes int) ([]byte, string, *image.RGBA, error) {
	b := img.Bounds()
	return encodeBoundedStreamWithRescaler(img, b.Dx(), b.Dy(), quality, maxBytes, nil)
}
