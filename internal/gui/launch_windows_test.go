//go:build windows

package gui

import (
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
