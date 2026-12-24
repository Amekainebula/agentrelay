//go:build !windows

package gui

import (
	"os/exec"
	"runtime"
)

func pickLocalFolder(string) (string, error) { return "", nil }

func openLocalFolder(p string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", p).Start()
	}
	return exec.Command("xdg-open", p).Start()
}

func winStartDrag()             {}
func winMinimize()              {}
func winIsMaximized() bool      { return false }
func winToggleMaximize() bool   { return false }
func winClose()                 {}
func winHideToTray()            {}
func winSetCloseBehavior(string) {}
func winSetTrayStatus(string)                {}
func winNotifyConfirm(string, string, []byte) {}
