//go:build windows

package gui

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWin32CallbackStructLayoutAndMinMaxInfo(t *testing.T) {
	if off := unsafe.Offsetof(ncCalcSizeParams{}.rgrc); off != 0 {
		t.Fatalf("ncCalcSizeParams.rgrc offset = %d, want 0", off)
	}
	if sz := unsafe.Sizeof(winRect{}); sz != 16 {
		t.Fatalf("sizeof(winRect) = %d, want 16", sz)
	}
	if sz := unsafe.Sizeof(minMaxInfo{}); sz != 40 {
		t.Fatalf("sizeof(minMaxInfo) = %d, want 40", sz)
	}

	const memCommit, memReserve, pageReadWrite = 0x1000, 0x2000, 0x04
	addr, err := windows.VirtualAlloc(0, unsafe.Sizeof(minMaxInfo{}), memCommit|memReserve, pageReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.VirtualFree(addr, 0, windows.MEM_RELEASE) }()

	in := minMaxInfo{ptMaxSize: point{x: 1920, y: 1080}}
	_, _, _ = procRtlMoveMemory.Call(addr, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))

	if ret := wndProc(0, wmGetMinMaxInfo, 0, addr); ret != 0 {
		t.Fatalf("wndProc(WM_GETMINMAXINFO) = %d, want 0", ret)
	}

	var out minMaxInfo
	_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&out)), addr, unsafe.Sizeof(out))
	if out.ptMinTrackSize.x != 760 || out.ptMinTrackSize.y != 560 {
		t.Fatalf("ptMinTrackSize = %+v, want {x:760 y:560}", out.ptMinTrackSize)
	}
	if out.ptMaxSize.x != 1920 || out.ptMaxSize.y != 1080 {
		t.Fatalf("ptMaxSize corrupted: %+v", out.ptMaxSize)
	}

	if ret := wndProc(0, wmGetMinMaxInfo, 0, 0); ret != 0 {
		t.Fatalf("wndProc(WM_GETMINMAXINFO, nil) = %d, want 0", ret)
	}
}

func TestTrayNotifyIconDataLayoutAndCopyUTF16(t *testing.T) {
	if sz := unsafe.Sizeof(notifyIconDataW{}); sz != 976 {
		t.Fatalf("sizeof(notifyIconDataW) = %d, want 976", sz)
	}
	var buf [4]uint16
	copyUTF16(buf[:], "AgentRelay")
	if buf[3] != 0 || buf[0] != 'A' || buf[1] != 'g' || buf[2] != 'e' {
		t.Fatalf("unexpected truncated UTF-16: %v", buf)
	}
	var small [16]uint16
	copyUTF16(small[:], "已上线")
	if small[3] != 0 {
		t.Fatalf("expected null terminator at index 3, got %v", small)
	}
}

// Exercise the real window manager and wndProc, including SWP_NOSENDCHANGING.
// The test window is offscreen, has no WebView and never requests activation.
func TestTrayDoesNotExposeEmptyHost(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	inst, _, _ := procGetModuleHandleW.Call(0)
	class, _ := syscall.UTF16PtrFromString("AgentRelayTrayVisibilityTest")
	wc := wndClassExW{hInstance: inst, lpszClassName: class, lpfnWndProc: syscall.NewCallback(func(h uintptr, m uint32, w, l uintptr) uintptr {
		if m == wmDestroy {
			return 0
		}
		return wndProc(h, m, w, l)
	})}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if a, _, e := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); a == 0 {
		t.Fatal(e)
	}
	defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(class)), inst)
	off := int32(-16000)
	h, _, e := procCreateWindowExW.Call(wsExToolWindow|0x08000000, uintptr(unsafe.Pointer(class)), 0, wsOverlappedWindow, uintptr(off), uintptr(off), 400, 300, 0, 0, inst, 0)
	if h == 0 {
		t.Fatal(e)
	}
	defer procDestroyWindow.Call(h)
	defer func() {
		trayOnly = false
		chromReady.Store(false)
		pendingRestore.Store(false)
		uncloakGen.Add(1)
		setWindowCloaked(h, false)
	}()
	visible := func() bool { v, _, _ := procIsWindowVisible.Call(h); return v != 0 }
	const show = swpShowWindow | swpNoActivate | swpNoSize | swpNoMove | swpNoZOrder
	const noChanging = 0x0400
	hideWindowToTray(h)
	for _, flags := range []uintptr{show, show | noChanging} {
		if ok, _, err := procSetWindowPos.Call(h, 0, 0, 0, 0, 0, flags); ok == 0 {
			t.Fatal(err)
		}
		if visible() {
			t.Errorf("implicit show exposed empty host (flags=%x)", flags)
		}
	}
	restoreWindowFromTray(h)
	if !pendingRestore.Load() || visible() {
		t.Error("restore before embed must wait for WebView2")
	}
	chromReady.Store(true)
	restoreWindowFromTray(h)
	if !visible() {
		t.Fatal("explicit restore was blocked")
	}
	old := uncloakGen.Load()
	hideWindowToTray(h)
	wndProc(h, wmAppUncloak, uintptr(old), 0)
	if visible() {
		t.Fatal("late paint revealed hidden host")
	}
	restoreWindowFromTray(h)
	wasCloaked := windowCloaked.Load()
	wndProc(h, wmAppUncloak, uintptr(old), 0)
	if windowCloaked.Load() != wasCloaked || !visible() {
		t.Fatal("stale paint changed the next reveal")
	}
	hideWindowToTray(h)
}
