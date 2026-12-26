//go:build windows

package gui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	procSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	procShellExecuteW        = shell32.NewProc("ShellExecuteW")
	procCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
)

const (
	bifReturnOnlyFSDirs = 0x00000001
	bifNewDialogStyle   = 0x00000040
	bifEditBox          = 0x00000010
)

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// pickLocalFolder opens a native Windows folder selection dialog.
func pickLocalFolder(title string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	_, _, _ = procCoInitializeEx.Call(0, coinitApartmentThreaded)

	winMu.Lock()
	owner := activeHwnd
	winMu.Unlock()

	if title == "" {
		title = "选择文件夹"
	}
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	disp := make([]uint16, 260)
	bi := browseInfoW{
		hwndOwner:      owner,
		pszDisplayName: &disp[0],
		lpszTitle:      titlePtr,
		ulFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle | bifEditBox,
	}
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", nil // canceled
	}
	defer procCoTaskMemFree.Call(pidl)

	buf := make([]uint16, 1024)
	ret, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if ret == 0 {
		return "", nil
	}
	return strings.TrimSpace(syscall.UTF16ToString(buf)), nil
}

// openLocalFolder opens path (or its parent directory) in Windows Explorer.
func openLocalFolder(p string) error {
	clean := filepath.Clean(strings.TrimSpace(p))
	if clean == "" || clean == "." {
		return nil
	}
	return exec.Command("explorer.exe", clean).Start()
}

// openLocalFile opens an existing local file with the system default application via ShellExecuteW.
func openLocalFile(p string) error {
	clean := filepath.Clean(strings.TrimSpace(p))
	if clean == "" || clean == "." {
		return errors.New("文件路径为空")
	}
	info, err := os.Stat(clean)
	if err != nil {
		return errors.New("本地文件不存在或已被移动")
	}
	if info.IsDir() {
		return openLocalFolder(clean)
	}
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString(clean)
	if err != nil {
		return err
	}
	dirPtr, err := syscall.UTF16PtrFromString(filepath.Dir(clean))
	if err != nil {
		return err
	}
	const swShowNormal = 1
	ret, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(filePtr)),
		0,
		uintptr(unsafe.Pointer(dirPtr)),
		swShowNormal,
	)
	if ret <= 32 {
		if ret == 31 {
			return errors.New("系统未设置打开该类型文件的默认程序，请先「打开目录」手动选择打开方式")
		}
		return fmt.Errorf("打开文件失败 (code=%d)", ret)
	}
	return nil
}
