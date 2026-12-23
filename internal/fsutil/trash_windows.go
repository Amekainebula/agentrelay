//go:build windows && (amd64 || arm64)

package fsutil

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	shell32DLL            = syscall.NewLazyDLL("shell32.dll")
	kernel32DLL           = syscall.NewLazyDLL("kernel32.dll")
	procSHFileOperationW  = shell32DLL.NewProc("SHFileOperationW")
	procGetDriveTypeW     = kernel32DLL.NewProc("GetDriveTypeW")
)

const (
	foDelete           = 0x0003
	fofSilent          = 0x0004
	fofNoConfirmation  = 0x0010
	fofAllowUndo       = 0x0040
	fofNoConfirmMkdir  = 0x0200
	fofNoErrorUI       = 0x0400
	driveFixed         = 3
)

// shFileOpStructW matches SHFILEOPSTRUCTW on 64-bit Windows (natural alignment, 56 bytes).
type shFileOpStructW struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	_                     uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

func moveToTrash(target string) (bool, error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return false, err
	}
	abs = filepath.Clean(abs)
	if strings.ContainsRune(abs, 0) {
		return false, fmt.Errorf("invalid path containing NUL byte")
	}

	// Only use SHFileOperationW Recycle Bin on fixed local volumes so Windows
	// cannot silently permanently delete items from network/removable drives.
	vol := filepath.VolumeName(abs)
	if vol == "" || strings.HasPrefix(vol, `\\`) {
		return false, fmt.Errorf("该路径不支持回收站；如确需永久删除，请勾选“永久删除”")
	}
	rootPtr, err := syscall.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false, err
	}
	dtype, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(rootPtr)))
	if dtype != driveFixed {
		return false, fmt.Errorf("该路径所在磁盘不支持回收站；如确需永久删除，请勾选“永久删除”")
	}

	from16, err := syscall.UTF16FromString(abs)
	if err != nil {
		return false, err
	}
	// SHFileOperationW requires a double-NUL-terminated list.
	from16 = append(from16, 0)

	op := shFileOpStructW{
		wFunc:  foDelete,
		pFrom:  &from16[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofNoErrorUI | fofSilent | fofNoConfirmMkdir,
	}
	ret, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(from16)
	runtime.KeepAlive(rootPtr)
	if ret != 0 || op.fAnyOperationsAborted != 0 {
		return false, fmt.Errorf("移入回收站失败 (code=0x%x, aborted=%v)", ret, op.fAnyOperationsAborted != 0)
	}
	return true, nil
}
