package desktop

import (
	"agentrelay/internal/controller"
	"agentrelay/internal/protocol"
	"encoding/json"
	"image"
	"os"
	"testing"
	"time"
)

// Run on demand. No live display, network, desktop input or external files.
func TestCursorReplay(t *testing.T) {
	if os.Getenv("AGENTRELAY_CURSOR_REPLAY") != "1" {
		t.Skip("run scripts/cursor_replay.py")
	}
	captureMu.Lock()
	defer captureMu.Unlock()
	original := tileBase
	defer func() { tileBase = original }()
	const w, h = 1280, 720
	bounds := Rect{Width: w, Height: h}
	background := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := background.PixOffset(x, y)
			copy(background.Pix[i:i+4], []byte{byte(x / 5), byte(y / 3), byte((x/24+y/24)%2*48 + 160), 255})
		}
	}
	frame := image.NewRGBA(background.Bounds())
	for _, scene := range []string{"stationary", "cursor", "mixed", "hover"} {
		for round := 1; round <= 3; round++ {
			for _, embedded := range []bool{round%2 == 1, round%2 != 1} {
				tileBase = TileBaseline{}
				opts := NormalizeCaptureOptions(CaptureOptions{DrawCursor: embedded, Stream: true, TileMode: true, Quality: 70, MaxWidth: w})
				var sizes, elapsed, metadata, headers []int64
				for i := 0; i < 110; i++ {
					copy(frame.Pix, background.Pix)
					if scene == "mixed" {
						// Independent application activity, away from the path of the cursor.
						for y := 20; y < 84; y++ {
							for x := 24; x < 120; x++ {
								frame.Pix[frame.PixOffset(x, y)] = byte(i * 31)
							}
						}
					}
					info := ScreenInfo{CursorX: 300, CursorY: 200}
					if scene != "stationary" {
						info.CursorX = 240 + i*17%995
						info.CursorY = 160 + i*11%535
					}
					if scene == "hover" {
						// The hovered row changes under the pointer, including the same tiles.
						for y := (info.CursorY / 48) * 48; y < min(h, (info.CursorY/48+1)*48); y++ {
							for x := 0; x < w; x++ {
								frame.Pix[frame.PixOffset(x, y)+1] = byte(32 + i)
							}
						}
					}
					start := time.Now()
					res, err := encodeWindowsFrame(opts, info, bounds, 0, 1, frame)
					ns := time.Since(start).Nanoseconds()
					if err != nil {
						t.Fatal(err)
					}
					if res.CursorImageX != info.CursorX || res.CursorImageY != info.CursorY || !res.CursorInImage {
						t.Fatal("bad cursor coordinates")
					}
					if i < 10 {
						continue
					}
					expectStatic := scene == "stationary" || (!embedded && scene == "cursor")
					if res.Unchanged != expectStatic || (len(res.Data) == 0) != expectStatic {
						t.Fatalf("unexpected pixels: %s embedded=%v i=%d", scene, embedded, i)
					}
					sizes = append(sizes, int64(len(res.Data)))
					elapsed = append(elapsed, ns)
					meta, header := replayOverhead(t, res, embedded)
					metadata = append(metadata, meta)
					headers = append(headers, header)
				}
				raw, err := json.Marshal(map[string]any{"scene": scene, "round": round, "embedded": embedded, "jpeg_bytes": sizes, "metadata_bytes": metadata, "ws_headers": headers, "post_scale_ns": elapsed})
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("REPLAY %s", raw)
			}
		}
	}
}

func TestSeparateCursorMetadata(t *testing.T) {
	captureMu.Lock()
	defer captureMu.Unlock()
	original := tileBase
	defer func() { tileBase = original }()
	tileBase = TileBaseline{}
	frame := image.NewRGBA(image.Rect(0, 0, 320, 180))
	opts := NormalizeCaptureOptions(CaptureOptions{Stream: true, TileMode: true})
	phases := 0
	opts.PixelsReady = func() { phases++ }
	for i, x := range []int{-320, -310, -321, -320} {
		opts.DrawCursor = i == 3
		res, err := encodeWindowsFrame(opts, ScreenInfo{CursorX: x}, Rect{Left: -320, Width: 320, Height: 180}, 1, 1.5, frame)
		if err != nil {
			t.Fatal(err)
		}
		if phases != i+1 || res.CursorInImage != (i != 2) || (i != 2 && res.CursorImageX != x+320) || res.CursorImageY != 0 || res.Unchanged != (i == 1 || i == 2) || res.Incremental {
			t.Fatalf("invalid transition %d", i)
		}
	}
}

// Model one local server-to-WebView delivery with fixed timing and bitrate
// values. This is not a measurement of relay traffic or lower-layer headers.
func replayOverhead(t *testing.T, r CaptureResult, embedded bool) (int64, int64) {
	t.Helper()
	c := r.CaptureRect
	resp := protocol.ScreenCaptureResp{
		DisplayID: r.DisplayID, ImageWidth: r.ImageWidth, ImageHeight: r.ImageHeight, DPIScale: r.DPIScale,
		CaptureRect:   protocol.ScreenRect{Left: c.Left, Top: c.Top, Width: c.Width, Height: c.Height},
		CursorInImage: r.CursorInImage, CursorImageX: r.CursorImageX, CursorImageY: r.CursorImageY,
		FrameID: r.FrameID, BaseFrameID: r.BaseFrameID, Incremental: r.Incremental, Unchanged: r.Unchanged,
		Timing: &protocol.CaptureTiming{},
	}
	for _, tile := range r.Tiles {
		resp.Tiles = append(resp.Tiles, protocol.TilePatch(tile))
	}
	m := controller.FrameDelivery{ConfigID: 1, Generation: 1, Separate: !embedded}
	b, err := json.Marshal(m.Metadata(resp, len(r.Data)))
	if err != nil {
		t.Fatal(err)
	}
	size := len(b) + 1 // WriteJSON adds a newline.
	header := func(n int) int {
		switch {
		case n == 0:
			return 0
		case n <= 125:
			return 2
		case n <= 65535:
			return 4
		default:
			return 10
		}
	}
	return int64(size), int64(header(size) + header(len(r.Data)))
}

func TestScaledCursorCornersAndScreenChange(t *testing.T) {
	captureMu.Lock()
	defer captureMu.Unlock()
	original := tileBase
	defer func() { tileBase = original }()
	tileBase = TileBaseline{}
	opts := NormalizeCaptureOptions(CaptureOptions{Stream: true, TileMode: true})
	for id, shape := range [][4]int{{3840, 2160, 1280, 720}, {2560, 1440, 1280, 720}, {2160, 3840, 720, 1280}, {1440, 2560, 720, 1280}} {
		w, h, ow, oh := shape[0], shape[1], shape[2], shape[3]
		area := Rect{Left: -w, Top: -h, Width: w, Height: h}
		frame := image.NewRGBA(image.Rect(0, 0, ow, oh))
		for i, pt := range [][4]int{{-w, -h, 0, 0}, {-1, -h, ow - 1, 0}, {-w, -1, 0, oh - 1}, {-1, -1, ow - 1, oh - 1}} {
			r, err := encodeWindowsFrame(opts, ScreenInfo{CursorX: pt[0], CursorY: pt[1]}, area, id, 1.5, frame)
			if err != nil || !r.CursorInImage || r.CursorImageX != pt[2] || r.CursorImageY != pt[3] || r.Unchanged != (i > 0) || r.Incremental {
				t.Fatalf("display=%d corner=%d err=%v", id, i, err)
			}
		}
	}
}
