//go:build windows

package gui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
)

var (
	ole32                                = syscall.NewLazyDLL("ole32.dll")
	shell32                              = syscall.NewLazyDLL("shell32.dll")
	user32                               = syscall.NewLazyDLL("user32.dll")
	kernel32                             = syscall.NewLazyDLL("kernel32.dll")
	gdi32                                = syscall.NewLazyDLL("gdi32.dll")
	dwmapi                               = syscall.NewLazyDLL("dwmapi.dll")
	procCoInitializeEx                   = ole32.NewProc("CoInitializeEx")
	procCreateSolidBrush                 = gdi32.NewProc("CreateSolidBrush")
	procDwmSetWindowAttribute            = dwmapi.NewProc("DwmSetWindowAttribute")
	procSetCurrentProcessExplicitAppUMID = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	procSetProcessDpiAwarenessContext    = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware               = user32.NewProc("SetProcessDPIAware")
	imm32                                = syscall.NewLazyDLL("imm32.dll")
	procGetModuleHandleW                 = kernel32.NewProc("GetModuleHandleW")
	procRtlMoveMemory                    = kernel32.NewProc("RtlMoveMemory")
	procRegisterClassExW                 = user32.NewProc("RegisterClassExW")
	procCreateWindowExW                  = user32.NewProc("CreateWindowExW")
	procShowWindow                       = user32.NewProc("ShowWindow")
	procUpdateWindow                     = user32.NewProc("UpdateWindow")
	procGetMessageW                      = user32.NewProc("GetMessageW")
	procTranslateMessage                 = user32.NewProc("TranslateMessage")
	procDispatchMessageW                 = user32.NewProc("DispatchMessageW")
	procDefWindowProcW                   = user32.NewProc("DefWindowProcW")
	procPostQuitMessage                  = user32.NewProc("PostQuitMessage")
	procPostMessageW                     = user32.NewProc("PostMessageW")
	procDestroyWindow                    = user32.NewProc("DestroyWindow")
	procLoadImageW                       = user32.NewProc("LoadImageW")
	procLoadCursorW                      = user32.NewProc("LoadCursorW")
	procGetSystemMetrics                 = user32.NewProc("GetSystemMetrics")
	procGetDpiForWindow                  = user32.NewProc("GetDpiForWindow")
	procMoveWindow                       = user32.NewProc("MoveWindow")
	procSendMessageW                     = user32.NewProc("SendMessageW")
	procReleaseCapture                   = user32.NewProc("ReleaseCapture")
	procIsZoomed                         = user32.NewProc("IsZoomed")
	procSetWindowPos                     = user32.NewProc("SetWindowPos")
	procGetSystemMetricsForDpi           = user32.NewProc("GetSystemMetricsForDpi")
	procDwmExtendFrameIntoClientArea     = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procImmGetDefaultIMEWnd              = imm32.NewProc("ImmGetDefaultIMEWnd")
	procImmGetContext                    = imm32.NewProc("ImmGetContext")
	procImmReleaseContext                = imm32.NewProc("ImmReleaseContext")
	procImmGetConversionStatus           = imm32.NewProc("ImmGetConversionStatus")
	procImmSetConversionStatus           = imm32.NewProc("ImmSetConversionStatus")
)

const (
	wmImeControl          = 0x0283
	imcGetConversionMode  = 0x0001
	imcSetConversionMode  = 0x0002
	imeCmodeAlphanumeric  = 0x0000
	imeCmodeNative        = 0x0001
)

var (
	imePrevValid bool
	imePrevMode  uintptr
)

// setIMEASCII switches the active Windows IME conversion mode to English alphanumeric
// when focusing pairing ID / code inputs, and restores the previous mode on blur.
func setIMEASCII(ascii bool) {
	winMu.Lock()
	hwnd := activeHwnd
	winMu.Unlock()
	if hwnd == 0 {
		return
	}

	// Best effort via both IMM context and default IME window message (covers Microsoft Pinyin TSF bridge).
	if imeWnd, _, _ := procImmGetDefaultIMEWnd.Call(hwnd); imeWnd != 0 {
		if ascii {
			if !imePrevValid {
				if cur, _, _ := procSendMessageW.Call(imeWnd, wmImeControl, imcGetConversionMode, 0); cur&imeCmodeNative != 0 {
					imePrevMode = cur
					imePrevValid = true
				}
			}
			_, _, _ = procSendMessageW.Call(imeWnd, wmImeControl, imcSetConversionMode, imeCmodeAlphanumeric)
		} else if imePrevValid {
			_, _, _ = procSendMessageW.Call(imeWnd, wmImeControl, imcSetConversionMode, imePrevMode)
			imePrevValid = false
		}
	}

	if himc, _, _ := procImmGetContext.Call(hwnd); himc != 0 {
		defer procImmReleaseContext.Call(hwnd, himc)
		var conv, sent uint32
		if r, _, _ := procImmGetConversionStatus.Call(himc, uintptr(unsafe.Pointer(&conv)), uintptr(unsafe.Pointer(&sent))); r != 0 {
			if ascii {
				_, _, _ = procImmSetConversionStatus.Call(himc, uintptr(conv&^imeCmodeNative), uintptr(sent))
			} else if imePrevValid {
				_, _, _ = procImmSetConversionStatus.Call(himc, uintptr(conv|imeCmodeNative), uintptr(sent))
			}
		}
	}
}

const (
	coinitApartmentThreaded  = 0x2
	dpiAwarenessPerMonitorV2 = ^uintptr(3)
	wsOverlappedWindow       = 0x00CF0000
	swShow                    = 5
	swMaximize                = 3
	swMinimize                = 6
	swRestore                 = 9
	smCxScreen                = 0
	smCyScreen                = 1
	smCxFrame                 = 32
	smCyFrame                 = 33
	smCxPaddedBorder          = 92
	imageIcon                 = 1
	lrDefaultSize             = 0x00000040
	lrShared                  = 0x00008000
	idcArrow                  = 32512
	colorWindow               = 5
	navyColorRef              = uint32(0x002a170f) // #0f172a in BGR COLORREF
	lightTextColorRef         = uint32(0x00fcfaf8) // #f8fafc in BGR COLORREF
	dwmwaUseImmersiveDarkMode = uintptr(20)
	dwmwaWindowCornerPref     = uintptr(33)
	dwmwaBorderColor          = uintptr(34)
	dwmwaCaptionColor         = uintptr(35)
	dwmwaTextColor            = uintptr(36)
	dwmwcpRound               = uint32(2)

	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmClose         = 0x0010
	wmGetMinMaxInfo = 0x0024
	wmNcCalcSize    = 0x0083
	wmNcLButtonDown = 0x00A1
	wmAppStartDrag  = 0x8001
	htCaption       = 2
	swpNoMove       = 0x0002
	swpNoSize       = 0x0001
	swpNoZOrder     = 0x0004
	swpFrameChanged = 0x0020
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x, y int32
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type minMaxInfo struct {
	ptReserved     point
	ptMaxSize      point
	ptMaxPosition  point
	ptMinTrackSize point
	ptMaxTrackSize point
}

type winRect struct {
	left, top, right, bottom int32
}

type ncCalcSizeParams struct {
	rgrc  [3]winRect
	lppos uintptr
}

type dwmMargins struct {
	cxLeftWidth, cxRightWidth, cyTopHeight, cyBottomHeight int32
}

var (
	winMu       sync.Mutex
	activeChrom *edge.Chromium
	activeHwnd  uintptr
)

func initNativeProcessIdentity() {
	if appID, err := syscall.UTF16PtrFromString("AgentRelay.Desktop"); err == nil {
		_, _, _ = procSetCurrentProcessExplicitAppUMID.Call(uintptr(unsafe.Pointer(appID)))
	}
	if procSetProcessDpiAwarenessContext.Find() == nil {
		_, _, _ = procSetProcessDpiAwarenessContext.Call(dpiAwarenessPerMonitorV2)
	} else if procSetProcessDPIAware.Find() == nil {
		_, _, _ = procSetProcessDPIAware.Call()
	}
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmNcCalcSize:
		// Remove only the native top caption bar while keeping DWM shadow,
		// rounded corners, Aero Snap, and left/right/bottom resize borders.
		if wParam != 0 && lParam != 0 {
			var rect winRect
			_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&rect)), lParam, unsafe.Sizeof(rect))
			origTop := rect.top
			procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
			_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&rect)), lParam, unsafe.Sizeof(rect))
			rect.top = origTop
			if z, _, _ := procIsZoomed.Call(hwnd); z != 0 {
				pad := int32(8)
				if procGetSystemMetricsForDpi.Find() == nil && procGetDpiForWindow.Find() == nil {
					if d, _, _ := procGetDpiForWindow.Call(hwnd); d > 0 {
						f, _, _ := procGetSystemMetricsForDpi.Call(smCyFrame, d)
						b, _, _ := procGetSystemMetricsForDpi.Call(smCxPaddedBorder, d)
						pad = int32(f + b)
					}
				} else {
					f, _, _ := procGetSystemMetrics.Call(smCyFrame)
					b, _, _ := procGetSystemMetrics.Call(smCxPaddedBorder)
					pad = int32(f + b)
				}
				rect.top = origTop + pad
			}
			_, _, _ = procRtlMoveMemory.Call(lParam, uintptr(unsafe.Pointer(&rect)), unsafe.Sizeof(rect))
			return 0
		}
	case wmAppStartDrag:
		_, _, _ = procReleaseCapture.Call()
		_, _, _ = procSendMessageW.Call(hwnd, wmNcLButtonDown, htCaption, 0)
		return 0
	case wmSize:
		winMu.Lock()
		ch := activeChrom
		winMu.Unlock()
		if ch != nil {
			ch.Resize()
		}
		return 0
	case wmGetMinMaxInfo:
		if lParam == 0 {
			return 0
		}
		var mmi minMaxInfo
		_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&mmi)), lParam, unsafe.Sizeof(mmi))
		scale := uintptr(96)
		if procGetDpiForWindow.Find() == nil && hwnd != 0 {
			if d, _, _ := procGetDpiForWindow.Call(hwnd); d > 0 {
				scale = d
			}
		}
		mmi.ptMinTrackSize.x = int32(760 * scale / 96)
		mmi.ptMinTrackSize.y = int32(560 * scale / 96)
		_, _, _ = procRtlMoveMemory.Call(lParam, uintptr(unsafe.Pointer(&mmi)), unsafe.Sizeof(mmi))
		return 0
	case wmClose:
		winMu.Lock()
		ch := activeChrom
		winMu.Unlock()
		if ch != nil {
			ch.ShuttingDown()
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

// runNativeWindow hosts the UI inside a standalone native Win32 + pure-Go WebView2 window.
// Avoids reflective DLL loaders so security software stays happy.
func runNativeWindow(url string, shutdownCh <-chan struct{}, onClose func()) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	initNativeProcessIdentity()
	_, _, _ = procCoInitializeEx.Call(0, coinitApartmentThreaded)

	hinst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("AgentRelayMainWindow")
	title, _ := syscall.UTF16PtrFromString("AgentRelay")

	// Load embedded multi-size icon (RT_GROUP_ICON id 1 from rsrc_windows_amd64.syso).
	hicon, _, _ := procLoadImageW.Call(hinst, 1, imageIcon, 0, 0, lrDefaultSize|lrShared)
	if hicon == 0 {
		hicon, _, _ = procLoadImageW.Call(0, idcArrow, imageIcon, 0, 0, lrShared)
	}
	hcursor, _, _ := procLoadCursorW.Call(0, idcArrow)

	var bgBrush uintptr = colorWindow + 1
	if procCreateSolidBrush.Find() == nil {
		if b, _, _ := procCreateSolidBrush.Call(uintptr(navyColorRef)); b != 0 {
			bgBrush = b
		}
	}
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hinst,
		hIcon:         hicon,
		hCursor:       hcursor,
		hbrBackground: bgBrush,
		lpszClassName: className,
		hIconSm:       hicon,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	winW := int32(1040)
	winH := int32(740)
	scrW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	scrH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	posX := (int32(scrW) - winW) / 2
	posY := (int32(scrH) - winH) / 2
	if posX < 0 {
		posX = 40
	}
	if posY < 0 {
		posY = 40
	}

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow,
		uintptr(posX), uintptr(posY), uintptr(winW), uintptr(winH),
		0, 0, hinst, 0,
	)
	if hwnd == 0 {
		openFallbackBrowser(url)
		return false
	}
	applyDarkWindowChrome(hwnd)

	// Scale window cleanly for high-DPI monitors before embedding WebView2.
	if procGetDpiForWindow.Find() == nil {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d > 96 {
			sw := int32(uintptr(winW) * d / 96)
			sh := int32(uintptr(winH) * d / 96)
			if sw > int32(scrW)-40 {
				sw = int32(scrW) - 40
			}
			if sh > int32(scrH)-40 {
				sh = int32(scrH) - 40
			}
			sx := (int32(scrW) - sw) / 2
			sy := (int32(scrH) - sh) / 2
			_, _, _ = procMoveWindow.Call(hwnd, uintptr(sx), uintptr(sy), uintptr(sw), uintptr(sh), 0)
		}
	}

	dataPath := ""
	logFile := ""
	if localAppData := os.Getenv("LocalAppData"); localAppData != "" {
		appDir := filepath.Join(localAppData, "AgentRelay")
		dataPath = filepath.Join(appDir, "WebView2")
		logFile = filepath.Join(appDir, "webview.log")
		_ = os.MkdirAll(dataPath, 0o700)
	}
	logMsg := func(msg string) {
		if logFile == "" {
			return
		}
		f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = f.WriteString(msg + "\n")
	}

	// Show parent HWND before Embed so WebView2 gets a valid visible client area immediately.
	_, _, _ = procShowWindow.Call(hwnd, swShow)
	_, _, _ = procUpdateWindow.Call(hwnd)

	chrom := edge.NewChromium()
	chrom.DataPath = dataPath
	chrom.AdditionalBrowserArgs = []string{"--proxy-bypass-list=<-loopback>"}
	chrom.SetPermission(edge.CoreWebView2PermissionKindClipboardRead, edge.CoreWebView2PermissionStateAllow)
	chrom.SetErrorCallback(func(err error) {
		logMsg("[error] " + err.Error())
	})

	winMu.Lock()
	activeChrom = chrom
	activeHwnd = hwnd
	winMu.Unlock()
	defer func() {
		winMu.Lock()
		activeChrom = nil
		activeHwnd = 0
		winMu.Unlock()
	}()

	if !chrom.Embed(hwnd) {
		logMsg("[error] chrom.Embed returned false")
		_, _, _ = procDestroyWindow.Call(hwnd)
		openFallbackBrowser(url)
		return false
	}

	chrom.SetBackgroundColour(15, 23, 42, 255)
	_ = chrom.Show()
	chrom.Resize()
	chrom.Navigate(url)
	chrom.Focus()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-shutdownCh:
			_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
		case <-done:
		}
	}()

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	if onClose != nil {
		onClose()
	}
	return true
}

func applyDarkWindowChrome(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() != nil || hwnd == 0 {
		return
	}
	dark := uint32(1)
	caption := navyColorRef
	border := navyColorRef
	text := lightTextColorRef
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaCaptionColor, uintptr(unsafe.Pointer(&caption)), unsafe.Sizeof(caption))
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&border)), unsafe.Sizeof(border))
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaTextColor, uintptr(unsafe.Pointer(&text)), unsafe.Sizeof(text))
	corner := dwmwcpRound
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPref, uintptr(unsafe.Pointer(&corner)), unsafe.Sizeof(corner))
	if procDwmExtendFrameIntoClientArea.Find() == nil {
		m := dwmMargins{cyTopHeight: 1}
		_, _, _ = procDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&m)))
	}
	_, _, _ = procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpFrameChanged)
}

func winStartDrag() {
	winMu.Lock()
	hwnd := activeHwnd
	winMu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppStartDrag, 0, 0)
	}
}

func winMinimize() {
	winMu.Lock()
	hwnd := activeHwnd
	winMu.Unlock()
	if hwnd != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swMinimize)
	}
}

func winIsMaximized() bool {
	winMu.Lock()
	hwnd := activeHwnd
	winMu.Unlock()
	if hwnd == 0 {
		return false
	}
	z, _, _ := procIsZoomed.Call(hwnd)
	return z != 0
}

func winToggleMaximize() bool {
	winMu.Lock()
	hwnd := activeHwnd
	winMu.Unlock()
	if hwnd == 0 {
		return false
	}
	if z, _, _ := procIsZoomed.Call(hwnd); z != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
		return false
	}
	_, _, _ = procShowWindow.Call(hwnd, swMaximize)
	return true
}

func winClose() {
	winMu.Lock()
	hwnd := activeHwnd
	winMu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
}

func openFallbackBrowser(url string) {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, bin := range candidates {
		if bin == "" {
			continue
		}
		if _, err := os.Stat(bin); err == nil {
			cmd := exec.Command(bin, "--app="+url, "--window-size=1040,740")
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			if err := cmd.Start(); err == nil {
				return
			}
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
