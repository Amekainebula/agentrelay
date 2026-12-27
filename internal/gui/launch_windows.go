//go:build windows

package gui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows/registry"
)

var (
	ole32                                = syscall.NewLazyDLL("ole32.dll")
	shell32                              = syscall.NewLazyDLL("shell32.dll")
	user32                               = syscall.NewLazyDLL("user32.dll")
	kernel32                             = syscall.NewLazyDLL("kernel32.dll")
	gdi32                                = syscall.NewLazyDLL("gdi32.dll")
	dwmapi                               = syscall.NewLazyDLL("dwmapi.dll")
	procFlashWindowEx                    = user32.NewProc("FlashWindowEx")
	procCoInitializeEx                   = ole32.NewProc("CoInitializeEx")
	procCreateSolidBrush                 = gdi32.NewProc("CreateSolidBrush")
	procDwmSetWindowAttribute            = dwmapi.NewProc("DwmSetWindowAttribute")
	procSetCurrentProcessExplicitAppUMID = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	procShellNotifyIconW                 = shell32.NewProc("Shell_NotifyIconW")
	procSetProcessDpiAwarenessContext    = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware               = user32.NewProc("SetProcessDPIAware")
	imm32                                = syscall.NewLazyDLL("imm32.dll")
	procGetModuleHandleW                 = kernel32.NewProc("GetModuleHandleW")
	procRtlMoveMemory                    = kernel32.NewProc("RtlMoveMemory")
	procRegisterClassExW                 = user32.NewProc("RegisterClassExW")
	procRegisterWindowMessageW           = user32.NewProc("RegisterWindowMessageW")
	procCreateWindowExW                  = user32.NewProc("CreateWindowExW")
	procShowWindow                       = user32.NewProc("ShowWindow")
	procUpdateWindow                     = user32.NewProc("UpdateWindow")
	procSetForegroundWindow              = user32.NewProc("SetForegroundWindow")
	procIsIconic                         = user32.NewProc("IsIconic")
	procIsWindowVisible                  = user32.NewProc("IsWindowVisible")
	procGetCursorPos                     = user32.NewProc("GetCursorPos")
	procCreatePopupMenu                  = user32.NewProc("CreatePopupMenu")
	procAppendMenuW                      = user32.NewProc("AppendMenuW")
	procTrackPopupMenu                   = user32.NewProc("TrackPopupMenu")
	procDestroyMenu                      = user32.NewProc("DestroyMenu")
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
	procSetWindowDisplayAffinity         = user32.NewProc("SetWindowDisplayAffinity")
	procSetWindowsHookExW                = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx              = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx                   = user32.NewProc("CallNextHookEx")
)

const (
	wmImeControl         = 0x0283
	imcGetConversionMode = 0x0001
	imcSetConversionMode = 0x0002
	imeCmodeAlphanumeric = 0x0000
	imeCmodeNative       = 0x0001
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
	coinitApartmentThreaded   = 0x2
	dpiAwarenessPerMonitorV2  = ^uintptr(3)
	wsOverlappedWindow        = 0x00CF0000
	wsPopup                   = 0x80000000
	wsExToolWindow            = 0x00000080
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
	dwmwaCloak                = uintptr(13)
	dwmwaUseImmersiveDarkMode = uintptr(20)
	dwmwaWindowCornerPref     = uintptr(33)
	dwmwaBorderColor          = uintptr(34)
	dwmwaCaptionColor         = uintptr(35)
	dwmwaTextColor            = uintptr(36)
	dwmwcpRound               = uint32(2)

	wmDestroy             = 0x0002
	wmSize                = 0x0005
	wmClose               = 0x0010
	wmGetMinMaxInfo       = 0x0024
	wmNcCalcSize          = 0x0083
	wmNcLButtonDown       = 0x00A1
	wmLButtonUp           = 0x0202
	wmLButtonDblClk       = 0x0203
	wmRButtonUp           = 0x0205
	wmAppRestore          = 0x8008
	wmWindowPosChanging   = 0x0046
	wmWindowPosChanged    = 0x0047
	wmAppUncloak          = 0x800A
	wmAppStartDrag        = 0x8001
	wmAppForceClose       = 0x8002
	wmAppTray             = 0x8003
	wmAppTrayUpdate       = 0x8004
	wmAppHideToTray       = 0x8005
	wmAppTrayNotify       = 0x8006
	wmAppCaptureProtect   = 0x8007
	wdaNone               = 0x00000000
	wdaMonitor            = 0x00000001
	wdaExcludeFromCapture = 0x00000011
	whKeyboardLL          = 13
	whMouseLL             = 14
	llmhfInjected         = 0x00000001
	llmhfLowerILInjected  = 0x00000002
	llkhfInjected         = 0x00000010
	llkhfLowerILInjected  = 0x00000002
	wmLButtonDown         = 0x0201
	wmKeyDown             = 0x0100
	wmSysKeyDown          = 0x0104
	htCaption             = 2
	swpNoMove             = 0x0002
	swpNoSize             = 0x0001
	swpNoZOrder           = 0x0004
	swpNoActivate         = 0x0010
	swpFrameChanged       = 0x0020
	swpShowWindow         = 0x0040
	swpHideWindow         = 0x0080

	nimAdd               = 0x00000000
	nimModify            = 0x00000001
	nimDelete            = 0x00000002
	nifMessage           = 0x00000001
	nifIcon              = 0x00000002
	nifTip               = 0x00000004
	nifInfo              = 0x00000010
	niifUser             = 0x00000004
	niifLargeIcon        = 0x00000020
	ninBalloonUserClick  = 0x0405
	flashwTray           = 0x00000002
	flashwTimerNoFG      = 0x0000000C
	mfString             = 0x00000000
	mfGrayed             = 0x00000001
	mfSeparator          = 0x00000800
	tpmRightButton       = 0x0002
	tpmBottomAlign       = 0x0020
	tpmReturnCmd         = 0x0100
	trayIconID           = 1
	idTrayShow           = 1001
	idTrayQuit           = 1002
	idTrayToggleAgent    = 1003
	idTrayDisconnectHost = 1004
	idTrayDisconnectCtrl = 1005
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

// notifyIconDataW matches Win32 NOTIFYICONDATAW (Vista+, 976 bytes on amd64).
type notifyIconDataW struct {
	cbSize            uint32
	hWnd              uintptr
	uID               uint32
	uFlags            uint32
	uCallbackMessage  uint32
	hIcon             uintptr
	szTip             [128]uint16
	dwState           uint32
	dwStateMask       uint32
	szInfo            [256]uint16
	uTimeoutOrVersion uint32
	szInfoTitle       [64]uint16
	dwInfoFlags       uint32
	guidItem          [16]byte
	hBalloonIcon      uintptr
}

type flashWInfo struct {
	cbSize    uint32
	hwnd      uintptr
	dwFlags   uint32
	uCount    uint32
	dwTimeout uint32
}

var (
	winMu             sync.Mutex
	activeChrom       *edge.Chromium
	activeHwnd        uintptr
	trayMenuHwnd      uintptr
	activeTrayIcon    uintptr
	trayCloseBehavior = "ask"
	trayStatusText    = "AgentRelay"
	trayNotifyTitle   string
	trayNotifyBody    string
	trayAdded         bool
	wmTaskbarCreated  uint32
	trayCurrentState  trayState
	trayActionCbs     trayCallbacks
	// Only the main window thread changes trayOnly. WS_VISIBLE can be
	// changed independently of the embedded WebView's visibility.
	trayOnly       bool
	hasPainted     bool // Set only by a matching WebView paint acknowledgement.
	chromReady     atomic.Bool
	uiEverReady    atomic.Bool
	pendingRestore atomic.Bool
	windowCloaked  atomic.Bool
	uncloakGen     atomic.Uint64
)

func setWindowCloaked(hwnd uintptr, cloak bool) {
	if hwnd == 0 || procDwmSetWindowAttribute.Find() != nil {
		windowCloaked.Store(false)
		return
	}
	var v uint32
	if cloak {
		v = 1
	}
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, dwmwaCloak, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
	windowCloaked.Store(cloak)
}

func winSetTrayCallbacks(cbs trayCallbacks) {
	winMu.Lock()
	trayActionCbs = cbs
	winMu.Unlock()
}

func winSetTrayState(st trayState) {
	winMu.Lock()
	changed := trayStatusText != st.Status
	trayCurrentState = st
	if st.Status != "" {
		trayStatusText = st.Status
	}
	hwnd := activeHwnd
	winMu.Unlock()
	if changed && hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppTrayUpdate, 0, 0)
	}
}

func preferredWindowDark() bool {
	switch readPreferences().Theme {
	case "dark":
		return true
	case "light":
		return false
	default:
		k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
		if err != nil {
			return false
		}
		defer k.Close()
		v, _, err := k.GetIntegerValue("AppsUseLightTheme")
		return err == nil && v == 0
	}
}

func copyUTF16(dst []uint16, s string) {
	if len(dst) == 0 {
		return
	}
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		dst[0] = 0
		return
	}
	if len(u) > len(dst) {
		copy(dst[:len(dst)-1], u[:len(dst)-1])
		dst[len(dst)-1] = 0
		return
	}
	copy(dst, u)
}

func addTrayIcon(hwnd, hicon uintptr) {
	if hwnd == 0 || procShellNotifyIconW.Find() != nil {
		return
	}
	winMu.Lock()
	tip := trayStatusText
	winMu.Unlock()
	if tip == "" {
		tip = "AgentRelay"
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayIconID
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmAppTray
	nid.hIcon = hicon
	copyUTF16(nid.szTip[:], tip)
	if r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid))); r != 0 {
		winMu.Lock()
		trayAdded = true
		winMu.Unlock()
	}
}

func updateTrayIcon(hwnd uintptr) {
	if hwnd == 0 || procShellNotifyIconW.Find() != nil {
		return
	}
	winMu.Lock()
	added := trayAdded
	tip := trayStatusText
	winMu.Unlock()
	if !added {
		return
	}
	if tip == "" {
		tip = "AgentRelay"
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayIconID
	nid.uFlags = nifTip
	copyUTF16(nid.szTip[:], tip)
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func removeTrayIcon(hwnd uintptr) {
	if hwnd == 0 || procShellNotifyIconW.Find() != nil {
		return
	}
	winMu.Lock()
	wasAdded := trayAdded
	trayAdded = false
	winMu.Unlock()
	if !wasAdded {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = trayIconID
	_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

// WINDOWPOS.flags follows two handles and four 32-bit coordinates.
func suppressWindowShow(pos uintptr) {
	if pos == 0 {
		return
	}
	addr := pos + 2*unsafe.Sizeof(uintptr(0)) + 4*unsafe.Sizeof(int32(0))
	var flags uint32
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&flags)), addr, unsafe.Sizeof(flags))
	if flags&swpShowWindow != 0 {
		flags = flags&^swpShowWindow | swpNoActivate
		procRtlMoveMemory.Call(addr, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags))
	}
}

func hideNativeHost(hwnd uintptr) {
	// ShowWindow may use the launcher's initial show command on its first call.
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpHideWindow)
}

func requestWindowPaint(ch *edge.Chromium, generation uint64) {
	ch.Eval("window.notifyNativePaintReady && window.notifyNativePaintReady(" + strconv.FormatUint(generation, 10) + ")")
}

func restoreWindowFromTray(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if !chromReady.Load() {
		pendingRestore.Store(true)
		return
	}
	pendingRestore.Store(false)
	trayOnly = false
	winMu.Lock()
	ch := activeChrom
	winMu.Unlock()

	vis, _, _ := procIsWindowVisible.Call(hwnd)
	iconic, _, _ := procIsIconic.Call(hwnd)
	if vis != 0 && iconic == 0 && !windowCloaked.Load() {
		_, _, _ = procSetForegroundWindow.Call(hwnd)
		if ch != nil {
			_ = ch.Show()
			ch.Resize()
			ch.Focus()
		}
		return
	}

	// Cloak with DWMWA_CLOAK before showing so Chromium's GPU compositor can wake up
	// and commit a real painted frame before a single pixel appears on screen.
	setWindowCloaked(hwnd, true)
	gen := uncloakGen.Add(1)

	if iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	} else {
		procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpShowWindow|swpNoActivate)
	}
	if ch != nil {
		_ = ch.Show()
		ch.Resize()
		_ = ch.NotifyParentWindowPositionChanged()
		if uiEverReady.Load() {
			requestWindowPaint(ch, gen)
		}
	}
	// Cold login can delay the first navigation. Keep a bounded escape
	// for runtimes that do not report paint timing.
	fallbackWait := 6 * time.Second
	if hasPainted {
		fallbackWait = 600 * time.Millisecond
	}
	time.AfterFunc(fallbackWait, func() {
		if uncloakGen.Load() == gen && windowCloaked.Load() {
			_, _, _ = procPostMessageW.Call(hwnd, wmAppUncloak, uintptr(gen), 0)
		}
	})
}

func finishWindowUncloak(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if trayOnly || !windowCloaked.Load() {
		return
	}
	setWindowCloaked(hwnd, false)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	winMu.Lock()
	ch := activeChrom
	winMu.Unlock()
	if ch != nil {
		ch.Resize()
		ch.Focus()
	}
}

func hideWindowToTray(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	trayOnly = true
	uncloakGen.Add(1)
	pendingRestore.Store(false)
	// Keep the host cloaked even if a later show request skips WM_WINDOWPOSCHANGING.
	setWindowCloaked(hwnd, true)
	hideNativeHost(hwnd)
	winMu.Lock()
	ch := activeChrom
	winMu.Unlock()
	if ch != nil && chromReady.Load() {
		_ = ch.Hide()
	}
}

func showTrayContextMenu(hwnd uintptr) {
	hmenu, _, _ := procCreatePopupMenu.Call()
	if hmenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hmenu)

	winMu.Lock()
	st := trayCurrentState
	status := trayStatusText
	cbs := trayActionCbs
	winMu.Unlock()
	if status == "" {
		status = "AgentRelay"
	}
	if p, err := syscall.UTF16PtrFromString(status); err == nil {
		_, _, _ = procAppendMenuW.Call(hmenu, mfString|mfGrayed, 0, uintptr(unsafe.Pointer(p)))
	}
	_, _, _ = procAppendMenuW.Call(hmenu, mfSeparator, 0, 0)
	if p, err := syscall.UTF16PtrFromString("显示主窗口"); err == nil {
		_, _, _ = procAppendMenuW.Call(hmenu, mfString, idTrayShow, uintptr(unsafe.Pointer(p)))
	}

	// Pause / Start host agent
	if st.AgentRunning {
		if p, err := syscall.UTF16PtrFromString("暂停被控"); err == nil {
			_, _, _ = procAppendMenuW.Call(hmenu, mfString, idTrayToggleAgent, uintptr(unsafe.Pointer(p)))
		}
	} else if st.HasServer {
		if p, err := syscall.UTF16PtrFromString("启动被控"); err == nil {
			_, _, _ = procAppendMenuW.Call(hmenu, mfString, idTrayToggleAgent, uintptr(unsafe.Pointer(p)))
		}
	} else {
		if p, err := syscall.UTF16PtrFromString("启动被控（未配置中继）"); err == nil {
			_, _, _ = procAppendMenuW.Call(hmenu, mfString|mfGrayed, 0, uintptr(unsafe.Pointer(p)))
		}
	}

	// Disconnect active control session(s)
	hasHostPaired := st.AgentPaired != ""
	hasCtrl := st.CtrlConnected
	switch {
	case hasHostPaired && hasCtrl:
		if p, err := syscall.UTF16PtrFromString("断开控制（断开当前主控）"); err == nil {
			_, _, _ = procAppendMenuW.Call(hmenu, mfString, idTrayDisconnectHost, uintptr(unsafe.Pointer(p)))
		}
		if p, err := syscall.UTF16PtrFromString("断开控制（断开远程连接）"); err == nil {
			_, _, _ = procAppendMenuW.Call(hmenu, mfString, idTrayDisconnectCtrl, uintptr(unsafe.Pointer(p)))
		}
	case hasHostPaired:
		if p, err := syscall.UTF16PtrFromString("断开控制"); err == nil {
			_, _, _ = procAppendMenuW.Call(hmenu, mfString, idTrayDisconnectHost, uintptr(unsafe.Pointer(p)))
		}
	case hasCtrl:
		if p, err := syscall.UTF16PtrFromString("断开控制"); err == nil {
			_, _, _ = procAppendMenuW.Call(hmenu, mfString, idTrayDisconnectCtrl, uintptr(unsafe.Pointer(p)))
		}
	default:
		if p, err := syscall.UTF16PtrFromString("断开控制（当前无连接）"); err == nil {
			_, _, _ = procAppendMenuW.Call(hmenu, mfString|mfGrayed, 0, uintptr(unsafe.Pointer(p)))
		}
	}

	_, _, _ = procAppendMenuW.Call(hmenu, mfSeparator, 0, 0)
	if p, err := syscall.UTF16PtrFromString("退出 AgentRelay"); err == nil {
		_, _, _ = procAppendMenuW.Call(hmenu, mfString, idTrayQuit, uintptr(unsafe.Pointer(p)))
	}

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	winMu.Lock()
	menuOwner := trayMenuHwnd
	winMu.Unlock()
	if menuOwner == 0 {
		menuOwner = hwnd
	}
	_, _, _ = procSetForegroundWindow.Call(menuOwner)
	cmd, _, _ := procTrackPopupMenu.Call(
		hmenu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.x), uintptr(pt.y),
		0, menuOwner, 0,
	)
	_, _, _ = procPostMessageW.Call(menuOwner, 0, 0, 0)
	switch cmd {
	case idTrayShow:
		restoreWindowFromTray(hwnd)
	case idTrayToggleAgent:
		if cbs.OnToggleAgent != nil {
			go cbs.OnToggleAgent()
		}
	case idTrayDisconnectHost:
		if cbs.OnDisconnectHost != nil {
			go cbs.OnDisconnectHost()
		}
	case idTrayDisconnectCtrl:
		if cbs.OnDisconnectCtrl != nil {
			go cbs.OnDisconnectCtrl()
		}
	case idTrayQuit:
		_, _, _ = procPostMessageW.Call(hwnd, wmAppForceClose, 0, 0)
	}
}

func destroyMainWindow(hwnd uintptr) {
	removeTrayIcon(hwnd)
	winMu.Lock()
	ch := activeChrom
	winMu.Unlock()
	if ch != nil {
		ch.ShuttingDown()
	}
	_, _, _ = procDestroyWindow.Call(hwnd)
}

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
	if wmTaskbarCreated != 0 && message == wmTaskbarCreated {
		winMu.Lock()
		ic := activeTrayIcon
		winMu.Unlock()
		if ic != 0 {
			addTrayIcon(hwnd, ic)
		}
		return 0
	}
	switch message {
	case wmWindowPosChanging:
		if trayOnly {
			suppressWindowShow(lParam)
		}
	case wmWindowPosChanged:
		if trayOnly {
			if visible, _, _ := procIsWindowVisible.Call(hwnd); visible != 0 {
				hideNativeHost(hwnd)
			}
		}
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
	case wmAppRestore:
		restoreWindowFromTray(hwnd)
		return 0
	case wmAppUncloak:
		if wParam != 0 && uint64(wParam) == uncloakGen.Load() {
			finishWindowUncloak(hwnd)
		}
		return 0
	case wmAppTray:
		switch lParam & 0xFFFF {
		case wmLButtonUp, wmLButtonDblClk, ninBalloonUserClick:
			restoreWindowFromTray(hwnd)
		case wmRButtonUp:
			showTrayContextMenu(hwnd)
		}
		return 0
	case wmAppTrayUpdate:
		updateTrayIcon(hwnd)
		return 0
	case wmAppTrayNotify:
		showTrayNotification(hwnd)
		return 0
	case wmAppCaptureProtect:
		applyCaptureProtect(hwnd)
		return 0
	case wmAppHideToTray:
		hideWindowToTray(hwnd)
		return 0
	case wmAppForceClose:
		uncloakGen.Add(1)
		destroyMainWindow(hwnd)
		return 0
	case wmSize:
		winMu.Lock()
		if wParam == 1 && minimizeTray && trayAdded && !trayOnly {
			winMu.Unlock()
			hideWindowToTray(hwnd)
			return 0
		}
		ch := activeChrom
		winMu.Unlock()
		if ch != nil && chromReady.Load() {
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
		mode := trayCloseBehavior
		added := trayAdded
		ch := activeChrom
		winMu.Unlock()
		if added && mode == "tray" {
			hideWindowToTray(hwnd)
			return 0
		}
		if added && mode == "ask" && ch != nil {
			ch.Eval("window.openCloseChoiceModal && window.openCloseChoiceModal()")
			return 0
		}
		destroyMainWindow(hwnd)
		return 0
	case wmDestroy:
		removeTrayIcon(hwnd)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

// runNativeWindow hosts the UI inside a standalone native Win32 + pure-Go WebView2 window.
// Avoids reflective DLL loaders so security software stays happy.
func runNativeWindow(url string, shutdownCh <-chan struct{}, onClose func(), silent bool) bool {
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

	darkTheme := preferredWindowDark()
	bgColorRef := uint32(0x00fbf6f2) // #f2f6fb in BGR COLORREF
	if darkTheme {
		bgColorRef = uint32(0x001a1411) // #11141a in BGR COLORREF
	}
	var bgBrush uintptr = colorWindow + 1
	if procCreateSolidBrush.Find() == nil {
		if b, _, _ := procCreateSolidBrush.Call(uintptr(bgColorRef)); b != 0 {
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

	// Guard the entire construction path, including messages pumped by Embed.
	trayOnly = silent
	hasPainted = false
	defer func() { trayOnly = false }()
	chromReady.Store(false)
	uiEverReady.Store(false)
	pendingRestore.Store(false)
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
	setWindowCloaked(hwnd, true)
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

	// Never flash a window on silent launch. Fall back to a visible window if the shell is unavailable.

	chrom := edge.NewChromium()
	chrom.DataPath = dataPath
	chrom.AdditionalBrowserArgs = []string{"--proxy-bypass-list=<-loopback>"}
	chrom.SetPermission(edge.CoreWebView2PermissionKindClipboardRead, edge.CoreWebView2PermissionStateAllow)
	chrom.SetErrorCallback(func(err error) {
		logMsg("[error] " + err.Error())
	})

	if p, err := syscall.UTF16PtrFromString("TaskbarCreated"); err == nil {
		msgID, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(p)))
		wmTaskbarCreated = uint32(msgID)
	}

	// Dedicated 0x0 invisible tool window solely to own TrackPopupMenu so right-clicking
	// the tray icon never activates or surfaces the hidden frameless main window.
	menuClassName, _ := syscall.UTF16PtrFromString("AgentRelayTrayMenuHost")
	menuWC := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   procDefWindowProcW.Addr(),
		hInstance:     hinst,
		lpszClassName: menuClassName,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&menuWC)))
	menuHwnd, _, _ := procCreateWindowExW.Call(
		wsExToolWindow,
		uintptr(unsafe.Pointer(menuClassName)),
		0,
		wsPopup,
		0, 0, 0, 0,
		0, 0, hinst, 0,
	)

	winMu.Lock()
	activeChrom = chrom
	activeHwnd = hwnd
	trayMenuHwnd = menuHwnd
	activeTrayIcon = hicon
	winMu.Unlock()
	applyCaptureProtect(hwnd)
	stopInputHooks := installPhysicalInputHooks()
	addTrayIcon(hwnd, hicon)
	winMu.Lock()
	// If the shell cannot create a tray icon, the user must still have a window.
	trayOnly = silent && trayAdded
	winMu.Unlock()
	chrom.MessageCallback = func(message string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		if message == "ui_ready" {
			uiEverReady.Store(true)
			if !trayOnly && windowCloaked.Load() {
				requestWindowPaint(chrom, uncloakGen.Load())
			}
			return
		}
		// A suspended page can finish an earlier restore after another hide/show.
		g := uncloakGen.Load()
		if !trayOnly && windowCloaked.Load() && message == "paint_ready:"+strconv.FormatUint(g, 10) {
			hasPainted = true
			_, _, _ = procPostMessageW.Call(hwnd, wmAppUncloak, uintptr(g), 0)
		}
	}
	defer func() {
		chromReady.Store(false)
		uiEverReady.Store(false)
		pendingRestore.Store(false)
		uncloakGen.Add(1)
		windowCloaked.Store(false)
		stopInputHooks()
		removeTrayIcon(hwnd)
		winMu.Lock()
		activeChrom = nil
		activeHwnd = 0
		mHwnd := trayMenuHwnd
		trayMenuHwnd = 0
		activeTrayIcon = 0
		winMu.Unlock()
		if mHwnd != 0 {
			_, _, _ = procDestroyWindow.Call(mHwnd)
		}
	}()

	if !chrom.Embed(hwnd) {
		logMsg("[error] chrom.Embed returned false")
		_, _, _ = procDestroyWindow.Call(hwnd)
		openFallbackBrowser(url)
		return false
	}

	if darkTheme {
		chrom.SetBackgroundColour(17, 20, 26, 255)
	} else {
		chrom.SetBackgroundColour(242, 246, 251, 255)
	}
	chromReady.Store(true)

	done := make(chan struct{})
	defer close(done)

	if trayOnly && !pendingRestore.Load() {
		hideWindowToTray(hwnd)
		chrom.Resize()
	} else {
		restoreWindowFromTray(hwnd)
	}
	chrom.Navigate(url)
	go func() {
		select {
		case <-shutdownCh:
			_, _, _ = procPostMessageW.Call(hwnd, wmAppForceClose, 0, 0)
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
		_, _, _ = procPostMessageW.Call(hwnd, wmAppForceClose, 0, 0)
	}
}

func winHideToTray() {
	winMu.Lock()
	hwnd := activeHwnd
	winMu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppHideToTray, 0, 0)
	}
}

// winHideToTrayIfAvailable hides the main window to the system tray only when a
// tray icon is registered, so the user can always click the tray icon to restore it.
func winHideToTrayIfAvailable() {
	winMu.Lock()
	hwnd := activeHwnd
	hasTray := trayAdded
	winMu.Unlock()
	if hwnd != 0 && hasTray {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppHideToTray, 0, 0)
	}
}

func winSetCloseBehavior(mode string) {
	winMu.Lock()
	switch mode {
	case "tray", "exit":
		trayCloseBehavior = mode
	default:
		trayCloseBehavior = "ask"
	}
	winMu.Unlock()
}

func winSetTrayStatus(status string) {
	winMu.Lock()
	changed := trayStatusText != status
	trayStatusText = status
	hwnd := activeHwnd
	winMu.Unlock()
	if changed && hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppTrayUpdate, 0, 0)
	}
}

func showTrayNotification(hwnd uintptr) {
	if hwnd == 0 || procShellNotifyIconW.Find() != nil {
		return
	}
	winMu.Lock()
	added := trayAdded
	title := trayNotifyTitle
	body := trayNotifyBody
	ic := activeTrayIcon
	winMu.Unlock()
	if added && (title != "" || body != "") {
		var nid notifyIconDataW
		nid.cbSize = uint32(unsafe.Sizeof(nid))
		nid.hWnd = hwnd
		nid.uID = trayIconID
		nid.uFlags = nifInfo
		nid.dwInfoFlags = niifUser | niifLargeIcon
		nid.hBalloonIcon = ic
		copyUTF16(nid.szInfoTitle[:], title)
		copyUTF16(nid.szInfo[:], body)
		_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	}
	if procFlashWindowEx.Find() == nil {
		fi := flashWInfo{
			cbSize:  uint32(unsafe.Sizeof(flashWInfo{})),
			hwnd:    hwnd,
			dwFlags: flashwTray | flashwTimerNoFG,
			uCount:  3,
		}
		_, _, _ = procFlashWindowEx.Call(uintptr(unsafe.Pointer(&fi)))
	}
}

func winNotifyConfirm(title, body string) {
	winMu.Lock()
	trayNotifyTitle = title
	trayNotifyBody = body
	hwnd := activeHwnd
	winMu.Unlock()
	if hwnd == 0 {
		return
	}
	_, _, _ = procPostMessageW.Call(hwnd, wmAppTrayNotify, 0, 0)
}

var (
	captureProtected      bool
	inputHooksInstalled   atomic.Bool
	lastPhysicalInputNano atomic.Int64
	lastInjectedInputNano atomic.Int64
)

type llMouseHookStruct struct {
	pt          point
	mouseData   uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type llKbdHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

func applyCaptureProtect(hwnd uintptr) {
	if hwnd == 0 || procSetWindowDisplayAffinity.Find() != nil {
		return
	}
	winMu.Lock()
	protect := captureProtected
	winMu.Unlock()
	if protect {
		r, _, _ := procSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
		if r == 0 {
			_, _, _ = procSetWindowDisplayAffinity.Call(hwnd, wdaMonitor)
		}
		return
	}
	_, _, _ = procSetWindowDisplayAffinity.Call(hwnd, wdaNone)
}

func winSetCaptureProtected(protect bool) {
	winMu.Lock()
	changed := captureProtected != protect
	captureProtected = protect
	hwnd := activeHwnd
	winMu.Unlock()
	if changed && hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmAppCaptureProtect, 0, 0)
	}
}

func installPhysicalInputHooks() func() {
	if procSetWindowsHookExW.Find() != nil || procCallNextHookEx.Find() != nil {
		return func() {}
	}
	mouseCb := syscall.NewCallback(func(nCode int32, wParam, lParam uintptr) uintptr {
		if nCode >= 0 && lParam != 0 && (wParam == wmLButtonDown || wParam == wmLButtonUp) {
			var info llMouseHookStruct
			_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&info)), lParam, unsafe.Sizeof(info))
			now := time.Now().UnixNano()
			if info.flags&(llmhfInjected|llmhfLowerILInjected) != 0 {
				lastInjectedInputNano.Store(now)
			} else {
				lastPhysicalInputNano.Store(now)
			}
		}
		ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
		return ret
	})
	kbdCb := syscall.NewCallback(func(nCode int32, wParam, lParam uintptr) uintptr {
		if nCode >= 0 && lParam != 0 && (wParam == wmKeyDown || wParam == wmSysKeyDown) {
			var info llKbdHookStruct
			_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&info)), lParam, unsafe.Sizeof(info))
			now := time.Now().UnixNano()
			if info.flags&(llkhfInjected|llkhfLowerILInjected) != 0 {
				lastInjectedInputNano.Store(now)
			} else {
				lastPhysicalInputNano.Store(now)
			}
		}
		ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
		return ret
	})
	hMouse, _, _ := procSetWindowsHookExW.Call(whMouseLL, mouseCb, 0, 0)
	hKbd, _, _ := procSetWindowsHookExW.Call(whKeyboardLL, kbdCb, 0, 0)
	if hMouse != 0 || hKbd != 0 {
		inputHooksInstalled.Store(true)
	}
	return func() {
		inputHooksInstalled.Store(false)
		if hMouse != 0 {
			_, _, _ = procUnhookWindowsHookEx.Call(hMouse)
		}
		if hKbd != 0 {
			_, _, _ = procUnhookWindowsHookEx.Call(hKbd)
		}
	}
}

// winRequireLocalPhysicalInput verifies that a sensitive host security action
// (whitelist modification, bind code creation, elevation approval, high-risk settings)
// was triggered by genuine local physical mouse/keyboard input rather than injected remote input.
func winRequireLocalPhysicalInput() error {
	winMu.Lock()
	hasWindow := activeHwnd != 0
	winMu.Unlock()
	if !inputHooksInstalled.Load() {
		if hasWindow {
			return errors.New("安全拦截：本机物理输入监测未就绪，已拒绝远控期间的高危安全操作")
		}
		return nil
	}
	phys := lastPhysicalInputNano.Load()
	if phys == 0 || time.Since(time.Unix(0, phys)) > 15*time.Second {
		return errors.New("安全拦截：检测到当前存在远程连接，白名单、设置与提权审批仅允许通过本机物理键鼠操作")
	}
	return nil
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
