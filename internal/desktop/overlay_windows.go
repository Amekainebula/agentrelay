//go:build windows

package desktop

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetModuleHandleW         = modKernel32.NewProc("GetModuleHandleW")
	procRtlMoveMemory            = modKernel32.NewProc("RtlMoveMemory")
	procRegisterClassExW         = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW          = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow            = modUser32.NewProc("DestroyWindow")
	procShowWindow               = modUser32.NewProc("ShowWindow")
	procSetWindowPos             = modUser32.NewProc("SetWindowPos")
	procDefWindowProcW           = modUser32.NewProc("DefWindowProcW")
	procGetMessageW              = modUser32.NewProc("GetMessageW")
	procTranslateMessage         = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW         = modUser32.NewProc("DispatchMessageW")
	procPostMessageW             = modUser32.NewProc("PostMessageW")
	procPostQuitMessage          = modUser32.NewProc("PostQuitMessage")
	procUpdateLayeredWindow      = modUser32.NewProc("UpdateLayeredWindow")
	procSetWindowDisplayAffinity = modUser32.NewProc("SetWindowDisplayAffinity")
	procSetWindowsHookExW        = modUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx      = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx           = modUser32.NewProc("CallNextHookEx")
	procLoadCursorW              = modUser32.NewProc("LoadCursorW")
	procSetCursor                = modUser32.NewProc("SetCursor")
	procSetCapture               = modUser32.NewProc("SetCapture")
	procReleaseCapture           = modUser32.NewProc("ReleaseCapture")
	procDrawTextW                = modUser32.NewProc("DrawTextW")
	procCreateFontW              = modGdi32.NewProc("CreateFontW")
	procSetBkMode                = modGdi32.NewProc("SetBkMode")
	procSetTextColor             = modGdi32.NewProc("SetTextColor")
	procCreateDIBSection         = modGdi32.NewProc("CreateDIBSection")
)

const (
	wsPopup = 0x80000000

	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	swHide           = 0
	swShowNoActivate = 4

	hwndTopmost = ^uintptr(0) // (HWND)-1
	swpNoSize   = 0x0001
	swpNoMove   = 0x0002
	swpNoAct    = 0x0010
	swpShowWin  = 0x0040

	wmDestroy       = 0x0002
	wmSetCursor     = 0x0020
	wmMouseActivate = 0x0021
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmCaptureChg    = 0x0215
	wmKeyDown       = 0x0100
	wmSysKeyDown    = 0x0104
	wmAppSync       = 0x8000 + 41
	wmAppClose      = 0x8000 + 42

	maNoActivate = 3

	ulwAlpha  = 0x00000002
	acSrcOver = 0x00
	acSrcAlp  = 0x01

	wdaExcludeFromCapture = 0x00000011

	whKeyboardLL  = 13
	llkhfInjected = 0x00000010

	dtCenter     = 0x00000001
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	dtEndEllip   = 0x00008000

	bkTransparent = 1
	idcArrow      = 32512
	idcSizeAll    = 32646
	idcHand       = 32649

	basePillW     = 426
	basePillH     = 46
	baseShadowPad = 12
	baseTopMargin = 58
	baseHotkeyW   = 48
	baseStopBtnW  = 94
)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type winSize struct {
	CX, CY int32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type kbdLLHookStruct struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

// Overlay displays a Computer-Use / SkyDive inspired glowing screen border
// and a crisp, draggable, anti-aliased floating HUD pill styled after AgentRelay UI.
// Both windows use WDA_EXCLUDEFROMCAPTURE so AI screenshots remain completely clean.
type Overlay struct {
	onStop func()

	mu           sync.Mutex
	started      bool
	closed       bool
	visible      bool
	peer         string
	action       string
	borderHwnd   uintptr
	hudHwnd      uintptr
	kbdHook      uintptr
	hudW         int
	hudH         int
	hudPad       int
	hudScale     float64
	hudX         int
	hudY         int
	hudCustomPos bool
	hudHover     bool
	hudDragging  bool
	hudPressStop bool
	dragStartCur winPoint
	dragStartWin winPoint
	virtualRect  Rect
	readyCh      chan struct{}
	doneCh       chan struct{}
}

var (
	overlayRegOnce sync.Once
	overlayMu      sync.Mutex
	overlayByHwnd  = map[uintptr]*Overlay{}
	activeOverlay  *Overlay
)

// NewOverlay creates a reusable desktop visual indicator overlay.
func NewOverlay(onStop func()) *Overlay {
	return &Overlay{
		onStop: onStop,
	}
}

// Show displays (or updates) the glowing screen border and floating HUD pill.
func (o *Overlay) Show(peer, action string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	if peer != "" {
		o.peer = peer
	}
	if action != "" {
		o.action = action
	}
	o.visible = true
	if !o.started {
		o.started = true
		o.readyCh = make(chan struct{})
		o.doneCh = make(chan struct{})
		go o.runThread()
	}
	ready := o.readyCh
	o.mu.Unlock()

	<-ready

	o.mu.Lock()
	hwnd := o.hudHwnd
	o.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppSync, 0, 0)
	}
}

// Update refreshes the live action text when the overlay is visible.
func (o *Overlay) Update(action string) {
	if o == nil {
		return
	}
	o.mu.Lock()
	if !o.started || o.closed || !o.visible {
		o.mu.Unlock()
		return
	}
	o.action = action
	hwnd := o.hudHwnd
	o.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppSync, 0, 0)
	}
}

// Hide hides the border and floating HUD and releases the emergency hotkey.
func (o *Overlay) Hide() {
	if o == nil {
		return
	}
	o.mu.Lock()
	if !o.started || o.closed {
		o.visible = false
		o.mu.Unlock()
		return
	}
	o.visible = false
	o.hudDragging = false
	o.hudPressStop = false
	o.hudCustomPos = false
	hwnd := o.hudHwnd
	o.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppSync, 0, 0)
	}
}

// Close destroys all overlay windows and exits the UI thread.
func (o *Overlay) Close() {
	if o == nil {
		return
	}
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	o.closed = true
	o.visible = false
	started := o.started
	ready := o.readyCh
	done := o.doneCh
	o.mu.Unlock()

	if !started {
		return
	}
	<-ready
	o.mu.Lock()
	hwnd := o.hudHwnd
	o.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppClose, 0, 0)
	}
	<-done
}

func (o *Overlay) triggerStop() {
	o.Hide()
	if o.onStop != nil {
		go o.onStop()
	}
}

func registerOverlayClasses(hinst uintptr) {
	overlayRegOnce.Do(func() {
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		borderCls, _ := syscall.UTF16PtrFromString("AgentRelayDesktopBorder")
		hudCls, _ := syscall.UTF16PtrFromString("AgentRelayDesktopHUD")

		wc1 := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   borderWndProcCB,
			HInstance:     hinst,
			HCursor:       cursor,
			LpszClassName: borderCls,
		}
		_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc1)))

		wc2 := wndClassExW{
			CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			LpfnWndProc:   hudWndProcCB,
			HInstance:     hinst,
			HCursor:       cursor,
			LpszClassName: hudCls,
		}
		_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc2)))
	})
}

func (o *Overlay) runThread() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(o.doneCh)

	ensureDPIAwareness()
	hinst, _, _ := procGetModuleHandleW.Call(0)
	registerOverlayClasses(hinst)

	borderCls, _ := syscall.UTF16PtrFromString("AgentRelayDesktopBorder")
	hudCls, _ := syscall.UTF16PtrFromString("AgentRelayDesktopHUD")
	emptyTitle, _ := syscall.UTF16PtrFromString("")
	hudTitle, _ := syscall.UTF16PtrFromString("AgentRelay 远程桌面提示")

	borderHwnd, _, _ := procCreateWindowExW.Call(
		wsExLayered|wsExTransparent|wsExTopmost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(borderCls)),
		uintptr(unsafe.Pointer(emptyTitle)),
		wsPopup,
		0, 0, 100, 100,
		0, 0, hinst, 0,
	)

	hudHwnd, _, _ := procCreateWindowExW.Call(
		wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(hudCls)),
		uintptr(unsafe.Pointer(hudTitle)),
		wsPopup,
		0, 0, basePillW+baseShadowPad*2, basePillH+baseShadowPad*2,
		0, 0, hinst, 0,
	)

	if borderHwnd != 0 && procSetWindowDisplayAffinity.Find() == nil {
		_, _, _ = procSetWindowDisplayAffinity.Call(borderHwnd, wdaExcludeFromCapture)
	}
	if hudHwnd != 0 && procSetWindowDisplayAffinity.Find() == nil {
		_, _, _ = procSetWindowDisplayAffinity.Call(hudHwnd, wdaExcludeFromCapture)
	}

	overlayMu.Lock()
	if borderHwnd != 0 {
		overlayByHwnd[borderHwnd] = o
	}
	if hudHwnd != 0 {
		overlayByHwnd[hudHwnd] = o
	}
	overlayMu.Unlock()

	o.mu.Lock()
	o.borderHwnd = borderHwnd
	o.hudHwnd = hudHwnd
	o.mu.Unlock()
	close(o.readyCh)

	o.syncOnUIThread()

	var msg winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	o.uninstallEscHook()
	overlayMu.Lock()
	delete(overlayByHwnd, borderHwnd)
	delete(overlayByHwnd, hudHwnd)
	if activeOverlay == o {
		activeOverlay = nil
	}
	overlayMu.Unlock()
}

func (o *Overlay) installEscHook() {
	o.mu.Lock()
	already := o.kbdHook != 0
	o.mu.Unlock()
	if already {
		return
	}
	overlayMu.Lock()
	activeOverlay = o
	overlayMu.Unlock()
	h, _, _ := procSetWindowsHookExW.Call(whKeyboardLL, escHookCB, 0, 0)
	if h != 0 {
		o.mu.Lock()
		o.kbdHook = h
		o.mu.Unlock()
	}
}

func (o *Overlay) uninstallEscHook() {
	o.mu.Lock()
	h := o.kbdHook
	o.kbdHook = 0
	o.mu.Unlock()
	if h != 0 {
		_, _, _ = procUnhookWindowsHookEx.Call(h)
	}
	overlayMu.Lock()
	if activeOverlay == o {
		activeOverlay = nil
	}
	overlayMu.Unlock()
}

// Low-level keyboard hook intercepts physical Esc before any foreground window receives it,
// while ignoring synthetic SendInput keystrokes (LLKHF_INJECTED) from AI remote_keyboard.
var escHookCB = syscall.NewCallback(func(code int32, wparam, lparam uintptr) uintptr {
	if code >= 0 && (wparam == wmKeyDown || wparam == wmSysKeyDown) && lparam != 0 {
		var kb kbdLLHookStruct
		_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&kb)), lparam, unsafe.Sizeof(kb))
		if kb.VkCode == uint32(VKEscape) && (kb.Flags&llkhfInjected) == 0 {
			overlayMu.Lock()
			o := activeOverlay
			overlayMu.Unlock()
			if o != nil {
				o.triggerStop()
				return 1 // consume physical Esc so it doesn't cancel underlying app dialogs
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(code), wparam, lparam)
	return r
})

func (o *Overlay) syncOnUIThread() {
	o.mu.Lock()
	visible := o.visible
	borderHwnd := o.borderHwnd
	hudHwnd := o.hudHwnd
	customPos := o.hudCustomPos
	curX, curY := o.hudX, o.hudY
	o.mu.Unlock()

	if !visible {
		o.uninstallEscHook()
		if hudHwnd != 0 {
			_, _, _ = procShowWindow.Call(hudHwnd, swHide)
		}
		if borderHwnd != 0 {
			_, _, _ = procShowWindow.Call(borderHwnd, swHide)
		}
		return
	}

	info, err := ListScreens()
	if err != nil || len(info.Displays) == 0 {
		return
	}
	primary := info.Displays[0].Bounds

	if borderHwnd != 0 && primary.Width > 0 && primary.Height > 0 {
		paintGlowBorderLayered(borderHwnd, primary)
		_, _, _ = procShowWindow.Call(borderHwnd, swShowNoActivate)
		_, _, _ = procSetWindowPos.Call(borderHwnd, hwndTopmost,
			uintptr(int32(primary.Left)), uintptr(int32(primary.Top)),
			uintptr(primary.Width), uintptr(primary.Height),
			swpNoAct|swpShowWin)
	}

	if hudHwnd != 0 {
		scale := info.Displays[0].DPIScale
		if scale < 1.0 {
			scale = 1.0
		}
		pad := int(math.Round(float64(baseShadowPad) * scale))
		pw := int(math.Round(float64(basePillW) * scale))
		ph := int(math.Round(float64(basePillH) * scale))
		w := pw + pad*2
		h := ph + pad*2
		topOff := int(math.Round(float64(baseTopMargin) * scale))

		hx := curX
		hy := curY
		if !customPos {
			hx = primary.Left + (primary.Width-w)/2
			hy = primary.Top + topOff - pad
		}

		o.mu.Lock()
		o.hudW = w
		o.hudH = h
		o.hudPad = pad
		o.hudScale = scale
		o.hudX = hx
		o.hudY = hy
		o.virtualRect = info.VirtualRect
		o.mu.Unlock()

		o.installEscHook()
		o.renderHUDLayered(hudHwnd)
		_, _, _ = procShowWindow.Call(hudHwnd, swShowNoActivate)
		_, _, _ = procSetWindowPos.Call(hudHwnd, hwndTopmost,
			uintptr(int32(hx)), uintptr(int32(hy)),
			uintptr(w), uintptr(h),
			swpNoAct|swpShowWin)
	}
}

// paintGlowBorderLayered renders a smooth anti-aliased glowing brand-blue border around rect.
func paintGlowBorderLayered(hwnd uintptr, r Rect) {
	w, h := r.Width, r.Height
	if w <= 0 || h <= 0 {
		return
	}
	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return
	}
	defer procDeleteDC.Call(hdcMem)

	var bi bitmapInfo
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth = int32(w)
	bi.BmiHeader.BiHeight = -int32(h)
	bi.BmiHeader.BiPlanes = 1
	bi.BmiHeader.BiBitCount = 32
	bi.BmiHeader.BiCompression = biRGB

	var bits unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(hdcScreen, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		return
	}
	defer procDeleteObject.Call(hbm)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hbm)
	defer procSelectObject.Call(hdcMem, oldObj)

	pix := unsafe.Slice((*byte)(bits), w*h*4)
	const core = 4
	const glow = 14
	coreR, coreG, coreB := 0x25, 0x63, 0xEB
	glowR, glowG, glowB := 0x3B, 0x82, 0xF6

	setPix := func(x, y int, c color.RGBA) {
		idx := (y*w + x) * 4
		a := uint32(c.A)
		pix[idx+0] = byte(uint32(c.B) * a / 255)
		pix[idx+1] = byte(uint32(c.G) * a / 255)
		pix[idx+2] = byte(uint32(c.R) * a / 255)
		pix[idx+3] = byte(a)
	}

	pixelColor := func(dist int) color.RGBA {
		if dist < core {
			return color.RGBA{R: uint8(coreR), G: uint8(coreG), B: uint8(coreB), A: 235}
		}
		if dist < glow {
			t := 1.0 - float64(dist-core)/float64(glow-core)
			a := uint8(math.Round(135.0 * t * t))
			return color.RGBA{R: uint8(glowR), G: uint8(glowG), B: uint8(glowB), A: a}
		}
		return color.RGBA{}
	}

	for y := 0; y < minInt(glow, h); y++ {
		for x := 0; x < w; x++ {
			d := minInt(y, minInt(x, w-1-x))
			setPix(x, y, pixelColor(d))
		}
	}
	for y := maxInt(glow, h-glow); y < h; y++ {
		dy := h - 1 - y
		for x := 0; x < w; x++ {
			d := minInt(dy, minInt(x, w-1-x))
			setPix(x, y, pixelColor(d))
		}
	}
	for y := glow; y < h-glow; y++ {
		for x := 0; x < minInt(glow, w); x++ {
			setPix(x, y, pixelColor(x))
		}
		for x := maxInt(glow, w-glow); x < w; x++ {
			setPix(x, y, pixelColor(w-1-x))
		}
	}

	ptDst := winPoint{X: int32(r.Left), Y: int32(r.Top)}
	ptSrc := winPoint{X: 0, Y: 0}
	sz := winSize{CX: int32(w), CY: int32(h)}
	bf := blendFunction{BlendOp: acSrcOver, SourceConstantAlpha: 255, AlphaFormat: acSrcAlp}
	_, _, _ = procUpdateLayeredWindow.Call(
		hwnd, hdcScreen,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		hdcMem,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
}

func (o *Overlay) hudMetrics() (w, h, pad int, scale float64) {
	o.mu.Lock()
	w, h, pad, scale = o.hudW, o.hudH, o.hudPad, o.hudScale
	o.mu.Unlock()
	if scale < 1.0 {
		scale = 1.0
	}
	if pad <= 0 {
		pad = baseShadowPad
	}
	if w <= 0 {
		w = basePillW + pad*2
	}
	if h <= 0 {
		h = basePillH + pad*2
	}
	return w, h, pad, scale
}

func (o *Overlay) stopBtnRect() image.Rectangle {
	w, h, pad, s := o.hudMetrics()
	inPad := int(math.Round(6 * s))
	btnW := int(math.Round(float64(baseStopBtnW) * s))
	return image.Rect(w-pad-btnW-inPad, pad+inPad, w-pad-inPad, h-pad-inPad)
}

func (o *Overlay) pillRect() image.Rectangle {
	w, h, pad, _ := o.hudMetrics()
	return image.Rect(pad, pad, w-pad, h-pad)
}

func rgb(r, g, b byte) uintptr {
	return uintptr(r) | (uintptr(g) << 8) | (uintptr(b) << 16)
}

// sdRoundedBox computes signed distance from point (px, py) to a rounded rectangle [x0, x1] x [y0, y1] with corner radius rad.
func sdRoundedBox(px, py, x0, y0, x1, y1, rad float64) float64 {
	cx := (x0 + x1) * 0.5
	cy := (y0 + y1) * 0.5
	bx := (x1-x0)*0.5 - rad
	by := (y1-y0)*0.5 - rad
	qx := math.Abs(px-cx) - bx
	qy := math.Abs(py-cy) - by
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rad
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// blendOver premultiplied-over composites straight (r,g,b) with opacity a in [0,1] onto premultiplied BGRA pixel.
func blendOver(pix []byte, idx int, r, g, b, a float64) {
	if a <= 0 {
		return
	}
	inv := 1.0 - a
	dstB := float64(pix[idx+0])
	dstG := float64(pix[idx+1])
	dstR := float64(pix[idx+2])
	dstA := float64(pix[idx+3])
	outB := b*a + dstB*inv
	outG := g*a + dstG*inv
	outR := r*a + dstR*inv
	outA := 255.0*a + dstA*inv
	pix[idx+0] = byte(math.Min(255, math.Round(outB)))
	pix[idx+1] = byte(math.Min(255, math.Round(outG)))
	pix[idx+2] = byte(math.Min(255, math.Round(outR)))
	pix[idx+3] = byte(math.Min(255, math.Round(outA)))
}

// renderHUDLayered renders the floating pill with exact SDF anti-aliasing, soft drop shadow,
// crisp antialiased text, and updates the window via UpdateLayeredWindow.
func (o *Overlay) renderHUDLayered(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	w, h, pad, s := o.hudMetrics()
	sc := func(v float64) int { return int(math.Round(v * s)) }

	o.mu.Lock()
	peer := o.peer
	action := o.action
	hover := o.hudHover
	hx, hy := o.hudX, o.hudY
	o.mu.Unlock()

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return
	}
	defer procDeleteDC.Call(hdcMem)

	var bi bitmapInfo
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth = int32(w)
	bi.BmiHeader.BiHeight = -int32(h)
	bi.BmiHeader.BiPlanes = 1
	bi.BmiHeader.BiBitCount = 32
	bi.BmiHeader.BiCompression = biRGB

	var bits unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(hdcScreen, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		return
	}
	defer procDeleteObject.Call(hbm)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hbm)
	defer procSelectObject.Call(hdcMem, oldObj)

	pix := unsafe.Slice((*byte)(bits), w*h*4)

	// Pill geometry
	px0, py0 := float64(pad), float64(pad)
	px1, py1 := float64(w-pad), float64(h-pad)
	pillR := (py1 - py0) * 0.5
	borderW := 1.6 * s
	shadowBlur := float64(pad) * 0.85
	shadowOffY := 3.0 * s

	// Stop button geometry
	sr := o.stopBtnRect()
	sx0, sy0, sx1, sy1 := float64(sr.Min.X), float64(sr.Min.Y), float64(sr.Max.X), float64(sr.Max.Y)
	stopR := (sy1 - sy0) * 0.5

	// Hotkey chip geometry
	hkW := float64(sc(float64(baseHotkeyW)))
	hkGap := float64(sc(8))
	hkPadY := float64(sc(9))
	hx0, hy0 := sx0-hkGap-hkW, py0+hkPadY
	hx1, hy1 := sx0-hkGap, py1-hkPadY
	hkR := (hy1 - hy0) * 0.5

	// Drag grip (3 subtle pairs of dots on the far left to hint draggability) + online green dot
	gripX0 := px0 + 14.0*s
	gripX1 := px0 + 18.5*s
	gripCY := (py0 + py1) * 0.5
	gripGapY := 4.5 * s
	gripR := 1.15 * s

	dotCX := px0 + 33.0*s
	dotCY := (py0 + py1) * 0.5
	haloR := 7.5 * s
	dotR := 4.2 * s

	btnR, btnG, btnB := float64(0xDC), float64(0x26), float64(0x26)
	if hover {
		btnR, btnG, btnB = 0xB9, 0x1C, 0x1C
	}

	// Render crisp anti-aliased vector shapes directly into premultiplied BGRA DIB.
	for y := 0; y < h; y++ {
		fy := float64(y) + 0.5
		for x := 0; x < w; x++ {
			fx := float64(x) + 0.5
			idx := (y*w + x) * 4

			// 1. Soft drop shadow underneath the pill
			ds := sdRoundedBox(fx, fy-shadowOffY, px0, py0, px1, py1, pillR)
			if ds > 0 && ds < shadowBlur {
				t := 1.0 - ds/shadowBlur
				blendOver(pix, idx, 0x0F, 0x17, 0x2A, 0.16*t*t)
			}

			// 2. Crisp white pill fill + AgentRelay brand-blue hairline border (#2563EB)
			dp := sdRoundedBox(fx, fy, px0, py0, px1, py1, pillR)
			outerCov := clamp01(0.5 - dp)
			if outerCov > 0 {
				innerCov := clamp01(0.5 - (dp + borderW))
				// Border ring
				blendOver(pix, idx, 0x25, 0x63, 0xEB, outerCov*0.95)
				// Interior white surface (#FFFFFF)
				if innerCov > 0 {
					blendOver(pix, idx, 0xFF, 0xFF, 0xFF, innerCov)
				}
			}

			// 3. Subtle 2x3 drag-handle dots on the left (#94A3B8)
			if fx >= gripX0-3*s && fx <= gripX1+3*s {
				for _, gx := range []float64{gripX0, gripX1} {
					for _, gy := range []float64{gripCY - gripGapY, gripCY, gripCY + gripGapY} {
						dg := math.Hypot(fx-gx, fy-gy) - gripR
						if cov := clamp01(0.5 - dg); cov > 0 {
							blendOver(pix, idx, 0x94, 0xA3, 0xB8, cov*0.85)
						}
					}
				}
			}

			// 4. Online green halo + solid dot (#12B54B)
			if fx >= dotCX-haloR-2 && fx <= dotCX+haloR+2 && fy >= dotCY-haloR-2 && fy <= dotCY+haloR+2 {
				dist := math.Hypot(fx-dotCX, fy-dotCY)
				if cov := clamp01(0.5 - (dist - haloR)); cov > 0 {
					blendOver(pix, idx, 0xDC, 0xFC, 0xE7, cov)
				}
				if cov := clamp01(0.5 - (dist - dotR)); cov > 0 {
					blendOver(pix, idx, 0x12, 0xB5, 0x4B, cov)
				}
			}

			// 5. Hotkey chip (#EDF3FB fill + #DDE4EE border)
			if fx >= hx0-2 && fx <= hx1+2 && fy >= hy0-2 && fy <= hy1+2 {
				dh := sdRoundedBox(fx, fy, hx0, hy0, hx1, hy1, hkR)
				if cov := clamp01(0.5 - dh); cov > 0 {
					blendOver(pix, idx, 0xDD, 0xE4, 0xEE, cov)
					if ic := clamp01(0.5 - (dh + 1.0*s)); ic > 0 {
						blendOver(pix, idx, 0xED, 0xF3, 0xFB, ic)
					}
				}
			}

			// 6. Stop button red pill
			if fx >= sx0-2 && fx <= sx1+2 && fy >= sy0-2 && fy <= sy1+2 {
				db := sdRoundedBox(fx, fy, sx0, sy0, sx1, sy1, stopR)
				if cov := clamp01(0.5 - db); cov > 0 {
					blendOver(pix, idx, btnR, btnG, btnB, cov)
				}
			}
		}
	}

	// Render crisp antialiased GDI text on top of the 100% opaque pill interior,
	// then restore alpha=255 for the opaque interior pixels GDI cleared to 0.
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	mainFontH := -sc(14)
	font, _, _ := procCreateFontW.Call(
		uintptr(int32(mainFontH)),
		0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 4, 0, // ANTIALIASED_QUALITY = 4
		uintptr(unsafe.Pointer(face)),
	)
	smallFontH := -sc(11.5)
	smallFont, _, _ := procCreateFontW.Call(
		uintptr(int32(smallFontH)),
		0, 0, 0, 500, 0, 0, 0, 1, 0, 0, 4, 0,
		uintptr(unsafe.Pointer(face)),
	)
	oldFont, _, _ := procSelectObject.Call(hdcMem, font)
	defer func() {
		_, _, _ = procSelectObject.Call(hdcMem, oldFont)
		_, _, _ = procDeleteObject.Call(font)
		_, _, _ = procDeleteObject.Call(smallFont)
	}()

	_, _, _ = procSetBkMode.Call(hdcMem, bkTransparent)
	_, _, _ = procSetTextColor.Call(hdcMem, rgb(0x14, 0x1D, 0x31))

	label := "桌面正在被远程使用"
	if strings.TrimSpace(action) != "" {
		label = "桌面使用中 · " + strings.TrimSpace(action)
	} else if strings.TrimSpace(peer) != "" {
		label = "桌面使用中 · " + strings.TrimSpace(peer)
	}
	uLabel, _ := syscall.UTF16FromString(label)
	textRect := winRect{Left: int32(px0 + 48*s), Top: int32(py0), Right: int32(hx0 - 10*s), Bottom: int32(py1)}
	_, _, _ = procDrawTextW.Call(hdcMem, uintptr(unsafe.Pointer(&uLabel[0])), uintptr(len(uLabel)-1), uintptr(unsafe.Pointer(&textRect)), dtVCenter|dtSingleLine|dtEndEllip)

	_, _, _ = procSetTextColor.Call(hdcMem, rgb(0xFF, 0xFF, 0xFF))
	btnText, _ := syscall.UTF16FromString("停止控制")
	btnRect := winRect{Left: int32(sr.Min.X), Top: int32(sr.Min.Y), Right: int32(sr.Max.X), Bottom: int32(sr.Max.Y)}
	_, _, _ = procDrawTextW.Call(hdcMem, uintptr(unsafe.Pointer(&btnText[0])), uintptr(len(btnText)-1), uintptr(unsafe.Pointer(&btnRect)), dtCenter|dtVCenter|dtSingleLine)

	_, _, _ = procSelectObject.Call(hdcMem, smallFont)
	_, _, _ = procSetTextColor.Call(hdcMem, rgb(0x53, 0x63, 0x7A))
	hkText, _ := syscall.UTF16FromString("Esc")
	hkWinRect := winRect{Left: int32(hx0), Top: int32(hy0), Right: int32(hx1), Bottom: int32(hy1)}
	_, _, _ = procDrawTextW.Call(hdcMem, uintptr(unsafe.Pointer(&hkText[0])), uintptr(len(hkText)-1), uintptr(unsafe.Pointer(&hkWinRect)), dtCenter|dtVCenter|dtSingleLine)

	// Restore full alpha=255 on the text-bearing opaque pill interior (GDI DrawTextW zeroes alpha byte).
	iy0 := maxInt(0, int(py0+borderW+1))
	iy1 := minInt(h, int(py1-borderW-1))
	ix0 := maxInt(0, int(px0+24*s))
	ix1 := minInt(w, int(px1-borderW-1))
	for y := iy0; y < iy1; y++ {
		fy := float64(y) + 0.5
		for x := ix0; x < ix1; x++ {
			fx := float64(x) + 0.5
			if sdRoundedBox(fx, fy, px0, py0, px1, py1, pillR) < -(borderW + 0.5) {
				pix[(y*w+x)*4+3] = 255
			}
		}
	}

	ptDst := winPoint{X: int32(hx), Y: int32(hy)}
	ptSrc := winPoint{X: 0, Y: 0}
	sz := winSize{CX: int32(w), CY: int32(h)}
	bf := blendFunction{BlendOp: acSrcOver, SourceConstantAlpha: 255, AlphaFormat: acSrcAlp}
	_, _, _ = procUpdateLayeredWindow.Call(
		hwnd, hdcScreen,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		hdcMem,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
}

var borderWndProcCB = syscall.NewCallback(func(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	switch msg {
	case wmMouseActivate:
		return maNoActivate
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
})

var hudWndProcCB = syscall.NewCallback(func(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	overlayMu.Lock()
	o := overlayByHwnd[hwnd]
	overlayMu.Unlock()

	switch msg {
	case wmMouseActivate:
		return maNoActivate
	case wmAppSync:
		if o != nil {
			o.syncOnUIThread()
		}
		return 0
	case wmAppClose:
		if o != nil {
			o.uninstallEscHook()
			o.mu.Lock()
			bh := o.borderHwnd
			o.mu.Unlock()
			if bh != 0 {
				_, _, _ = procDestroyWindow.Call(bh)
			}
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	case wmSetCursor:
		if o != nil {
			o.mu.Lock()
			hover := o.hudHover
			o.mu.Unlock()
			cid := uintptr(idcSizeAll)
			if hover {
				cid = uintptr(idcHand)
			}
			if cur, _, _ := procLoadCursorW.Call(0, cid); cur != 0 {
				_, _, _ = procSetCursor.Call(cur)
				return 1
			}
		}
	case wmLButtonDown:
		if o != nil {
			x := int(int16(lparam & 0xFFFF))
			y := int(int16((lparam >> 16) & 0xFFFF))
			sr := o.stopBtnRect()
			if x >= sr.Min.X && x <= sr.Max.X && y >= sr.Min.Y && y <= sr.Max.Y {
				o.mu.Lock()
				o.hudPressStop = true
				o.hudDragging = false
				o.mu.Unlock()
				_, _, _ = procSetCapture.Call(hwnd)
				return 0
			}
			pr := o.pillRect()
			if x >= pr.Min.X && x <= pr.Max.X && y >= pr.Min.Y && y <= pr.Max.Y {
				cx, cy := getCursorPos()
				o.mu.Lock()
				o.hudDragging = true
				o.hudPressStop = false
				o.dragStartCur = winPoint{X: int32(cx), Y: int32(cy)}
				o.dragStartWin = winPoint{X: int32(o.hudX), Y: int32(o.hudY)}
				o.mu.Unlock()
				_, _, _ = procSetCapture.Call(hwnd)
				return 0
			}
		}
		return 0
	case wmMouseMove:
		if o != nil {
			o.mu.Lock()
			dragging := o.hudDragging
			startCur := o.dragStartCur
			startWin := o.dragStartWin
			vrect := o.virtualRect
			w, h, pad := o.hudW, o.hudH, o.hudPad
			o.mu.Unlock()

			if dragging {
				cx, cy := getCursorPos()
				nx := int(startWin.X) + (cx - int(startCur.X))
				ny := int(startWin.Y) + (cy - int(startCur.Y))
				if vrect.Width > 0 && vrect.Height > 0 {
					minX := vrect.Left - pad
					maxX := vrect.Left + vrect.Width - w + pad
					minY := vrect.Top - pad
					maxY := vrect.Top + vrect.Height - h + pad
					if nx < minX {
						nx = minX
					} else if nx > maxX {
						nx = maxX
					}
					if ny < minY {
						ny = minY
					} else if ny > maxY {
						ny = maxY
					}
				}
				o.mu.Lock()
				o.hudX = nx
				o.hudY = ny
				o.hudCustomPos = true
				o.mu.Unlock()
				_, _, _ = procSetWindowPos.Call(hwnd, hwndTopmost,
					uintptr(int32(nx)), uintptr(int32(ny)),
					0, 0, swpNoSize|swpNoAct)
				return 0
			}

			x := int(int16(lparam & 0xFFFF))
			y := int(int16((lparam >> 16) & 0xFFFF))
			sr := o.stopBtnRect()
			in := x >= sr.Min.X && x <= sr.Max.X && y >= sr.Min.Y && y <= sr.Max.Y
			o.mu.Lock()
			changed := o.hudHover != in
			o.hudHover = in
			o.mu.Unlock()
			if changed {
				o.renderHUDLayered(hwnd)
			}
		}
		return 0
	case wmLButtonUp:
		if o != nil {
			o.mu.Lock()
			dragging := o.hudDragging
			pressStop := o.hudPressStop
			o.hudDragging = false
			o.hudPressStop = false
			o.mu.Unlock()
			if dragging || pressStop {
				_, _, _ = procReleaseCapture.Call()
			}
			if pressStop {
				x := int(int16(lparam & 0xFFFF))
				y := int(int16((lparam >> 16) & 0xFFFF))
				sr := o.stopBtnRect()
				if x >= sr.Min.X && x <= sr.Max.X && y >= sr.Min.Y && y <= sr.Max.Y {
					o.triggerStop()
				}
			}
		}
		return 0
	case wmCaptureChg:
		if o != nil {
			o.mu.Lock()
			o.hudDragging = false
			o.hudPressStop = false
			o.mu.Unlock()
		}
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
})
