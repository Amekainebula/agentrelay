//go:build !windows

package gui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func pickLocalFolder(string) (string, error) { return "", nil }

func openLocalFolder(p string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", p).Start()
	}
	return exec.Command("xdg-open", p).Start()
}

func openLocalFile(p string) error {
	clean := filepath.Clean(strings.TrimSpace(p))
	if clean == "" || clean == "." {
		return errors.New("文件路径为空")
	}
	if _, err := os.Stat(clean); err != nil {
		return errors.New("本地文件不存在或已被移动")
	}
	if runtime.GOOS == "darwin" {
		return exec.Command("open", clean).Start()
	}
	return exec.Command("xdg-open", clean).Start()
}

func winStartDrag()             {}
func winMinimize()              {}
func winIsMaximized() bool      { return false }
func winToggleMaximize() bool   { return false }
func winClose()                 {}
func winHideToTray()            {}
func winSetCloseBehavior(string)  {}
func winSetTrayStatus(string)     {}
func winSetTrayState(trayState)   {}
func winSetTrayCallbacks(trayCallbacks) {}
func winNotifyConfirm(string, string) {}
