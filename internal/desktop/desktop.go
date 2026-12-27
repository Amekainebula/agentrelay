package desktop

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Rect represents a rectangle in virtual desktop physical pixel coordinates.
type Rect struct {
	Left   int `json:"left"`
	Top    int `json:"top"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Contains reports whether (x, y) lies within r.
func (r Rect) Contains(x, y int) bool {
	return r.Width > 0 && r.Height > 0 &&
		x >= r.Left && x < r.Left+r.Width &&
		y >= r.Top && y < r.Top+r.Height
}

// Clamp restricts (x, y) to lie inside r.
func (r Rect) Clamp(x, y int) (int, int) {
	if r.Width <= 0 || r.Height <= 0 {
		return x, y
	}
	if x < r.Left {
		x = r.Left
	} else if x >= r.Left+r.Width {
		x = r.Left + r.Width - 1
	}
	if y < r.Top {
		y = r.Top
	} else if y >= r.Top+r.Height {
		y = r.Top + r.Height - 1
	}
	return x, y
}

// Display describes one physical monitor.
type Display struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Primary  bool    `json:"primary"`
	Bounds   Rect    `json:"bounds"`
	WorkArea Rect    `json:"work_area"`
	DPIScale float64 `json:"dpi_scale"`
}

// ScreenInfo summarizes all monitors and cursor state.
type ScreenInfo struct {
	Displays    []Display `json:"displays"`
	VirtualRect Rect      `json:"virtual_rect"`
	CursorX     int       `json:"cursor_x"`
	CursorY     int       `json:"cursor_y"`
}

// CaptureOptions configures a screenshot request.
type CaptureOptions struct {
	// PixelsReady runs synchronously before hashing and encoding, even for unchanged frames.
	PixelsReady   func()
	DisplayID     int    // 0 = primary, >0 = secondary, -1 = full virtual desktop
	Region        *Rect  // optional virtual-screen crop region
	MaxWidth      int    // max output image width (default 1280, clamped 320..2560)
	Format        string // "jpeg" (default) or "png"
	Quality       int    // JPEG quality 30..95 (default 80)
	DrawCursor    bool   // overlay a visible cursor indicator in the screenshot
	MaxBytes      int    // upper bound for encoded image bytes (default 1.4 MiB)
	PrevHash      string // skip encoding when frame hash matches PrevHash
	Stream        bool   // interactive streaming mode (tighter throttle)
	TileMode      bool   // emit dirty-tile incremental JPEG updates when baseline matches
	ForceKeyframe bool   // reset tile baseline and emit a full keyframe
}

// CaptureResult holds an encoded screenshot and exact coordinate metadata.
type CaptureResult struct {
	Data          []byte      `json:"-"`
	MimeType      string      `json:"mime_type"`
	DisplayID     int         `json:"display_id"`
	CaptureRect   Rect        `json:"capture_rect"`
	ImageWidth    int         `json:"image_width"`
	ImageHeight   int         `json:"image_height"`
	DPIScale      float64     `json:"dpi_scale"`
	CursorX       int         `json:"cursor_x"`
	CursorY       int         `json:"cursor_y"`
	CursorInImage bool        `json:"cursor_in_image"`
	CursorImageX  int         `json:"cursor_image_x"`
	CursorImageY  int         `json:"cursor_image_y"`
	FrameHash     string      `json:"frame_hash,omitempty"`
	Unchanged     bool        `json:"unchanged,omitempty"`
	FrameID       uint64      `json:"frame_id,omitempty"`
	BaseFrameID   uint64      `json:"base_frame_id,omitempty"`
	Incremental   bool        `json:"incremental,omitempty"`
	Tiles         []TilePatch `json:"tiles,omitempty"`
}

// MouseOptions describes a mouse action request.
type MouseOptions struct {
	Op          string // "move", "click", "down", "up", "drag", "scroll"
	X           int
	Y           int
	HasPos      bool
	PartialPos  bool // true when only one of X or Y was supplied
	ToX         int
	ToY         int
	Button      string // "left", "right", "middle"
	Clicks      int    // 1..3 for click
	DeltaX      int    // scroll horizontal notches (positive = right)
	DeltaY      int    // scroll vertical notches (positive = up, negative = down)
	CoordSpace  string // "image" | "normalized" | "screen"
	RefWidth    int    // reference screenshot width when CoordSpace == "image"
	RefHeight   int    // reference screenshot height when CoordSpace == "image"
	DisplayID   int    // display index when CaptureRect is nil
	CaptureRect *Rect  // exact screen rect of reference screenshot when available
	Steps       int    // interpolation steps for drag (default 12)
}

// MouseResult reports the final cursor position after a mouse action.
type MouseResult struct {
	MappedX int `json:"mapped_x"`
	MappedY int `json:"mapped_y"`
	CursorX int `json:"cursor_x"`
	CursorY int `json:"cursor_y"`
}

// KeyboardOptions describes a keyboard input request.
type KeyboardOptions struct {
	Op        string   // "type", "press", "down", "up"
	Text      string   // text for "type"
	Key       string   // key name or combo like "ctrl+c"
	Modifiers []string // optional modifier names: ctrl, shift, alt, win
}

// KeyboardResult summarizes a keyboard action.
type KeyboardResult struct {
	Op    string `json:"op"`
	Count int    `json:"count"`
}

// NormalizeCaptureOptions fills defaults and clamps bounds safely.
func NormalizeCaptureOptions(opts CaptureOptions) CaptureOptions {
	if opts.MaxWidth <= 0 {
		opts.MaxWidth = 1280
	} else if opts.MaxWidth < 320 {
		opts.MaxWidth = 320
	} else if opts.MaxWidth > 2560 {
		opts.MaxWidth = 2560
	}
	opts.Format = strings.ToLower(strings.TrimSpace(opts.Format))
	if opts.Format != "png" {
		opts.Format = "jpeg"
	}
	if opts.Quality <= 0 {
		opts.Quality = 80
	} else if opts.Quality < 30 {
		opts.Quality = 30
	} else if opts.Quality > 95 {
		opts.Quality = 95
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 1400 << 10 // ~1.37 MiB, leaves generous headroom inside 2 MiB MaxFrameBytes
	}
	return opts
}

// ScreenToImage converts a screen pixel coordinate inside rect into image coordinates [0, imgW-1] x [0, imgH-1].
func ScreenToImage(sx, sy int, rect Rect, imgW, imgH int) (int, int, bool) {
	if imgW <= 0 || imgH <= 0 || !rect.Contains(sx, sy) {
		return 0, 0, false
	}
	ix := 0
	if rect.Width > 1 && imgW > 1 {
		ix = int(math.Round(float64(sx-rect.Left) * float64(imgW-1) / float64(rect.Width-1)))
	}
	iy := 0
	if rect.Height > 1 && imgH > 1 {
		iy = int(math.Round(float64(sy-rect.Top) * float64(imgH-1) / float64(rect.Height-1)))
	}
	return ix, iy, true
}

// MapPoint translates a coordinate from image, normalized (0..1000), or raw screen space
// into virtual desktop physical pixel coordinates clamped inside targetRect.
func MapPoint(x, y int, space string, refW, refH int, targetRect Rect) (int, int, error) {
	if targetRect.Width <= 0 || targetRect.Height <= 0 {
		return 0, 0, errors.New("无效的目标屏幕区域")
	}
	switch strings.ToLower(strings.TrimSpace(space)) {
	case "", "image":
		if refW <= 0 || refH <= 0 {
			return 0, 0, errors.New("image 坐标空间需要提供 ref_width 和 ref_height（或先调用一次 remote_screenshot）")
		}
		if x < 0 || x > refW || y < 0 || y > refH {
			return 0, 0, fmt.Errorf("坐标 (%d, %d) 超出图像范围 (%d x %d)", x, y, refW, refH)
		}
		// Match ScreenToImage's [0, refW-1] -> [0, targetRect.Width-1] linear scale.
		px, py := x, y
		if px == refW && refW > 0 {
			px = refW - 1
		}
		if py == refH && refH > 0 {
			py = refH - 1
		}
		fx, fy := 0.0, 0.0
		if refW > 1 {
			fx = float64(px) / float64(refW-1)
		}
		if refH > 1 {
			fy = float64(py) / float64(refH-1)
		}
		sx := targetRect.Left + int(math.Round(fx*float64(targetRect.Width-1)))
		sy := targetRect.Top + int(math.Round(fy*float64(targetRect.Height-1)))
		cx, cy := targetRect.Clamp(sx, sy)
		return cx, cy, nil

	case "normalized":
		if x < 0 || x > 1000 || y < 0 || y > 1000 {
			return 0, 0, fmt.Errorf("归一化坐标 (%d, %d) 必须在 0..1000 范围内", x, y)
		}
		sx := targetRect.Left + int(math.Round((float64(x)/1000.0)*float64(targetRect.Width-1)))
		sy := targetRect.Top + int(math.Round((float64(y)/1000.0)*float64(targetRect.Height-1)))
		cx, cy := targetRect.Clamp(sx, sy)
		return cx, cy, nil

	case "screen":
		cx, cy := targetRect.Clamp(x, y)
		return cx, cy, nil

	default:
		return 0, 0, fmt.Errorf("不支持的坐标空间: %s（可选 image / normalized / screen）", space)
	}
}

// PointToVirtualAbs converts virtual desktop pixel coordinates to Win32 SendInput
// MOUSEEVENTF_ABSOLUTE | MOUSEEVENTF_VIRTUALDESK coordinates in [0, 65535].
func PointToVirtualAbs(x, y int, virtualRect Rect) (int32, int32) {
	w := virtualRect.Width
	if w < 2 {
		w = 2
	}
	h := virtualRect.Height
	if h < 2 {
		h = 2
	}
	dx := int(math.Round(float64(x-virtualRect.Left) * 65535.0 / float64(w-1)))
	dy := int(math.Round(float64(y-virtualRect.Top) * 65535.0 / float64(h-1)))
	if dx < 0 {
		dx = 0
	} else if dx > 65535 {
		dx = 65535
	}
	if dy < 0 {
		dy = 0
	} else if dy > 65535 {
		dy = 65535
	}
	return int32(dx), int32(dy)
}

// Win32 virtual key codes shared across key parser & Windows input injection.
const (
	VKBack    uint16 = 0x08
	VKTab     uint16 = 0x09
	VKReturn  uint16 = 0x0D
	VKShift   uint16 = 0x10
	VKControl uint16 = 0x11
	VKMenu    uint16 = 0x12 // Alt
	VKEscape  uint16 = 0x1B
	VKSpace   uint16 = 0x20
	VKPrior   uint16 = 0x21 // PageUp
	VKNext    uint16 = 0x22 // PageDown
	VKEnd     uint16 = 0x23
	VKHome    uint16 = 0x24
	VKLeft    uint16 = 0x25
	VKUp      uint16 = 0x26
	VKRight   uint16 = 0x27
	VKDown    uint16 = 0x28
	VKInsert  uint16 = 0x2D
	VKDelete  uint16 = 0x2E
	VKLWin    uint16 = 0x5B
	VKF1      uint16 = 0x70
)

var namedVK = map[string]uint16{
	"backspace": VKBack, "bs": VKBack,
	"tab":   VKTab,
	"enter": VKReturn, "return": VKReturn,
	"shift": VKShift,
	"ctrl":  VKControl, "control": VKControl,
	"alt": VKMenu, "option": VKMenu,
	"esc": VKEscape, "escape": VKEscape,
	"space": VKSpace, "spacebar": VKSpace,
	"pageup": VKPrior, "pgup": VKPrior,
	"pagedown": VKNext, "pgdn": VKNext,
	"end":  VKEnd,
	"home": VKHome,
	"left": VKLeft, "up": VKUp, "right": VKRight, "down": VKDown,
	"insert": VKInsert, "ins": VKInsert,
	"delete": VKDelete, "del": VKDelete,
	"win": VKLWin, "meta": VKLWin, "super": VKLWin, "cmd": VKLWin, "windows": VKLWin,
	"rwin": 0x5C, "apps": 0x5D, "contextmenu": 0x5D,
	"capslock": 0x14, "caps": 0x14, "pause": 0x13, "printscreen": 0x2C, "prtsc": 0x2C,
	"numlock": 0x90, "scrolllock": 0x91,
	"numpad0": 0x60, "numpad1": 0x61, "numpad2": 0x62, "numpad3": 0x63, "numpad4": 0x64,
	"numpad5": 0x65, "numpad6": 0x66, "numpad7": 0x67, "numpad8": 0x68, "numpad9": 0x69,
	"numpadmultiply": 0x6A, "numpadadd": 0x6B, "numpadsubtract": 0x6D, "numpaddecimal": 0x6E, "numpaddivide": 0x6F,
	"f1": VKF1, "f2": VKF1 + 1, "f3": VKF1 + 2, "f4": VKF1 + 3,
	"f5": VKF1 + 4, "f6": VKF1 + 5, "f7": VKF1 + 6, "f8": VKF1 + 7,
	"f9": VKF1 + 8, "f10": VKF1 + 9, "f11": VKF1 + 10, "f12": VKF1 + 11,
	";": 0xBA, "=": 0xBB, "plus": 0xBB, ",": 0xBC, "-": 0xBD, "minus": 0xBD, ".": 0xBE, "/": 0xBF, "`": 0xC0,
	"[": 0xDB, "\\": 0xDC, "]": 0xDD, "'": 0xDE,
}

func lookupVK(name string) (uint16, bool) {
	k := strings.ToLower(strings.TrimSpace(name))
	if k == "" {
		return 0, false
	}
	if vk, ok := namedVK[k]; ok {
		return vk, true
	}
	if len(k) == 1 {
		ch := k[0]
		if ch >= 'a' && ch <= 'z' {
			return uint16(ch - 'a' + 'A'), true
		}
		if ch >= '0' && ch <= '9' {
			return uint16(ch), true
		}
	}
	return 0, false
}

func isModifierVK(vk uint16) bool {
	return vk == VKControl || vk == VKShift || vk == VKMenu || vk == VKLWin
}

// ParseKeyCombo parses a key spec (such as "ctrl+shift+s" or key="c", modifiers=["ctrl"])
// into a primary virtual key code plus deduplicated modifier virtual key codes.
func ParseKeyCombo(key string, modifiers []string) (uint16, []uint16, error) {
	var modList []uint16
	seenMod := make(map[uint16]bool)
	addMod := func(name string) error {
		vk, ok := lookupVK(name)
		if !ok || !isModifierVK(vk) {
			return fmt.Errorf("不支持的修饰键: %q", name)
		}
		if !seenMod[vk] {
			seenMod[vk] = true
			modList = append(modList, vk)
		}
		return nil
	}
	for _, m := range modifiers {
		if strings.TrimSpace(m) == "" {
			continue
		}
		if err := addMod(m); err != nil {
			return 0, nil, err
		}
	}

	raw := strings.TrimSpace(key)
	if raw == "" {
		return 0, nil, errors.New("缺少按键名称")
	}
	// Handle literal "+" key ("+" or combo ending in "++" like "ctrl++") vs separator syntax "ctrl+c".
	var parts []string
	if raw == "+" {
		parts = []string{"="}
	} else {
		split := strings.Split(raw, "+")
		if len(split) >= 2 && strings.TrimSpace(split[len(split)-1]) == "" && strings.TrimSpace(split[len(split)-2]) == "" {
			for _, p := range split[:len(split)-2] {
				if p = strings.TrimSpace(p); p != "" {
					parts = append(parts, p)
				}
			}
			parts = append(parts, "=")
		} else {
			for _, p := range split {
				if p = strings.TrimSpace(p); p != "" {
					parts = append(parts, p)
				}
			}
		}
	}
	if len(parts) == 0 {
		return 0, nil, errors.New("缺少按键名称")
	}
	for _, p := range parts[:len(parts)-1] {
		if err := addMod(p); err != nil {
			return 0, nil, err
		}
	}
	mainVK, ok := lookupVK(parts[len(parts)-1])
	if !ok {
		return 0, nil, fmt.Errorf("不支持的按键: %q", parts[len(parts)-1])
	}
	return mainVK, modList, nil
}
