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

	procGetModuleHandleW          = modKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW          = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW           = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow             = modUser32.NewProc("DestroyWindow")
	procShowWindow                = modUser32.NewProc("ShowWindow")
	procSetWindowPos              = modUser32.NewProc("SetWindowPos")
	procDefWindowProcW            = modUser32.NewProc("DefWindowProcW")
	procGetMessageW               = modUser32.NewProc("GetMessageW")
	procTranslateMessage          = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW          = modUser32.NewProc("DispatchMessageW")
	procPostMessageW              = modUser32.NewProc("PostMessageW")
	procPostQuitMessage           = modUser32.NewProc("PostQuitMessage")
	procUpdateLayeredWindow       = modUser32.NewProc("UpdateLayeredWindow")
	procSetWindowDisplayAffinity  = modUser32.NewProc("SetWindowDisplayAffinity")
	procRegisterHotKey            = modUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey          = modUser32.NewProc("UnregisterHotKey")
	procLoadCursorW               = modUser32.NewProc("LoadCursorW")
	procInvalidateRect            = modUser32.NewProc("InvalidateRect")
	procBeginPaint                = modUser32.NewProc("BeginPaint")
	procEndPaint                  = modUser32.NewProc("EndPaint")
	procFillRect                  = modUser32.NewProc("FillRect")
	procDrawTextW                 = modUser32.NewProc("DrawTextW")
	procSetWindowRgn              = modUser32.NewProc("SetWindowRgn")
	procCreateSolidBrush          = modGdi32.NewProc("CreateSolidBrush")
	procCreatePen                 = modGdi32.NewProc("CreatePen")
	procCreateFontW               = modGdi32.NewProc("CreateFontW")
	procCreateRoundRectRgn        = modGdi32.NewProc("CreateRoundRectRgn")
	procRoundRect                 = modGdi32.NewProc("RoundRect")
	procEllipse                   = modGdi32.NewProc("Ellipse")
	procSetBkMode                 = modGdi32.NewProc("SetBkMode")
	procSetTextColor              = modGdi32.NewProc("SetTextColor")
	procCreateDIBSection          = modGdi32.NewProc("CreateDIBSection")
	procSetLayeredWindowAttributes = modUser32.NewProc("SetLayeredWindowAttributes")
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
	wmPaint         = 0x000F
	wmMouseActivate = 0x0021
	wmLButtonUp     = 0x0202
	wmMouseMove     = 0x0200
	wmHotKey        = 0x0312
	wmAppSync       = 0x8000 + 41
	wmAppClose      = 0x8000 + 42

	maNoActivate = 3

	ulwAlpha  = 0x00000002
	acSrcOver = 0x00
	acSrcAlp  = 0x01
	lwaAlpha  = 0x00000002

	wdaExcludeFromCapture = 0x00000011

	modAlt     = 0x0001
	modControl = 0x0002
	modNoRep   = 0x4000
	hotKeyStop = 0xA701

	dtCenter     = 0x00000001
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	dtEndEllip   = 0x00008000

	psSolid            = 0
	bkTransparent      = 1
	idcArrow           = 32512
	idcHand            = 32649
	baseHudWidth       = 472
	baseHudHeight      = 46
	baseHudTopMargin   = 62
	baseHotkeyWidth    = 96
	baseStopBtnWidth   = 96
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

type paintStruct struct {
	Hdc        uintptr
	FErase     int32
	RcPaint    winRect
	FRestore   int32
	FIncUpdate int32
	RgbReserve [32]byte
}

// Overlay displays a Computer-Use / SkyDive inspired glowing screen border
// and a top-center floating pill HUD with a clickable "Stop" button + Ctrl+Alt+Esc hotkey.
// Both windows use WDA_EXCLUDEFROMCAPTURE so AI screenshots remain completely clean.
type Overlay struct {
	onStop func()

	mu         sync.Mutex
	started    bool
	closed     bool
	visible    bool
	peer       string
	action     string
	borderHwnd uintptr
	hudHwnd    uintptr
	hudW       int
	hudH       int
	hudScale   float64
	hudHover   bool
	readyCh    chan struct{}
	doneCh     chan struct{}
}

var (
	overlayRegOnce sync.Once
	overlayMu      sync.Mutex
	overlayByHwnd  = map[uintptr]*Overlay{}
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

// Update refreshes the live action badge text when the overlay is visible.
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
	hudTitle, _ := syscall.UTF16PtrFromString("AgentRelay 远程接管提示")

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
		0, 0, baseHudWidth, baseHudHeight,
		0, 0, hinst, 0,
	)

	if borderHwnd != 0 && procSetWindowDisplayAffinity.Find() == nil {
		_, _, _ = procSetWindowDisplayAffinity.Call(borderHwnd, wdaExcludeFromCapture)
	}
	if hudHwnd != 0 {
		if procSetWindowDisplayAffinity.Find() == nil {
			_, _, _ = procSetWindowDisplayAffinity.Call(hudHwnd, wdaExcludeFromCapture)
		}
		_, _, _ = procSetLayeredWindowAttributes.Call(hudHwnd, 0, 248, lwaAlpha)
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

	if hudHwnd != 0 {
		_, _, _ = procUnregisterHotKey.Call(hudHwnd, hotKeyStop)
	}
	overlayMu.Lock()
	delete(overlayByHwnd, borderHwnd)
	delete(overlayByHwnd, hudHwnd)
	overlayMu.Unlock()
}

func (o *Overlay) syncOnUIThread() {
	o.mu.Lock()
	visible := o.visible
	borderHwnd := o.borderHwnd
	hudHwnd := o.hudHwnd
	o.mu.Unlock()

	if !visible {
		if hudHwnd != 0 {
			_, _, _ = procUnregisterHotKey.Call(hudHwnd, hotKeyStop)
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
		w := int(math.Round(float64(baseHudWidth) * scale))
		h := int(math.Round(float64(baseHudHeight) * scale))
		topOff := int(math.Round(float64(baseHudTopMargin) * scale))

		o.mu.Lock()
		sizeChanged := o.hudW != w || o.hudH != h
		o.hudW = w
		o.hudH = h
		o.hudScale = scale
		o.mu.Unlock()

		if sizeChanged {
			rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(h), uintptr(h))
			if rgn != 0 {
				_, _, _ = procSetWindowRgn.Call(hudHwnd, rgn, 1)
			}
		}

		_, _, _ = procRegisterHotKey.Call(hudHwnd, hotKeyStop, modControl|modAlt|modNoRep, uintptr(VKEscape))
		hx := primary.Left + (primary.Width-w)/2
		hy := primary.Top + topOff
		_, _, _ = procSetWindowPos.Call(hudHwnd, hwndTopmost,
			uintptr(int32(hx)), uintptr(int32(hy)),
			uintptr(w), uintptr(h),
			swpNoAct|swpShowWin)
		_, _, _ = procShowWindow.Call(hudHwnd, swShowNoActivate)
		_, _, _ = procInvalidateRect.Call(hudHwnd, 0, 1)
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
	// Clear transparent interior quickly, then draw crisp 4px brand-blue core + 10px soft glow halo.
	const core = 4
	const glow = 14
	coreR, coreG, coreB := 0x25, 0x63, 0xEB
	glowR, glowG, glowB := 0x3B, 0x82, 0xF6

	setPix := func(x, y int, c color.RGBA) {
		idx := (y*w + x) * 4
		a := uint32(c.A)
		// Premultiplied BGRA for UpdateLayeredWindow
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

	// Top & bottom bands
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
	// Left & right bands (excluding corners already filled)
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

func (o *Overlay) hudMetrics() (w, h int, scale float64) {
	o.mu.Lock()
	w, h, scale = o.hudW, o.hudH, o.hudScale
	o.mu.Unlock()
	if scale < 1.0 {
		scale = 1.0
	}
	if w <= 0 {
		w = baseHudWidth
	}
	if h <= 0 {
		h = baseHudHeight
	}
	return w, h, scale
}

func (o *Overlay) stopBtnRect() image.Rectangle {
	w, h, s := o.hudMetrics()
	pad := int(math.Round(6 * s))
	btnW := int(math.Round(float64(baseStopBtnWidth) * s))
	return image.Rect(w-btnW-pad, pad, w-pad, h-pad)
}

func rgb(r, g, b byte) uintptr {
	return uintptr(r) | (uintptr(g) << 8) | (uintptr(b) << 16)
}

func (o *Overlay) paintHUD(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	o.mu.Lock()
	peer := o.peer
	action := o.action
	hover := o.hudHover
	o.mu.Unlock()

	w, h, s := o.hudMetrics()
	sc := func(v float64) int { return int(math.Round(v * s)) }

	// AgentRelay light-theme frosted pill: crisp white surface + cool brand-blue border (#1559ED / #93C5FD)
	bgBrush, _, _ := procCreateSolidBrush.Call(rgb(0xFF, 0xFF, 0xFF))
	borderPen, _, _ := procCreatePen.Call(psSolid, uintptr(maxInt(2, sc(2))), rgb(0x25, 0x63, 0xEB))
	oldBrush, _, _ := procSelectObject.Call(hdc, bgBrush)
	oldPen, _, _ := procSelectObject.Call(hdc, borderPen)
	_, _, _ = procRoundRect.Call(hdc, 1, 1, uintptr(w-1), uintptr(h-1), uintptr(h-2), uintptr(h-2))
	_, _, _ = procSelectObject.Call(hdc, oldBrush)
	_, _, _ = procSelectObject.Call(hdc, oldPen)
	_, _, _ = procDeleteObject.Call(bgBrush)
	_, _, _ = procDeleteObject.Call(borderPen)

	// Online green pulse dot (#12B54B) with soft green halo ring
	haloBrush, _, _ := procCreateSolidBrush.Call(rgb(0xDC, 0xFC, 0xE7))
	haloPen, _, _ := procCreatePen.Call(psSolid, 1, rgb(0xDC, 0xFC, 0xE7))
	ohb, _, _ := procSelectObject.Call(hdc, haloBrush)
	ohp, _, _ := procSelectObject.Call(hdc, haloPen)
	dotCX := sc(22)
	dotCY := h / 2
	haloR := sc(8)
	_, _, _ = procEllipse.Call(hdc, uintptr(dotCX-haloR), uintptr(dotCY-haloR), uintptr(dotCX+haloR), uintptr(dotCY+haloR))
	_, _, _ = procSelectObject.Call(hdc, ohb)
	_, _, _ = procSelectObject.Call(hdc, ohp)
	_, _, _ = procDeleteObject.Call(haloBrush)
	_, _, _ = procDeleteObject.Call(haloPen)

	dotBrush, _, _ := procCreateSolidBrush.Call(rgb(0x12, 0xB5, 0x4B))
	dotPen, _, _ := procCreatePen.Call(psSolid, 1, rgb(0x12, 0xB5, 0x4B))
	ob2, _, _ := procSelectObject.Call(hdc, dotBrush)
	op2, _, _ := procSelectObject.Call(hdc, dotPen)
	dotR := sc(4.5)
	_, _, _ = procEllipse.Call(hdc, uintptr(dotCX-dotR), uintptr(dotCY-dotR), uintptr(dotCX+dotR), uintptr(dotCY+dotR))
	_, _, _ = procSelectObject.Call(hdc, ob2)
	_, _, _ = procSelectObject.Call(hdc, op2)
	_, _, _ = procDeleteObject.Call(dotBrush)
	_, _, _ = procDeleteObject.Call(dotPen)

	// Stop button pill on far right (clean AgentRelay danger pill, generous padding)
	sr := o.stopBtnRect()
	btnCol := rgb(0xDC, 0x26, 0x26)
	if hover {
		btnCol = rgb(0xB9, 0x1C, 0x1C)
	}
	btnBrush, _, _ := procCreateSolidBrush.Call(btnCol)
	btnPen, _, _ := procCreatePen.Call(psSolid, 1, btnCol)
	ob3, _, _ := procSelectObject.Call(hdc, btnBrush)
	op3, _, _ := procSelectObject.Call(hdc, btnPen)
	btnRad := sr.Dy()
	_, _, _ = procRoundRect.Call(hdc, uintptr(sr.Min.X), uintptr(sr.Min.Y), uintptr(sr.Max.X), uintptr(sr.Max.Y), uintptr(btnRad), uintptr(btnRad))
	_, _, _ = procSelectObject.Call(hdc, ob3)
	_, _, _ = procSelectObject.Call(hdc, op3)
	_, _, _ = procDeleteObject.Call(btnBrush)
	_, _, _ = procDeleteObject.Call(btnPen)

	// Hotkey hint chip beside stop button (#EDF3FB cool-blue surface matching AgentRelay sidebar)
	hkW := sc(float64(baseHotkeyWidth))
	hkGap := sc(8)
	hkPadY := sc(9)
	hkRect := image.Rect(sr.Min.X-hkGap-hkW, hkPadY, sr.Min.X-hkGap, h-hkPadY)
	hkBrush, _, _ := procCreateSolidBrush.Call(rgb(0xED, 0xF3, 0xFB))
	hkPen, _, _ := procCreatePen.Call(psSolid, 1, rgb(0xDD, 0xE4, 0xEE))
	ob4, _, _ := procSelectObject.Call(hdc, hkBrush)
	op4, _, _ := procSelectObject.Call(hdc, hkPen)
	hkRad := sc(12)
	_, _, _ = procRoundRect.Call(hdc, uintptr(hkRect.Min.X), uintptr(hkRect.Min.Y), uintptr(hkRect.Max.X), uintptr(hkRect.Max.Y), uintptr(hkRad), uintptr(hkRad))
	_, _, _ = procSelectObject.Call(hdc, ob4)
	_, _, _ = procSelectObject.Call(hdc, op4)
	_, _, _ = procDeleteObject.Call(hkBrush)
	_, _, _ = procDeleteObject.Call(hkPen)

	// Primary typography (AgentRelay #141D31 navy text)
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	mainFontH := -sc(14)
	font, _, _ := procCreateFontW.Call(
		uintptr(int32(mainFontH)),
		0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(face)),
	)
	smallFontH := -sc(11.5)
	smallFont, _, _ := procCreateFontW.Call(
		uintptr(int32(smallFontH)),
		0, 0, 0, 500, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(face)),
	)
	oldFont, _, _ := procSelectObject.Call(hdc, font)
	defer func() {
		_, _, _ = procSelectObject.Call(hdc, oldFont)
		_, _, _ = procDeleteObject.Call(font)
		_, _, _ = procDeleteObject.Call(smallFont)
	}()

	_, _, _ = procSetBkMode.Call(hdc, bkTransparent)
	_, _, _ = procSetTextColor.Call(hdc, rgb(0x14, 0x1D, 0x31))

	label := "AI 远程操控中"
	if strings.TrimSpace(action) != "" {
		label = "AI 操控 · " + strings.TrimSpace(action)
	} else if strings.TrimSpace(peer) != "" {
		label = "远程操控中 · " + strings.TrimSpace(peer)
	}
	uLabel, _ := syscall.UTF16FromString(label)
	textRect := winRect{Left: int32(sc(38)), Top: 0, Right: int32(hkRect.Min.X - sc(10)), Bottom: int32(h)}
	_, _, _ = procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&uLabel[0])), uintptr(len(uLabel)-1), uintptr(unsafe.Pointer(&textRect)), dtVCenter|dtSingleLine|dtEndEllip)

	// Stop button white text ("停止接管")
	_, _, _ = procSetTextColor.Call(hdc, rgb(0xFF, 0xFF, 0xFF))
	btnText, _ := syscall.UTF16FromString("停止接管")
	btnRect := winRect{Left: int32(sr.Min.X), Top: int32(sr.Min.Y), Right: int32(sr.Max.X), Bottom: int32(sr.Max.Y)}
	_, _, _ = procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&btnText[0])), uintptr(len(btnText)-1), uintptr(unsafe.Pointer(&btnRect)), dtCenter|dtVCenter|dtSingleLine)

	// Muted hotkey chip text ("Ctrl+Alt+Esc")
	_, _, _ = procSelectObject.Call(hdc, smallFont)
	_, _, _ = procSetTextColor.Call(hdc, rgb(0x53, 0x63, 0x7A))
	hkText, _ := syscall.UTF16FromString("Ctrl+Alt+Esc")
	hkWinRect := winRect{Left: int32(hkRect.Min.X), Top: int32(hkRect.Min.Y), Right: int32(hkRect.Max.X), Bottom: int32(hkRect.Max.Y)}
	_, _, _ = procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&hkText[0])), uintptr(len(hkText)-1), uintptr(unsafe.Pointer(&hkWinRect)), dtCenter|dtVCenter|dtSingleLine)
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
	case wmHotKey:
		if wparam == hotKeyStop && o != nil {
			o.triggerStop()
		}
		return 0
	case wmMouseMove:
		if o != nil {
			x := int(int16(lparam & 0xFFFF))
			y := int(int16((lparam >> 16) & 0xFFFF))
			sr := o.stopBtnRect()
			in := x >= sr.Min.X && x <= sr.Max.X && y >= sr.Min.Y && y <= sr.Max.Y
			o.mu.Lock()
			changed := o.hudHover != in
			o.hudHover = in
			o.mu.Unlock()
			if changed {
				_, _, _ = procInvalidateRect.Call(hwnd, 0, 1)
			}
		}
		return 0
	case wmLButtonUp:
		if o != nil {
			x := int(int16(lparam & 0xFFFF))
			y := int(int16((lparam >> 16) & 0xFFFF))
			sr := o.stopBtnRect()
			if x >= sr.Min.X && x <= sr.Max.X && y >= sr.Min.Y && y <= sr.Max.Y {
				o.triggerStop()
			}
		}
		return 0
	case wmPaint:
		if o != nil {
			o.paintHUD(hwnd)
			return 0
		}
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
})
