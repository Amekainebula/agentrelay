//go:build windows

package desktop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"sort"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	modUser32 = syscall.NewLazyDLL("user32.dll")
	modGdi32  = syscall.NewLazyDLL("gdi32.dll")
	modShcore = syscall.NewLazyDLL("shcore.dll")

	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = modUser32.NewProc("SetProcessDPIAware")
	procSetProcessDpiAwareness        = modShcore.NewProc("SetProcessDpiAwareness")
	procGetDpiForMonitor              = modShcore.NewProc("GetDpiForMonitor")

	procGetSystemMetrics    = modUser32.NewProc("GetSystemMetrics")
	procEnumDisplayMonitors = modUser32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = modUser32.NewProc("GetMonitorInfoW")
	procGetCursorPos        = modUser32.NewProc("GetCursorPos")
	procGetDC               = modUser32.NewProc("GetDC")
	procReleaseDC           = modUser32.NewProc("ReleaseDC")

	procCreateCompatibleDC     = modGdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = modGdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = modGdi32.NewProc("SelectObject")
	procDeleteObject           = modGdi32.NewProc("DeleteObject")
	procDeleteDC               = modGdi32.NewProc("DeleteDC")
	procBitBlt                 = modGdi32.NewProc("BitBlt")
	procGetDIBits              = modGdi32.NewProc("GetDIBits")
)

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	srccopy    = 0x00CC0020
	captureblt = 0x40000000

	biRGB         = 0
	dibRGBColors  = 0
	monitorPrim   = 1
	mdtEffective  = 0
	dpiCtxPerMon2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

type monitorInfoExW struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
	SzDevice  [32]uint16
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

var (
	dpiOnce            sync.Once
	captureMu          sync.Mutex
	lastCaptureAt      time.Time
	minCaptureInterval = 80 * time.Millisecond
	minStreamInterval  = 14 * time.Millisecond
	reusableBGRA       []byte
	reusableRGBA       *image.RGBA
	tileBase           TileBaseline
	enumMu             sync.Mutex
	enumResult         []Display
)

func ensureDPIAwareness() {
	dpiOnce.Do(func() {
		if procSetProcessDpiAwarenessContext.Find() == nil {
			r, _, _ := procSetProcessDpiAwarenessContext.Call(dpiCtxPerMon2)
			if r != 0 {
				return
			}
		}
		if procSetProcessDpiAwareness.Find() == nil {
			r, _, _ := procSetProcessDpiAwareness.Call(2) // PROCESS_PER_MONITOR_DPI_AWARE
			if r == 0 {
				return
			}
		}
		if procSetProcessDPIAware.Find() == nil {
			_, _, _ = procSetProcessDPIAware.Call()
		}
	})
}

func getSystemMetric(idx int) int {
	v, _, _ := procGetSystemMetrics.Call(uintptr(idx))
	return int(int32(v))
}

func getCursorPos() (int, int) {
	var pt winPoint
	if r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r != 0 {
		return int(pt.X), int(pt.Y)
	}
	return 0, 0
}

func getMonitorDPIScale(hmon uintptr) float64 {
	if procGetDpiForMonitor.Find() != nil {
		return 1.0
	}
	var dpiX, dpiY uint32
	r, _, _ := procGetDpiForMonitor.Call(hmon, mdtEffective, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
	if r != 0 || dpiX == 0 {
		return 1.0
	}
	return math.Round(float64(dpiX)/96.0*100) / 100
}

var monitorEnumCB = syscall.NewCallback(func(hmon, hdc, lprc, lparam uintptr) uintptr {
	var mi monitorInfoExW
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if r, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); r != 0 {
		name := syscall.UTF16ToString(mi.SzDevice[:])
		enumResult = append(enumResult, Display{
			Name:    name,
			Primary: (mi.DwFlags & monitorPrim) != 0,
			Bounds: Rect{
				Left:   int(mi.RcMonitor.Left),
				Top:    int(mi.RcMonitor.Top),
				Width:  int(mi.RcMonitor.Right - mi.RcMonitor.Left),
				Height: int(mi.RcMonitor.Bottom - mi.RcMonitor.Top),
			},
			WorkArea: Rect{
				Left:   int(mi.RcWork.Left),
				Top:    int(mi.RcWork.Top),
				Width:  int(mi.RcWork.Right - mi.RcWork.Left),
				Height: int(mi.RcWork.Bottom - mi.RcWork.Top),
			},
			DPIScale: getMonitorDPIScale(hmon),
		})
	}
	return 1
})

// Supported reports whether this host can capture screen and inject input.
func Supported() bool { return true }

// ListScreens enumerates all active Windows monitors and cursor position.
func ListScreens() (ScreenInfo, error) {
	ensureDPIAwareness()
	enumMu.Lock()
	enumResult = nil
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, monitorEnumCB, 0)
	displays := append([]Display(nil), enumResult...)
	enumMu.Unlock()

	sort.SliceStable(displays, func(i, j int) bool {
		if displays[i].Primary != displays[j].Primary {
			return displays[i].Primary
		}
		if displays[i].Bounds.Left != displays[j].Bounds.Left {
			return displays[i].Bounds.Left < displays[j].Bounds.Left
		}
		return displays[i].Bounds.Top < displays[j].Bounds.Top
	})
	for i := range displays {
		displays[i].ID = i
	}

	vrect := Rect{
		Left:   getSystemMetric(smXVirtualScreen),
		Top:    getSystemMetric(smYVirtualScreen),
		Width:  getSystemMetric(smCXVirtualScreen),
		Height: getSystemMetric(smCYVirtualScreen),
	}
	if len(displays) == 0 && vrect.Width > 0 && vrect.Height > 0 {
		displays = []Display{{
			ID:       0,
			Name:     "DISPLAY0",
			Primary:  true,
			Bounds:   vrect,
			WorkArea: vrect,
			DPIScale: 1.0,
		}}
	}
	cx, cy := getCursorPos()
	return ScreenInfo{
		Displays:    displays,
		VirtualRect: vrect,
		CursorX:     cx,
		CursorY:     cy,
	}, nil
}

// ReleaseCaptureBuffers frees cached capture/scaling buffers and resets the dirty-tile baseline.
// Safe to call when interactive desktop streaming stops or a controller disconnects.
func ReleaseCaptureBuffers() {
	captureMu.Lock()
	reusableBGRA = nil
	reusableRGBA = nil
	tileBase = TileBaseline{}
	captureMu.Unlock()
}

// CaptureScreen grabs a display, full virtual desktop, or cropped region as JPEG/PNG.
func CaptureScreen(opts CaptureOptions) (CaptureResult, error) {
	ensureDPIAwareness()
	opts = NormalizeCaptureOptions(opts)

	captureMu.Lock()
	defer captureMu.Unlock()
	minGap := minCaptureInterval
	if opts.Stream {
		minGap = minStreamInterval
	}
	if minGap > 0 && !lastCaptureAt.IsZero() {
		if wait := minGap - time.Since(lastCaptureAt); wait > 0 {
			time.Sleep(wait)
		}
	}
	defer func() { lastCaptureAt = time.Now() }()

	info, err := ListScreens()
	if err != nil {
		return CaptureResult{}, err
	}
	if info.VirtualRect.Width <= 0 || info.VirtualRect.Height <= 0 {
		return CaptureResult{}, errors.New("无法获取桌面分辨率（当前会话可能未连接到活动桌面或已锁屏）")
	}

	var rect Rect
	displayID := opts.DisplayID
	dpiScale := 1.0
	if opts.Region != nil && opts.Region.Width > 0 && opts.Region.Height > 0 {
		rect = intersectRect(*opts.Region, info.VirtualRect)
		if rect.Width <= 0 || rect.Height <= 0 {
			return CaptureResult{}, errors.New("指定的截图区域超出桌面范围")
		}
		displayID = -1
		if len(info.Displays) > 0 {
			dpiScale = info.Displays[0].DPIScale
		}
	} else if displayID == -1 {
		rect = info.VirtualRect
		if len(info.Displays) > 0 {
			dpiScale = info.Displays[0].DPIScale
		}
	} else {
		if displayID < 0 || displayID >= len(info.Displays) {
			return CaptureResult{}, fmt.Errorf("显示器编号 %d 不存在（共 %d 个显示器）", displayID, len(info.Displays))
		}
		rect = info.Displays[displayID].Bounds
		dpiScale = info.Displays[displayID].DPIScale
	}

	bgra, err := grabRectBGRA(rect)
	if err != nil {
		return CaptureResult{}, err
	}
	return encodeWindowsBGRA(opts, info, rect, displayID, dpiScale, bgra)
}

type frameSource struct {
	bgra   []byte
	width  int
	height int
}

// At 5:1 or greater reduction a bilinear sample sees only a small fraction
// of each source cell. Thin scrolling strokes alias into high-frequency JPEG
// noise. Average a bounded 4x4 footprint directly from this frame instead.
// Select by geometry alone so an adopted width reproduces the same hashes.
func scaleStreamBGRA(src []byte, sw, sh, w, h int, dst *image.RGBA) *image.RGBA {
	if w <= 0 || h <= 0 || sw/w < 5 || sh/h < 5 || len(src) < sw*sh*4 {
		return ScaleBGRAToRGBA(src, sw, sh, w, h, dst)
	}
	if dst == nil || dst.Rect.Dx() != w || dst.Rect.Dy() != h {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	for y := 0; y < h; y++ {
		top := (2*y+1)*sh/(2*h) - 2
		for x := 0; x < w; x++ {
			left := (2*x+1)*sw/(2*w) - 2
			var r, g, b int
			for row := top; row < top+4; row++ {
				start := (row*sw + left) * 4
				block := src[start : start+16]
				for j := 0; j < 16; j += 4 {
					b += int(block[j])
					g += int(block[j+1])
					r += int(block[j+2])
				}
			}
			i := y*dst.Stride + 4*x
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = byte((r+8)/16), byte((g+8)/16), byte((b+8)/16), 255
		}
	}
	return dst
}

// encodeWindowsBGRA scales top-down BGRA pixels of a single frame and runs tile/JPEG encoding.
// The caller owns captureMu and guarantees bgra remains valid for the duration of the call.
func encodeWindowsBGRA(opts CaptureOptions, info ScreenInfo, rect Rect, displayID int, dpiScale float64, bgra []byte) (CaptureResult, error) {
	outW, outH := rect.Width, rect.Height
	if rect.Width > opts.MaxWidth {
		outW = opts.MaxWidth
		outH = scaledHeightForWidth(rect.Width, rect.Height, outW)
	}
	scale := ScaleBGRAToRGBA
	if opts.Stream && opts.TileMode {
		scale = scaleStreamBGRA
	}
	reusableRGBA = scale(bgra, rect.Width, rect.Height, outW, outH, reusableRGBA)
	src := &frameSource{
		bgra:   bgra,
		width:  rect.Width,
		height: rect.Height,
	}
	return encodeWindowsFrameWithSource(opts, info, rect, displayID, dpiScale, reusableRGBA, src)
}

// encodeWindowsFrame is the post-scaling stage. The caller owns captureMu,
// including the tile baseline. Tests can supply reproducible in-memory pixels.
func encodeWindowsFrame(opts CaptureOptions, info ScreenInfo, rect Rect, displayID int, dpiScale float64, outImg *image.RGBA) (CaptureResult, error) {
	return encodeWindowsFrameWithSource(opts, info, rect, displayID, dpiScale, outImg, nil)
}

func encodeWindowsFrameWithSource(opts CaptureOptions, info ScreenInfo, rect Rect, displayID int, dpiScale float64, outImg *image.RGBA, src *frameSource) (CaptureResult, error) {
	outW, outH := outImg.Bounds().Dx(), outImg.Bounds().Dy()

	curImgX, curImgY, curIn := ScreenToImage(info.CursorX, info.CursorY, rect, outW, outH)
	if curIn && opts.DrawCursor {
		drawCursorMarker(outImg, curImgX, curImgY)
	}

	// Dirty-tile incremental path for interactive JPEG streaming.
	if opts.PixelsReady != nil {
		opts.PixelsReady()
	}
	if opts.TileMode && opts.Format == "jpeg" {
		// Tile hashes cover pixels. Changing JPEG quality must not invalidate the baseline.
		tileKey := fmt.Sprintf("%d:%d,%d,%d,%d:%dx%d:c%t", displayID, rect.Left, rect.Top, rect.Width, rect.Height, outW, outH, opts.DrawCursor)
		cols, rows, hashes := ComputeTileHashes(outImg, DefaultTileSize)
		sameBase := !opts.ForceKeyframe && tileBase.FrameID > 0 && tileBase.Key == tileKey && tileBase.Cols == cols && tileBase.Rows == rows && len(tileBase.Hashes) == len(hashes)
		if sameBase {
			rects, _ := DiffTileRects(outW, outH, DefaultTileSize, cols, rows, tileBase.Hashes, hashes)
			if len(rects) == 0 {
				return CaptureResult{
					MimeType:      "image/jpeg",
					DisplayID:     displayID,
					CaptureRect:   rect,
					ImageWidth:    outW,
					ImageHeight:   outH,
					DPIScale:      dpiScale,
					CursorX:       info.CursorX,
					CursorY:       info.CursorY,
					CursorInImage: curIn,
					CursorImageX:  curImgX,
					CursorImageY:  curImgY,
					FrameID:       tileBase.FrameID,
					BaseFrameID:   tileBase.FrameID,
					Unchanged:     true,
				}, nil
			}
			tileBytes, patches, ok, terr := EncodeDirtyTiles(outImg, rects, opts.Quality, opts.MaxBytes)
			if terr != nil {
				return CaptureResult{}, terr
			}
			if ok {
				baseID := tileBase.FrameID
				tileBase.FrameID++
				tileBase.Hashes = hashes
				return CaptureResult{
					Data:          tileBytes,
					MimeType:      "image/jpeg",
					DisplayID:     displayID,
					CaptureRect:   rect,
					ImageWidth:    outW,
					ImageHeight:   outH,
					DPIScale:      dpiScale,
					CursorX:       info.CursorX,
					CursorY:       info.CursorY,
					CursorInImage: curIn,
					CursorImageX:  curImgX,
					CursorImageY:  curImgY,
					FrameID:       tileBase.FrameID,
					BaseFrameID:   baseID,
					Incremental:   true,
					Tiles:         patches,
				}, nil
			}
		}

		// Emit a full JPEG keyframe and establish the tile baseline on the exact encoded image.
		var (
			data           []byte
			mime           string
			finalW, finalH int
			finalImg       *image.RGBA
			err            error
		)
		if opts.Stream {
			var rescale func(nw, nh int) *image.RGBA
			if src != nil && len(src.bgra) >= src.width*src.height*4 && src.width > 0 && src.height > 0 {
				rescale = func(nw, nh int) *image.RGBA {
					// Single-pass resampling from the same frame's original BGRA with identical rounding and cursor overlay.
					img := scaleStreamBGRA(src.bgra, src.width, src.height, nw, nh, nil)
					if opts.DrawCursor {
						if cx, cy, in := ScreenToImage(info.CursorX, info.CursorY, rect, nw, nh); in {
							drawCursorMarker(img, cx, cy)
						}
					}
					return img
				}
			}
			data, mime, finalImg, err = encodeBoundedStreamWithRescaler(outImg, rect.Width, rect.Height, opts.Quality, opts.MaxBytes, rescale)
			if err == nil {
				finalW, finalH = finalImg.Bounds().Dx(), finalImg.Bounds().Dy()
			}
		} else {
			data, mime, finalW, finalH, err = encodeBounded(outImg, "jpeg", opts.Quality, opts.MaxBytes)
			finalImg = outImg
		}
		if err != nil {
			return CaptureResult{}, err
		}
		if curIn && (finalW != outW || finalH != outH) {
			curImgX, curImgY, _ = ScreenToImage(info.CursorX, info.CursorY, rect, finalW, finalH)
		}
		tileBase.FrameID++
		if finalW == outW && finalH == outH {
			tileBase.Key = tileKey
			tileBase.Width = outW
			tileBase.Height = outH
			tileBase.TileSz = DefaultTileSize
			tileBase.Cols = cols
			tileBase.Rows = rows
			tileBase.Hashes = hashes
		} else if opts.Stream && finalImg != nil {
			fCols, fRows, fHashes := ComputeTileHashes(finalImg, DefaultTileSize)
			tileBase.Key = fmt.Sprintf("%d:%d,%d,%d,%d:%dx%d:c%t", displayID, rect.Left, rect.Top, rect.Width, rect.Height, finalW, finalH, opts.DrawCursor)
			tileBase.Width = finalW
			tileBase.Height = finalH
			tileBase.TileSz = DefaultTileSize
			tileBase.Cols = fCols
			tileBase.Rows = fRows
			tileBase.Hashes = fHashes
		} else {
			// encodeBounded downscaled to fit MaxBytes; force next frame to establish fresh baseline.
			tileBase.Key = ""
			tileBase.Hashes = nil
		}
		return CaptureResult{
			Data:          data,
			MimeType:      mime,
			DisplayID:     displayID,
			CaptureRect:   rect,
			ImageWidth:    finalW,
			ImageHeight:   finalH,
			DPIScale:      dpiScale,
			CursorX:       info.CursorX,
			CursorY:       info.CursorY,
			CursorInImage: curIn,
			CursorImageX:  curImgX,
			CursorImageY:  curImgY,
			FrameID:       tileBase.FrameID,
		}, nil
	}

	var frameHash string
	if opts.PrevHash != "" {
		frameHash = hashFrame(outImg, rect, displayID, curIn, curImgX, curImgY, opts.DrawCursor)
		if frameHash == opts.PrevHash {
			mime := "image/jpeg"
			if opts.Format == "png" {
				mime = "image/png"
			}
			return CaptureResult{
				MimeType:      mime,
				DisplayID:     displayID,
				CaptureRect:   rect,
				ImageWidth:    outW,
				ImageHeight:   outH,
				DPIScale:      dpiScale,
				CursorX:       info.CursorX,
				CursorY:       info.CursorY,
				CursorInImage: curIn,
				CursorImageX:  curImgX,
				CursorImageY:  curImgY,
				FrameHash:     frameHash,
				Unchanged:     true,
			}, nil
		}
	}

	data, mime, finalW, finalH, err := encodeBounded(outImg, opts.Format, opts.Quality, opts.MaxBytes)
	if err != nil {
		return CaptureResult{}, err
	}

	// Recompute cursor image position if encodeBounded had to downscale to fit MaxBytes.
	if curIn && (finalW != outW || finalH != outH) {
		curImgX, curImgY, _ = ScreenToImage(info.CursorX, info.CursorY, rect, finalW, finalH)
	}

	return CaptureResult{
		Data:          data,
		MimeType:      mime,
		DisplayID:     displayID,
		CaptureRect:   rect,
		ImageWidth:    finalW,
		ImageHeight:   finalH,
		DPIScale:      dpiScale,
		CursorX:       info.CursorX,
		CursorY:       info.CursorY,
		CursorInImage: curIn,
		CursorImageX:  curImgX,
		CursorImageY:  curImgY,
		FrameHash:     frameHash,
	}, nil
}

func hashFrame(img *image.RGBA, rect Rect, displayID int, curIn bool, curX, curY int, drawCursor bool) string {
	h := fnv.New64a()
	var meta [40]byte
	binary.LittleEndian.PutUint32(meta[0:4], uint32(displayID))
	binary.LittleEndian.PutUint32(meta[4:8], uint32(rect.Left))
	binary.LittleEndian.PutUint32(meta[8:12], uint32(rect.Top))
	binary.LittleEndian.PutUint32(meta[12:16], uint32(rect.Width))
	binary.LittleEndian.PutUint32(meta[16:20], uint32(rect.Height))
	binary.LittleEndian.PutUint32(meta[20:24], uint32(img.Bounds().Dx()))
	binary.LittleEndian.PutUint32(meta[24:28], uint32(img.Bounds().Dy()))
	if drawCursor && curIn {
		binary.LittleEndian.PutUint32(meta[28:32], 1)
		binary.LittleEndian.PutUint32(meta[32:36], uint32(curX))
		binary.LittleEndian.PutUint32(meta[36:40], uint32(curY))
	}
	_, _ = h.Write(meta[:])
	_, _ = h.Write(img.Pix)
	return strconv.FormatUint(h.Sum64(), 16)
}

func grabRectBGRA(r Rect) ([]byte, error) {
	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, errors.New("GetDC(0) 失败")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, errors.New("CreateCompatibleDC 失败")
	}
	defer procDeleteDC.Call(hdcMem)

	hbm, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(r.Width), uintptr(r.Height))
	if hbm == 0 {
		return nil, errors.New("CreateCompatibleBitmap 失败")
	}
	defer procDeleteObject.Call(hbm)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hbm)
	defer procSelectObject.Call(hdcMem, oldObj)

	ok, _, err := procBitBlt.Call(
		hdcMem, 0, 0, uintptr(r.Width), uintptr(r.Height),
		hdcScreen, uintptr(int32(r.Left)), uintptr(int32(r.Top)),
		srccopy|captureblt,
	)
	if ok == 0 {
		return nil, fmt.Errorf("BitBlt 抓屏失败（可能处于锁屏或 UAC 安全桌面）: %v", err)
	}

	var bi bitmapInfo
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth = int32(r.Width)
	bi.BmiHeader.BiHeight = -int32(r.Height) // top-down DIB
	bi.BmiHeader.BiPlanes = 1
	bi.BmiHeader.BiBitCount = 32
	bi.BmiHeader.BiCompression = biRGB

	need := r.Width * r.Height * 4
	if cap(reusableBGRA) < need {
		reusableBGRA = make([]byte, need)
	}
	buf := reusableBGRA[:need]
	lines, _, err := procGetDIBits.Call(
		hdcMem, hbm, 0, uintptr(r.Height),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
	)
	if lines == 0 {
		return nil, fmt.Errorf("GetDIBits 读取像素失败: %v", err)
	}
	return buf, nil
}

func scaleRGBA(src *image.RGBA, dstW, dstH int) *image.RGBA {
	srcW := src.Bounds().Dx()
	srcH := src.Bounds().Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xRatio := float64(srcW) / float64(dstW)
	yRatio := float64(srcH) / float64(dstH)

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
		wy := sy - float64(y0)
		wy0 := 1.0 - wy

		row0 := y0 * src.Stride
		row1 := y1 * src.Stride
		dRow := y * dst.Stride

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
			wx := sx - float64(x0)
			wx0 := 1.0 - wx

			i00 := row0 + x0*4
			i10 := row0 + x1*4
			i01 := row1 + x0*4
			i11 := row1 + x1*4

			w00 := wx0 * wy0
			w10 := wx * wy0
			w01 := wx0 * wy
			w11 := wx * wy

			di := dRow + x*4
			dst.Pix[di+0] = uint8(float64(src.Pix[i00+0])*w00 + float64(src.Pix[i10+0])*w10 + float64(src.Pix[i01+0])*w01 + float64(src.Pix[i11+0])*w11)
			dst.Pix[di+1] = uint8(float64(src.Pix[i00+1])*w00 + float64(src.Pix[i10+1])*w10 + float64(src.Pix[i01+1])*w01 + float64(src.Pix[i11+1])*w11)
			dst.Pix[di+2] = uint8(float64(src.Pix[i00+2])*w00 + float64(src.Pix[i10+2])*w10 + float64(src.Pix[i01+2])*w01 + float64(src.Pix[i11+2])*w11)
			dst.Pix[di+3] = 255
		}
	}
	return dst
}

// drawCursorMarker overlays a crisp blue/white ring & center dot at the live cursor position.
func drawCursorMarker(img *image.RGBA, cx, cy int) {
	b := img.Bounds()
	outerR := 9
	innerR := 6
	dotR := 2
	white := color.RGBA{255, 255, 255, 255}
	blue := color.RGBA{0x15, 0x59, 0xED, 255}
	for dy := -outerR; dy <= outerR; dy++ {
		y := cy + dy
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for dx := -outerR; dx <= outerR; dx++ {
			x := cx + dx
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			d2 := dx*dx + dy*dy
			switch {
			case d2 <= dotR*dotR:
				img.SetRGBA(x, y, blue)
			case d2 >= innerR*innerR && d2 <= (innerR+2)*(innerR+2):
				img.SetRGBA(x, y, blue)
			case d2 > (innerR+2)*(innerR+2) && d2 <= outerR*outerR:
				img.SetRGBA(x, y, white)
			}
		}
	}
}

const streamProtocolHardCap = 1400 << 10

func scaledHeightForWidth(srcW, srcH, dstW int) int {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 {
		return 1
	}
	h := int(math.Round(float64(srcH) * float64(dstW) / float64(srcW)))
	if h < 1 {
		h = 1
	}
	return h
}

func encodeBoundedStreamWithRescaler(img *image.RGBA, aspectW, aspectH, quality, maxBytes int, rescale func(nw, nh int) *image.RGBA) ([]byte, string, *image.RGBA, error) {
	if img == nil {
		return nil, "", nil, errors.New("空图像")
	}
	b := img.Bounds()
	if aspectW <= 0 || aspectH <= 0 {
		aspectW, aspectH = b.Dx(), b.Dy()
	}
	q := quality
	if q <= 0 {
		q = 80
	} else if q < 30 {
		q = 30
	} else if q > 95 {
		q = 95
	}
	targetLimit := maxBytes
	if targetLimit <= 0 || targetLimit > streamProtocolHardCap {
		targetLimit = streamProtocolHardCap
	}

	cur := img
	downscales := 0
	const maxDownscales = 2
	var (
		lastBuf []byte
		lastImg *image.RGBA
	)
	for attempt := 0; attempt < 8; attempt++ {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, cur, &jpeg.Options{Quality: q}); err != nil {
			return nil, "", nil, err
		}
		lastBuf = buf.Bytes()
		lastImg = cur
		if len(lastBuf) <= targetLimit {
			return lastBuf, "image/jpeg", lastImg, nil
		}
		if q > 35 {
			q -= 15
			if q < 35 {
				q = 35
			}
			continue
		}
		if downscales >= maxDownscales {
			break
		}
		curW := cur.Bounds().Dx()
		curH := cur.Bounds().Dy()
		nw := int(math.Round(float64(curW) * 0.78))
		if nw >= curW {
			nw = curW - 1
		}
		if nw < 320 {
			break
		}
		nh := scaledHeightForWidth(aspectW, aspectH, nw)
		minH := 180
		if curH < minH {
			minH = curH
		}
		if nh < minH {
			break
		}
		if rescale != nil {
			cur = rescale(nw, nh)
		} else {
			// Single-pass rescale from original img when raw BGRA is unavailable.
			cur = scaleRGBA(img, nw, nh)
		}
		downscales++
	}
	if len(lastBuf) > 0 && len(lastBuf) <= streamProtocolHardCap && lastImg != nil {
		return lastBuf, "image/jpeg", lastImg, nil
	}
	return nil, "", nil, errors.New("截图超过单帧大小上限")
}

func encodeBounded(img *image.RGBA, format string, quality, maxBytes int) ([]byte, string, int, int, error) {
	cur := img
	q := quality
	for attempt := 0; attempt < 5; attempt++ {
		var buf bytes.Buffer
		var mime string
		var err error
		if format == "png" && attempt == 0 {
			mime = "image/png"
			err = png.Encode(&buf, cur)
		} else {
			mime = "image/jpeg"
			err = jpeg.Encode(&buf, cur, &jpeg.Options{Quality: q})
		}
		if err != nil {
			return nil, "", 0, 0, err
		}
		if buf.Len() <= maxBytes {
			return buf.Bytes(), mime, cur.Bounds().Dx(), cur.Bounds().Dy(), nil
		}
		if q > 35 {
			q -= 15
			if q < 35 {
				q = 35
			}
		} else {
			nw := int(float64(cur.Bounds().Dx()) * 0.78)
			nh := int(float64(cur.Bounds().Dy()) * 0.78)
			if nw < 320 || nh < 180 {
				return buf.Bytes(), mime, cur.Bounds().Dx(), cur.Bounds().Dy(), nil
			}
			cur = scaleRGBA(cur, nw, nh)
		}
	}
	return nil, "", 0, 0, errors.New("截图超过单帧大小上限")
}

func intersectRect(a, b Rect) Rect {
	left := maxInt(a.Left, b.Left)
	top := maxInt(a.Top, b.Top)
	right := minInt(a.Left+a.Width, b.Left+b.Width)
	bottom := minInt(a.Top+a.Height, b.Top+b.Height)
	if right <= left || bottom <= top {
		return Rect{}
	}
	return Rect{Left: left, Top: top, Width: right - left, Height: bottom - top}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
