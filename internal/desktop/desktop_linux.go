//go:build linux

package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	androidScreencapBin = "/system/bin/screencap"
	androidInputBin     = "/system/bin/input"
	androidWMBin        = "/system/bin/wm"
	androidCmdBin       = "/system/bin/cmd"
	androidShellUID     = 2000
)

var (
	errLinuxNoRootDesktop = errors.New("当前 Linux/Android 环境未启用特权远程屏幕操控（需要 Root 或 Shizuku 权限运行且存在 /system/bin/screencap 与 /system/bin/input）")

	linuxCaptureMu     sync.Mutex
	linuxLastCaptureAt time.Time
	linuxReusableRGBA  *image.RGBA
	linuxTileBase      TileBaseline
	linuxScreenW       int
	linuxScreenH       int

	linuxInputMu   sync.Mutex
	linuxCursorX   int
	linuxCursorY   int
	linuxDownState androidDownState
	linuxHeldMods  = map[string]bool{}
	wmSizeOverride = regexp.MustCompile(`Override size:\s*(\d+)x(\d+)`)
	wmSizePhysical = regexp.MustCompile(`Physical size:\s*(\d+)x(\d+)`)
)

type androidDownState struct {
	active bool
	button string
	x, y   int
	at     time.Time
}

func fileExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && (info.Mode()&0o111) != 0
}

func androidPrivilegedDesktopAvailable() bool {
	uid := os.Geteuid()
	return (uid == 0 || uid == androidShellUID) && fileExecutable(androidScreencapBin) && fileExecutable(androidInputBin)
}

// Supported reports whether this Linux/Android host can capture screen and inject input.
func Supported() bool {
	return androidPrivilegedDesktopAvailable()
}

func queryAndroidScreenSize() (int, int, error) {
	linuxCaptureMu.Lock()
	w, h := linuxScreenW, linuxScreenH
	linuxCaptureMu.Unlock()
	if w >= 16 && h >= 16 {
		return w, h, nil
	}
	if fileExecutable(androidWMBin) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		out, err := exec.CommandContext(ctx, androidWMBin, "size").CombinedOutput()
		cancel()
		if err == nil {
			s := string(out)
			if m := wmSizeOverride.FindStringSubmatch(s); len(m) == 3 {
				pw, _ := strconv.Atoi(m[1])
				ph, _ := strconv.Atoi(m[2])
				if pw >= 16 && ph >= 16 {
					return pw, ph, nil
				}
			}
			if m := wmSizePhysical.FindStringSubmatch(s); len(m) == 3 {
				pw, _ := strconv.Atoi(m[1])
				ph, _ := strconv.Atoi(m[2])
				if pw >= 16 && ph >= 16 {
					return pw, ph, nil
				}
			}
		}
	}
	// Fallback: probe dimensions from one raw screencap.
	raw, err := runAndroidScreencap()
	if err != nil {
		return 0, 0, err
	}
	sw, sh, _, _, err := ParseAndroidRawScreencap(raw)
	if err != nil {
		return 0, 0, err
	}
	linuxCaptureMu.Lock()
	linuxScreenW, linuxScreenH = sw, sh
	linuxCaptureMu.Unlock()
	return sw, sh, nil
}

func runAndroidScreencap() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, androidScreencapBin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, fmt.Errorf("Android 抓屏失败: %s (%v)", detail, err)
		}
		return nil, fmt.Errorf("Android 抓屏失败: %v", err)
	}
	return stdout.Bytes(), nil
}

func runAndroidInput(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, androidInputBin, args...).CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if strings.Contains(detail, "INJECT_EVENTS") || strings.Contains(detail, "SecurityException") {
			return errors.New("Android 系统拦截了触控/按键注入（小米/HyperOS 请在「开发者选项」开启「USB 调试（安全设置）」）")
		}
		if detail != "" {
			return fmt.Errorf("Android 输入注入失败: %s (%v)", detail, err)
		}
		return fmt.Errorf("Android 输入注入失败: %v", err)
	}
	return nil
}

// ListScreens returns the primary Android display dimensions.
func ListScreens() (ScreenInfo, error) {
	if !androidPrivilegedDesktopAvailable() {
		return ScreenInfo{}, errLinuxNoRootDesktop
	}
	w, h, err := queryAndroidScreenSize()
	if err != nil {
		return ScreenInfo{}, err
	}
	rect := Rect{Left: 0, Top: 0, Width: w, Height: h}
	linuxInputMu.Lock()
	cx, cy := linuxCursorX, linuxCursorY
	linuxInputMu.Unlock()
	cx, cy = rect.Clamp(cx, cy)
	return ScreenInfo{
		Displays: []Display{{
			ID:       0,
			Name:     "Android Screen",
			Primary:  true,
			Bounds:   rect,
			WorkArea: rect,
			DPIScale: 1.0,
		}},
		VirtualRect: rect,
		CursorX:     cx,
		CursorY:     cy,
	}, nil
}

// ReleaseCaptureBuffers frees cached capture/scaling buffers and resets dirty-tile and input state.
func ReleaseCaptureBuffers() {
	linuxCaptureMu.Lock()
	linuxReusableRGBA = nil
	linuxTileBase = TileBaseline{}
	linuxCaptureMu.Unlock()

	linuxInputMu.Lock()
	linuxDownState = androidDownState{}
	for k := range linuxHeldMods {
		delete(linuxHeldMods, k)
	}
	linuxInputMu.Unlock()
}

// CaptureScreen captures the Android display via raw `/system/bin/screencap` (Root).
func CaptureScreen(opts CaptureOptions) (CaptureResult, error) {
	if !androidPrivilegedDesktopAvailable() {
		return CaptureResult{}, errLinuxNoRootDesktop
	}
	opts = NormalizeCaptureOptions(opts)

	linuxCaptureMu.Lock()
	defer linuxCaptureMu.Unlock()

	minGap := 80 * time.Millisecond
	if opts.Stream {
		minGap = 20 * time.Millisecond
	}
	if !linuxLastCaptureAt.IsZero() {
		if wait := minGap - time.Since(linuxLastCaptureAt); wait > 0 {
			time.Sleep(wait)
		}
	}
	defer func() { linuxLastCaptureAt = time.Now() }()

	raw, err := runAndroidScreencap()
	if err != nil {
		return CaptureResult{}, err
	}
	srcW, srcH, format, pixels, err := ParseAndroidRawScreencap(raw)
	if err != nil {
		return CaptureResult{}, err
	}
	linuxScreenW, linuxScreenH = srcW, srcH

	fullRect := Rect{Left: 0, Top: 0, Width: srcW, Height: srcH}
	rect := fullRect
	displayID := opts.DisplayID
	if opts.Region != nil && opts.Region.Width > 0 && opts.Region.Height > 0 {
		rect = intersectRectLinux(*opts.Region, fullRect)
		if rect.Width <= 0 || rect.Height <= 0 {
			return CaptureResult{}, errors.New("指定的截图区域超出屏幕范围")
		}
		displayID = -1
	} else if displayID != 0 && displayID != -1 {
		return CaptureResult{}, fmt.Errorf("显示器编号 %d 不存在（Android 仅 1 个主屏）", displayID)
	}

	cropped := CropPixelBuffer(pixels, srcW, srcH, rect)
	outW, outH := FitBoundedDimensions(rect.Width, rect.Height, opts.MaxWidth)
	if format == 5 {
		linuxReusableRGBA = ScaleBGRAToRGBA(cropped, rect.Width, rect.Height, outW, outH, linuxReusableRGBA)
	} else {
		linuxReusableRGBA = ScaleRGBAToRGBA(cropped, rect.Width, rect.Height, outW, outH, linuxReusableRGBA)
	}
	outImg := linuxReusableRGBA

	linuxInputMu.Lock()
	cx, cy := linuxCursorX, linuxCursorY
	linuxInputMu.Unlock()
	cx, cy = fullRect.Clamp(cx, cy)
	curImgX, curImgY, curIn := ScreenToImage(cx, cy, rect, outW, outH)

	if opts.PixelsReady != nil {
		opts.PixelsReady()
	}
	// Dirty-tile incremental path for interactive JPEG streaming.
	if opts.TileMode && opts.Format == "jpeg" {
		tileKey := fmt.Sprintf("%d:%d,%d,%d,%d:%dx%d:q%d", displayID, rect.Left, rect.Top, rect.Width, rect.Height, outW, outH, opts.Quality)
		cols, rows, hashes := ComputeTileHashes(outImg, DefaultTileSize)
		sameBase := !opts.ForceKeyframe && linuxTileBase.FrameID > 0 && linuxTileBase.Key == tileKey && linuxTileBase.Cols == cols && linuxTileBase.Rows == rows && len(linuxTileBase.Hashes) == len(hashes)
		if sameBase {
			rects, _ := DiffTileRects(outW, outH, DefaultTileSize, cols, rows, linuxTileBase.Hashes, hashes)
			if len(rects) == 0 {
				return CaptureResult{
					MimeType:      "image/jpeg",
					DisplayID:     displayID,
					CaptureRect:   rect,
					ImageWidth:    outW,
					ImageHeight:   outH,
					DPIScale:      1.0,
					CursorX:       cx,
					CursorY:       cy,
					CursorInImage: curIn,
					CursorImageX:  curImgX,
					CursorImageY:  curImgY,
					FrameID:       linuxTileBase.FrameID,
					BaseFrameID:   linuxTileBase.FrameID,
					Unchanged:     true,
				}, nil
			}
			tileBytes, patches, ok, terr := EncodeDirtyTiles(outImg, rects, opts.Quality, opts.MaxBytes)
			if terr != nil {
				return CaptureResult{}, terr
			}
			if ok {
				baseID := linuxTileBase.FrameID
				linuxTileBase.FrameID++
				linuxTileBase.Hashes = hashes
				return CaptureResult{
					Data:          tileBytes,
					MimeType:      "image/jpeg",
					DisplayID:     displayID,
					CaptureRect:   rect,
					ImageWidth:    outW,
					ImageHeight:   outH,
					DPIScale:      1.0,
					CursorX:       cx,
					CursorY:       cy,
					CursorInImage: curIn,
					CursorImageX:  curImgX,
					CursorImageY:  curImgY,
					FrameID:       linuxTileBase.FrameID,
					BaseFrameID:   baseID,
					Incremental:   true,
					Tiles:         patches,
				}, nil
			}
		}

		data, mime, finalW, finalH, err := encodeBoundedLinux(outImg, "jpeg", opts.Quality, opts.MaxBytes)
		if err != nil {
			return CaptureResult{}, err
		}
		if curIn && (finalW != outW || finalH != outH) {
			curImgX, curImgY, _ = ScreenToImage(cx, cy, rect, finalW, finalH)
		}
		linuxTileBase.FrameID++
		if finalW == outW && finalH == outH {
			linuxTileBase.Key = tileKey
			linuxTileBase.Width = outW
			linuxTileBase.Height = outH
			linuxTileBase.TileSz = DefaultTileSize
			linuxTileBase.Cols = cols
			linuxTileBase.Rows = rows
			linuxTileBase.Hashes = hashes
		} else {
			linuxTileBase.Key = ""
			linuxTileBase.Hashes = nil
		}
		return CaptureResult{
			Data:          data,
			MimeType:      mime,
			DisplayID:     displayID,
			CaptureRect:   rect,
			ImageWidth:    finalW,
			ImageHeight:   finalH,
			DPIScale:      1.0,
			CursorX:       cx,
			CursorY:       cy,
			CursorInImage: curIn,
			CursorImageX:  curImgX,
			CursorImageY:  curImgY,
			FrameID:       linuxTileBase.FrameID,
		}, nil
	}

	var frameHash string
	if opts.PrevHash != "" {
		frameHash = hashFrameLinux(outImg, rect, displayID)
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
				DPIScale:      1.0,
				CursorX:       cx,
				CursorY:       cy,
				CursorInImage: curIn,
				CursorImageX:  curImgX,
				CursorImageY:  curImgY,
				FrameHash:     frameHash,
				Unchanged:     true,
			}, nil
		}
	}

	data, mime, finalW, finalH, err := encodeBoundedLinux(outImg, opts.Format, opts.Quality, opts.MaxBytes)
	if err != nil {
		return CaptureResult{}, err
	}
	if curIn && (finalW != outW || finalH != outH) {
		curImgX, curImgY, _ = ScreenToImage(cx, cy, rect, finalW, finalH)
	}
	return CaptureResult{
		Data:          data,
		MimeType:      mime,
		DisplayID:     displayID,
		CaptureRect:   rect,
		ImageWidth:    finalW,
		ImageHeight:   finalH,
		DPIScale:      1.0,
		CursorX:       cx,
		CursorY:       cy,
		CursorInImage: curIn,
		CursorImageX:  curImgX,
		CursorImageY:  curImgY,
		FrameHash:     frameHash,
	}, nil
}

// MouseAction translates PC mouse/trackpad actions into Android touch and navigation events.
func MouseAction(opts MouseOptions) (MouseResult, error) {
	if !androidPrivilegedDesktopAvailable() {
		return MouseResult{}, errLinuxNoRootDesktop
	}
	if opts.PartialPos {
		return MouseResult{}, errors.New("x 和 y 必须同时提供")
	}
	op := strings.ToLower(strings.TrimSpace(opts.Op))
	if op == "" {
		return MouseResult{}, errors.New("缺少鼠标操作类型 op")
	}

	var targetRect Rect
	if opts.CaptureRect != nil && opts.CaptureRect.Width > 0 && opts.CaptureRect.Height > 0 {
		targetRect = *opts.CaptureRect
	} else {
		w, h, err := queryAndroidScreenSize()
		if err != nil {
			return MouseResult{}, err
		}
		targetRect = Rect{Left: 0, Top: 0, Width: w, Height: h}
	}

	resolvePos := func() (int, int, error) {
		if opts.HasPos {
			return MapPoint(opts.X, opts.Y, opts.CoordSpace, opts.RefWidth, opts.RefHeight, targetRect)
		}
		linuxInputMu.Lock()
		cx, cy := linuxCursorX, linuxCursorY
		linuxInputMu.Unlock()
		cx, cy = targetRect.Clamp(cx, cy)
		return cx, cy, nil
	}

	btn := strings.ToLower(strings.TrimSpace(opts.Button))
	if btn == "" {
		btn = "left"
	}

	switch op {
	case "move":
		if !opts.HasPos {
			return MouseResult{}, errors.New("move 需要提供 x 和 y 坐标")
		}
		mx, my, err := MapPoint(opts.X, opts.Y, opts.CoordSpace, opts.RefWidth, opts.RefHeight, targetRect)
		if err != nil {
			return MouseResult{}, err
		}
		linuxInputMu.Lock()
		linuxCursorX, linuxCursorY = mx, my
		linuxInputMu.Unlock()
		return MouseResult{MappedX: mx, MappedY: my, CursorX: mx, CursorY: my}, nil

	case "click":
		mx, my, err := resolvePos()
		if err != nil {
			return MouseResult{}, err
		}
		linuxInputMu.Lock()
		linuxCursorX, linuxCursorY = mx, my
		linuxInputMu.Unlock()
		switch btn {
		case "right":
			if err := runAndroidInput("keyevent", "4"); err != nil {
				return MouseResult{}, err
			}
		case "middle":
			if err := runAndroidInput("keyevent", "3"); err != nil {
				return MouseResult{}, err
			}
		default:
			clicks := opts.Clicks
			if clicks <= 0 {
				clicks = 1
			} else if clicks > 3 {
				clicks = 3
			}
			for i := 0; i < clicks; i++ {
				if err := runAndroidInput("tap", strconv.Itoa(mx), strconv.Itoa(my)); err != nil {
					return MouseResult{}, err
				}
				if i+1 < clicks {
					time.Sleep(60 * time.Millisecond)
				}
			}
		}
		return MouseResult{MappedX: mx, MappedY: my, CursorX: mx, CursorY: my}, nil

	case "down":
		mx, my, err := resolvePos()
		if err != nil {
			return MouseResult{}, err
		}
		linuxInputMu.Lock()
		linuxCursorX, linuxCursorY = mx, my
		linuxDownState = androidDownState{
			active: true,
			button: btn,
			x:      mx,
			y:      my,
			at:     time.Now(),
		}
		linuxInputMu.Unlock()
		return MouseResult{MappedX: mx, MappedY: my, CursorX: mx, CursorY: my}, nil

	case "up":
		ux, uy, err := resolvePos()
		if err != nil {
			return MouseResult{}, err
		}
		linuxInputMu.Lock()
		linuxCursorX, linuxCursorY = ux, uy
		ds := linuxDownState
		linuxDownState = androidDownState{}
		linuxInputMu.Unlock()
		if !ds.active {
			return MouseResult{MappedX: ux, MappedY: uy, CursorX: ux, CursorY: uy}, nil
		}
		switch ds.button {
		case "right":
			if err := runAndroidInput("keyevent", "4"); err != nil {
				return MouseResult{}, err
			}
		case "middle":
			if err := runAndroidInput("keyevent", "3"); err != nil {
				return MouseResult{}, err
			}
		default:
			dist := math.Hypot(float64(ux-ds.x), float64(uy-ds.y))
			durMs := int(time.Since(ds.at).Milliseconds())
			if dist < 14 {
				if durMs >= 450 {
					if durMs > 2500 {
						durMs = 2500
					}
					if err := runAndroidInput("swipe", strconv.Itoa(ds.x), strconv.Itoa(ds.y), strconv.Itoa(ds.x), strconv.Itoa(ds.y), strconv.Itoa(durMs)); err != nil {
						return MouseResult{}, err
					}
				} else {
					if err := runAndroidInput("tap", strconv.Itoa(ux), strconv.Itoa(uy)); err != nil {
						return MouseResult{}, err
					}
				}
			} else {
				if durMs < 80 {
					durMs = 80
				} else if durMs > 1500 {
					durMs = 1500
				}
				if err := runAndroidInput("swipe", strconv.Itoa(ds.x), strconv.Itoa(ds.y), strconv.Itoa(ux), strconv.Itoa(uy), strconv.Itoa(durMs)); err != nil {
					return MouseResult{}, err
				}
			}
		}
		return MouseResult{MappedX: ux, MappedY: uy, CursorX: ux, CursorY: uy}, nil

	case "drag":
		if !opts.HasPos {
			return MouseResult{}, errors.New("drag 需要提供起始坐标 x, y")
		}
		sx, sy, err := MapPoint(opts.X, opts.Y, opts.CoordSpace, opts.RefWidth, opts.RefHeight, targetRect)
		if err != nil {
			return MouseResult{}, err
		}
		tx, ty, err := MapPoint(opts.ToX, opts.ToY, opts.CoordSpace, opts.RefWidth, opts.RefHeight, targetRect)
		if err != nil {
			return MouseResult{}, err
		}
		durMs := 260
		if opts.Steps > 0 {
			durMs = opts.Steps * 22
			if durMs < 100 {
				durMs = 100
			} else if durMs > 1500 {
				durMs = 1500
			}
		}
		if err := runAndroidInput("swipe", strconv.Itoa(sx), strconv.Itoa(sy), strconv.Itoa(tx), strconv.Itoa(ty), strconv.Itoa(durMs)); err != nil {
			return MouseResult{}, err
		}
		linuxInputMu.Lock()
		linuxCursorX, linuxCursorY = tx, ty
		linuxInputMu.Unlock()
		return MouseResult{MappedX: tx, MappedY: ty, CursorX: tx, CursorY: ty}, nil

	case "scroll":
		mx, my, err := resolvePos()
		if err != nil {
			return MouseResult{}, err
		}
		linuxInputMu.Lock()
		linuxCursorX, linuxCursorY = mx, my
		linuxInputMu.Unlock()
		if opts.DeltaY == 0 && opts.DeltaX == 0 {
			return MouseResult{MappedX: mx, MappedY: my, CursorX: mx, CursorY: my}, nil
		}
		// Keep swipe endpoints away from screen edges so Android edge gestures are not accidentally triggered.
		marginX := max(24, targetRect.Width/16)
		marginY := max(48, targetRect.Height/12)
		safe := Rect{
			Left:   targetRect.Left + marginX,
			Top:    targetRect.Top + marginY,
			Width:  max(1, targetRect.Width-2*marginX),
			Height: max(1, targetRect.Height-2*marginY),
		}
		cx, cy := safe.Clamp(mx, my)
		dyPx := 0
		if opts.DeltaY != 0 {
			step := min(targetRect.Height/4, 180*absInt(opts.DeltaY))
			if step < 120 {
				step = 120
			}
			// Positive DeltaY (wheel up) = finger swipes down (+Y).
			if opts.DeltaY > 0 {
				dyPx = step
			} else {
				dyPx = -step
			}
		}
		dxPx := 0
		if opts.DeltaX != 0 {
			step := min(targetRect.Width/3, 150*absInt(opts.DeltaX))
			if step < 100 {
				step = 100
			}
			// Positive DeltaX (wheel right) = finger swipes left (-X).
			if opts.DeltaX > 0 {
				dxPx = -step
			} else {
				dxPx = step
			}
		}
		x1, y1 := safe.Clamp(cx-dxPx/2, cy-dyPx/2)
		x2, y2 := safe.Clamp(cx+dxPx/2, cy+dyPx/2)
		if err := runAndroidInput("swipe", strconv.Itoa(x1), strconv.Itoa(y1), strconv.Itoa(x2), strconv.Itoa(y2), "180"); err != nil {
			return MouseResult{}, err
		}
		return MouseResult{MappedX: mx, MappedY: my, CursorX: mx, CursorY: my}, nil

	default:
		return MouseResult{}, fmt.Errorf("不支持的鼠标操作: %s", opts.Op)
	}
}

// KeyboardAction injects keys, Android navigation shortcuts, or ASCII text via `/system/bin/input`.
func KeyboardAction(opts KeyboardOptions) (KeyboardResult, error) {
	if !androidPrivilegedDesktopAvailable() {
		return KeyboardResult{}, errLinuxNoRootDesktop
	}
	op := strings.ToLower(strings.TrimSpace(opts.Op))
	switch op {
	case "type":
		if opts.Text == "" {
			return KeyboardResult{Op: "type", Count: 0}, nil
		}
		if err := injectAndroidText(opts.Text); err != nil {
			return KeyboardResult{}, err
		}
		return KeyboardResult{Op: "type", Count: len([]rune(opts.Text))}, nil

	case "up":
		k := normalizeAndroidKeyName(opts.Key)
		if isAndroidModifier(k) {
			linuxInputMu.Lock()
			delete(linuxHeldMods, k)
			linuxInputMu.Unlock()
		}
		return KeyboardResult{Op: "up", Count: 1}, nil

	case "down":
		k := normalizeAndroidKeyName(opts.Key)
		if isAndroidModifier(k) {
			linuxInputMu.Lock()
			linuxHeldMods[k] = true
			linuxInputMu.Unlock()
			return KeyboardResult{Op: "down", Count: 1}, nil
		}
		mods := append([]string(nil), opts.Modifiers...)
		linuxInputMu.Lock()
		for m, held := range linuxHeldMods {
			if held {
				mods = append(mods, m)
			}
		}
		linuxInputMu.Unlock()
		if err := injectAndroidKeyCombo(opts.Key, mods); err != nil {
			return KeyboardResult{}, err
		}
		return KeyboardResult{Op: "down", Count: 1}, nil

	case "press", "":
		if err := injectAndroidKeyCombo(opts.Key, opts.Modifiers); err != nil {
			return KeyboardResult{}, err
		}
		return KeyboardResult{Op: "press", Count: 1}, nil

	default:
		return KeyboardResult{}, fmt.Errorf("不支持的键盘操作: %s", opts.Op)
	}
}

func normalizeAndroidKeyName(s string) string {
	k := strings.ToLower(strings.TrimSpace(s))
	switch k {
	case "control":
		return "ctrl"
	case "option":
		return "alt"
	case "meta", "super", "cmd", "command":
		return "win"
	default:
		return k
	}
}

func isAndroidModifier(k string) bool {
	return k == "ctrl" || k == "shift" || k == "alt" || k == "win"
}

func injectAndroidText(text string) error {
	var asciiBuf strings.Builder
	nonASCII := false
	for _, r := range text {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			if asciiBuf.Len() > 0 {
				if err := runAndroidInput("text", asciiBuf.String()); err != nil {
					return err
				}
				asciiBuf.Reset()
			}
			if err := runAndroidInput("keyevent", "66"); err != nil {
				return err
			}
			continue
		}
		if r == ' ' {
			asciiBuf.WriteString("%s")
			continue
		}
		if r >= 0x21 && r <= 0x7E {
			asciiBuf.WriteRune(r)
			continue
		}
		nonASCII = true
	}
	if asciiBuf.Len() > 0 {
		if err := runAndroidInput("text", asciiBuf.String()); err != nil {
			return err
		}
	}
	if nonASCII && asciiBuf.Len() == 0 {
		return errors.New("Android 原生输入暂仅支持英文、数字与常用符号，中文请直接在手机端输入法中输入")
	}
	return nil
}

func injectAndroidKeyCombo(rawKey string, extraMods []string) error {
	raw := strings.TrimSpace(rawKey)
	if raw == "" {
		return errors.New("缺少按键名称 key")
	}
	modSet := map[string]bool{}
	for _, m := range extraMods {
		nm := normalizeAndroidKeyName(m)
		if isAndroidModifier(nm) {
			modSet[nm] = true
		}
	}
	mainKey := ""
	if raw == "+" {
		mainKey = "+"
	} else {
		parts := strings.Split(raw, "+")
		for i, p := range parts {
			np := normalizeAndroidKeyName(p)
			if np == "" && i == len(parts)-1 && strings.HasSuffix(raw, "++") {
				mainKey = "+"
				break
			}
			if i < len(parts)-1 && isAndroidModifier(np) {
				modSet[np] = true
			} else {
				mainKey = np
			}
		}
	}
	if mainKey == "" {
		return fmt.Errorf("无效的按键组合: %s", rawKey)
	}

	// Special Android actions & common desktop shortcut translations.
	switch mainKey {
	case "android_notifications", "notifications":
		if fileExecutable(androidCmdBin) {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			if err := exec.CommandContext(ctx, androidCmdBin, "statusbar", "expand-notifications").Run(); err == nil {
				return nil
			}
		}
		// Fallback: swipe down from top bar.
		w, h, err := queryAndroidScreenSize()
		if err != nil {
			return err
		}
		return runAndroidInput("swipe", strconv.Itoa(w/2), "10", strconv.Itoa(w/2), strconv.Itoa(h*2/3), "260")

	case "android_back", "back", "esc", "escape":
		return runAndroidInput("keyevent", "4")
	case "android_home", "home", "win":
		return runAndroidInput("keyevent", "3")
	case "android_recent", "recent", "overview", "appswitch":
		return runAndroidInput("keyevent", "187")
	case "android_power", "power":
		return runAndroidInput("keyevent", "26")
	case "android_wakeup", "wakeup":
		return runAndroidInput("keyevent", "224")
	case "android_volup", "volup":
		return runAndroidInput("keyevent", "24")
	case "android_voldown", "voldown":
		return runAndroidInput("keyevent", "25")
	case "menu", "apps":
		return runAndroidInput("keyevent", "82")
	}

	if modSet["alt"] && mainKey == "tab" {
		return runAndroidInput("keyevent", "187") // App switcher
	}
	if modSet["win"] && (mainKey == "d" || mainKey == "h") {
		return runAndroidInput("keyevent", "3") // Home
	}
	if modSet["win"] && mainKey == "l" {
		return runAndroidInput("keyevent", "26") // Lock/Power
	}
	if modSet["ctrl"] {
		switch mainKey {
		case "c":
			return runAndroidInput("keyevent", "278") // KEYCODE_COPY
		case "v":
			return runAndroidInput("keyevent", "279") // KEYCODE_PASTE
		case "x":
			return runAndroidInput("keyevent", "277") // KEYCODE_CUT
		case "a":
			// Try keycombination (Android 12+); ignore failure gracefully.
			if err := runAndroidInput("keycombination", "113", "29"); err == nil {
				return nil
			}
		}
	}

	if code, ok := androidKeyCodes[mainKey]; ok {
		return runAndroidInput("keyevent", strconv.Itoa(code))
	}

	// Single ASCII letter/digit/symbol.
	if len(mainKey) == 1 {
		ch := mainKey[0]
		if ch >= 'a' && ch <= 'z' {
			if modSet["shift"] {
				return runAndroidInput("text", strings.ToUpper(mainKey))
			}
			return runAndroidInput("keyevent", strconv.Itoa(29+int(ch-'a')))
		}
		if ch >= '0' && ch <= '9' {
			if modSet["shift"] {
				if sym, ok := shiftDigitMap[ch]; ok {
					return runAndroidInput("text", sym)
				}
			}
			return runAndroidInput("keyevent", strconv.Itoa(7+int(ch-'0')))
		}
		if modSet["shift"] {
			if sym, ok := shiftSymbolMap[ch]; ok {
				return runAndroidInput("text", sym)
			}
		}
		if ch >= 0x21 && ch <= 0x7E {
			return runAndroidInput("text", mainKey)
		}
	}

	return fmt.Errorf("Android 端暂不支持按键: %s", rawKey)
}

var androidKeyCodes = map[string]int{
	"enter":     66,
	"return":    66,
	"backspace": 67,
	"bs":        67,
	"tab":       61,
	"space":     62,
	"spacebar":  62,
	"delete":    112,
	"del":       112,
	"up":        19,
	"down":      20,
	"left":      21,
	"right":     22,
	"pageup":    92,
	"pgup":      92,
	"pagedown":  93,
	"pgdn":      93,
	"end":       123,
	"insert":    124,
	"ins":       124,
	"capslock":  115,
}

var shiftDigitMap = map[byte]string{
	'1': "!", '2': "@", '3': "#", '4': "$", '5': "%",
	'6': "^", '7': "&", '8': "*", '9': "(", '0': ")",
}

var shiftSymbolMap = map[byte]string{
	'-': "_", '=': "+", '[': "{", ']': "}", '\\': "|",
	';': ":", '\'': "\"", ',': "<", '.': ">", '/': "?", '`': "~",
}

func hashFrameLinux(img *image.RGBA, rect Rect, displayID int) string {
	h := fnv.New64a()
	var meta [28]byte
	binary.LittleEndian.PutUint32(meta[0:4], uint32(displayID))
	binary.LittleEndian.PutUint32(meta[4:8], uint32(rect.Left))
	binary.LittleEndian.PutUint32(meta[8:12], uint32(rect.Top))
	binary.LittleEndian.PutUint32(meta[12:16], uint32(rect.Width))
	binary.LittleEndian.PutUint32(meta[16:20], uint32(rect.Height))
	binary.LittleEndian.PutUint32(meta[20:24], uint32(img.Bounds().Dx()))
	binary.LittleEndian.PutUint32(meta[24:28], uint32(img.Bounds().Dy()))
	_, _ = h.Write(meta[:])
	_, _ = h.Write(img.Pix)
	return strconv.FormatUint(h.Sum64(), 16)
}

func encodeBoundedLinux(img *image.RGBA, format string, quality, maxBytes int) ([]byte, string, int, int, error) {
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
			if nw < 240 || nh < 240 {
				return buf.Bytes(), mime, cur.Bounds().Dx(), cur.Bounds().Dy(), nil
			}
			cur = ScaleRGBAToRGBA(cur.Pix, cur.Bounds().Dx(), cur.Bounds().Dy(), nw, nh, nil)
		}
	}
	return nil, "", 0, 0, errors.New("截图超过单帧大小上限")
}

func intersectRectLinux(a, b Rect) Rect {
	left := max(a.Left, b.Left)
	top := max(a.Top, b.Top)
	right := min(a.Left+a.Width, b.Left+b.Width)
	bottom := min(a.Top+a.Height, b.Top+b.Height)
	if right <= left || bottom <= top {
		return Rect{}
	}
	return Rect{Left: left, Top: top, Width: right - left, Height: bottom - top}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Android defers the gesture until "up". Abandoning it must not inject a tap.
func CancelMouseHold(button string) error {
	linuxInputMu.Lock()
	defer linuxInputMu.Unlock()
	if linuxDownState.button == button {
		linuxDownState = androidDownState{}
	}
	return nil
}
