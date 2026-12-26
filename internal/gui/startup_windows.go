package gui

import (
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os"
	"syscall"
	"unsafe"
)

var minimizeTray bool

func setMinimizeTray(v bool) {
	winMu.Lock()
	minimizeTray = v
	winMu.Unlock()
}

// Reopening a hidden desktop app should restore the original session.
func activateExisting(login bool) bool {
	class, _ := syscall.UTF16PtrFromString("AgentRelayMainWindow")
	hwnd, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(class)), 0)
	if hwnd == 0 {
		return false
	}
	if !login {
		procPostMessageW.Call(hwnd, wmAppRestore, 0, 0)
	}
	return true
}

func loginCommand(exe string) string { return `"` + exe + `" gui -login` }

func saveLaunchSettings(prev, next Settings) error {
	if prev.LoginStart == next.LoginStart {
		return saveSettings(next)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("无法打开当前用户启动项: %w", err)
	}
	defer key.Close()
	return commitLoginChange(key, "AgentRelay", exe, next.LoginStart, func() error { return saveSettings(next) })
}

func commitLoginChange(k registry.Key, name, exe string, enabled bool, save func() error) error {
	old, _, err := k.GetStringValue(name)
	missing := err == registry.ErrNotExist
	if err != nil && !missing {
		return fmt.Errorf("读取登录启动项失败: %w", err)
	}
	if enabled {
		err = k.SetStringValue(name, loginCommand(exe))
	} else if !missing {
		err = k.DeleteValue(name)
	} else {
		err = nil
	}
	if err != nil {
		return fmt.Errorf("修改登录启动项失败: %w", err)
	}
	if err = save(); err != nil {
		var rollback error
		if missing && enabled {
			rollback = k.DeleteValue(name)
		} else if !missing {
			rollback = k.SetStringValue(name, old)
		}
		if rollback != nil {
			return fmt.Errorf("保存失败: %w，恢复启动项失败: %v", err, rollback)
		}
	}
	return err
}
